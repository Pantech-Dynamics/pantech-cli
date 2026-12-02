package cli

import (
	"strings"
	"testing"
)

const accessBody = `{"window_days":7,"available":true,"since":"2026-11-24T00:00:00Z","until":"2026-12-01T00:00:00Z","sources":[
{"ip":"203.0.113.9","port":22,"service":"ssh","count":412,"first_seen":"2026-11-24T03:00:00Z","last_seen":"2026-11-30T22:00:00Z","country":"NL","network":"Example Hosting"},
{"ip":"198.51.100.4","port":3389,"service":"rdp","count":3,"first_seen":"2026-11-29T10:00:00Z","last_seen":"2026-11-29T11:00:00Z","country":null,"network":null}]}`

func TestVMAccessTableByName(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /instances", 200, `{"data":[{"id":"vm_1","name":"web-1","observed_state":"running"}],"next_cursor":null}`)
	f.on("GET /instances/vm_1/access", 200, accessBody)

	r := run(t, srv, "", "instances", "access", "web-1")
	if r.err != nil {
		t.Fatal(r.err)
	}
	for _, want := range []string{"203.0.113.9", "ssh", "412", "NL", "Example Hosting", "198.51.100.4", "rdp", "3389"} {
		if !strings.Contains(r.stdout, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, r.stdout)
		}
	}

	r = run(t, srv, "", "vm", "access", "vm_1", "-q")
	if r.err != nil || r.stdout != "203.0.113.9\n198.51.100.4\n" {
		t.Fatalf("stdout %q, err %v", r.stdout, r.err)
	}
	r = run(t, srv, "", "vm", "access", "vm_1", "--json")
	if r.err != nil || !strings.Contains(r.stdout, `"window_days": 7`) {
		t.Fatalf("stdout %q, err %v", r.stdout, r.err)
	}
}

func TestVMAccessNotCollectedAndEmpty(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /instances/vm_1/access", 200, `{"window_days":7,"available":false,"since":null,"until":null,"sources":[]}`)
	f.on("GET /instances/vm_2/access", 200, `{"window_days":7,"available":true,"since":"2026-11-24T00:00:00Z","until":"2026-12-01T00:00:00Z","sources":[]}`)

	r := run(t, srv, "", "vm", "access", "vm_1")
	if r.err != nil || r.stdout != "" || !strings.Contains(r.stderr, "not collected") {
		t.Fatalf("stdout %q stderr %q err %v", r.stdout, r.stderr, r.err)
	}
	r = run(t, srv, "", "vm", "access", "vm_2")
	if r.err != nil || !strings.Contains(r.stderr, "No SSH or RDP connections to vm_2 recorded in the last 7 days") {
		t.Fatalf("stderr %q err %v", r.stderr, r.err)
	}
}
