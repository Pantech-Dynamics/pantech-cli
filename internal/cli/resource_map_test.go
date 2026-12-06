package cli

import (
	"strings"
	"testing"
)

const resourceMap = `{"nodes":[
{"id":"vm_1","kind":"instance","name":"web-1","status":"running","zone":"lagos-1","monthly_cost":{"amount_minor":412345,"currency":"NGN"}},
{"id":"vm_2","kind":"instance","name":"db-1","status":"stopped","zone":"lagos-1","monthly_cost":{"amount_minor":100000,"currency":"NGN"}},
{"id":"vol_1","kind":"volume","name":"data","status":"attached","zone":"lagos-1","monthly_cost":null},
{"id":"bkt_1","kind":"bucket","name":"assets","status":"active","zone":null,"monthly_cost":{"amount_minor":5000,"currency":"NGN"}}],
"edges":[
{"from":"vol_1","to":"vm_1","kind":"attached_to","how_known":"configured","bytes_from_to":null,"bytes_to_from":null},
{"from":"vm_1","to":"vm_2","kind":"traffic","how_known":"measured","bytes_from_to":1048576,"bytes_to_from":2048}],
"partial":[]}`

func TestMapGroupsByKindWithCosts(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /resource-map", 200, resourceMap)
	r := run(t, srv, "", "map")
	if r.err != nil {
		t.Fatal(r.err)
	}
	wantAll(t, r.stdout, "VMs (2)", "NGN 5,123.45 this month", "web-1", "vm_1", "NGN 4,123.45", "lagos-1",
		"Volumes (1)", "data", "Buckets (1)", "assets", "Connections (2)",
		"data", "attached to", "configured", "traffic with", "measured", "1.0 MiB → · 2.0 KiB ←")
	if strings.Index(r.stdout, "VMs (2)") > strings.Index(r.stdout, "Volumes (1)") {
		t.Fatalf("VMs are not first:\n%s", r.stdout)
	}
	if strings.Contains(r.stderr, "Not read in time") {
		t.Fatalf("warned on a complete map:\n%s", r.stderr)
	}
}

func TestMapWarnsWhenPartial(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /resource-map", 200, `{"nodes":[{"id":"vm_1","kind":"instance","name":"web-1","status":"running","zone":"lagos-1","monthly_cost":null}],"edges":[],"partial":["database","traffic"]}`)
	r := run(t, srv, "", "map")
	if r.err != nil {
		t.Fatal(r.err)
	}
	wantAll(t, r.stderr, "Not read in time", "databases", "traffic between VMs", "Run it again")
	wantAll(t, r.stdout, "VMs (1)", "web-1")
}

func TestMapKindQuietAndJSON(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /resource-map", 200, resourceMap)

	r := run(t, srv, "", "map", "--kind", "instance")
	if r.err != nil {
		t.Fatal(r.err)
	}
	if strings.Contains(r.stdout, "Buckets") || !strings.Contains(r.stdout, "VMs (2)") || !strings.Contains(r.stdout, "attached to") {
		t.Fatalf("--kind instance:\n%s", r.stdout)
	}

	if r := run(t, srv, "", "resource-map", "-q"); r.err != nil || r.stdout != "vm_1\nvm_2\nvol_1\nbkt_1\n" {
		t.Fatalf("stdout %q, err %v", r.stdout, r.err)
	}
	if r := run(t, srv, "", "map", "--json"); r.err != nil || !strings.Contains(r.stdout, `"how_known": "measured"`) {
		t.Fatalf("stdout %q, err %v", r.stdout, r.err)
	}
	if r := run(t, srv, "", "map", "--kind", "nope"); r.err == nil || !strings.Contains(r.err.Error(), "not a kind") {
		t.Fatalf("err %v", r.err)
	}
}
