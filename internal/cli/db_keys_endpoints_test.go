package cli

import (
	"strings"
	"testing"
)

const keyBody = `{"id":"ek_1","name":"payroll","status":"active","created_at":"2026-12-16T00:00:00Z","updated_at":"2026-12-16T00:00:00Z"}`

func TestDBKeys(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /database-encryption-keys", 200, `{"encryption_keys":[`+keyBody+`]}`).
		on("POST /database-encryption-keys", 202, strings.Replace(keyBody, "active", "creating", 1)).
		on("POST /database-encryption-keys/ek_1/disable", 202, strings.Replace(keyBody, "active", "disabling", 1)).
		on("DELETE /database-encryption-keys/ek_1", 202, strings.Replace(keyBody, "active", "deleting", 1))
	if r := run(t, srv, "", "db", "keys", "list"); r.err != nil || !strings.Contains(r.stdout, "payroll") {
		t.Fatalf("%v: %q", r.err, r.stdout)
	}
	if r := run(t, srv, "", "db", "keys", "create", "payroll"); r.err != nil || f.sentJSON("POST", "/database-encryption-keys")["name"] != "payroll" {
		t.Fatal(r.err)
	}
	// Both ask first, and take the key by name.
	for _, c := range [][2]string{{"disable", "POST"}, {"delete", "DELETE"}} {
		path := "/database-encryption-keys/ek_1" + map[string]string{"disable": "/disable"}[c[0]]
		if r := run(t, srv, "", "db", "keys", c[0], "payroll"); r.err == nil || len(f.sent(c[1], path)) != 0 {
			t.Fatalf("%s without --yes must refuse: %v", c[0], r.err)
		}
		if r := run(t, srv, "", "db", "keys", c[0], "payroll", "--yes"); r.err != nil || len(f.sent(c[1], path)) != 1 {
			t.Fatalf("%s: %v", c[0], r.err)
		}
	}
	if r := run(t, srv, "", "db", "keys", "enable", "nope"); r.err == nil {
		t.Fatal("an unknown name was accepted")
	}
}

func TestDBPrivateEndpoints(t *testing.T) {
	const path = "/databases/db_1/private-endpoints"
	f, srv := newFakeAPI(t)
	f.on("GET "+path, 200, `{"private_endpoints":[{"id":"dbpe_1","subnet_id":"snet_b","status":"active","hostname":"db-x-private-1.example.com","private_ip":"10.78.1.5"},{"id":"dbpe_2","subnet_id":"snet_c","status":"creating","hostname":null,"private_ip":null}]}`).
		on("POST "+path, 202, `{"id":"dbpe_3","status":"creating"}`).
		on("DELETE "+path+"/dbpe_1", 202, `{"id":"dbpe_1","status":"deleting"}`)
	if r := run(t, srv, "", "db", "private-endpoints", "list", "db_1"); r.err != nil || !strings.Contains(r.stdout, "db-x-private-1.example.com") {
		t.Fatalf("%v: %q", r.err, r.stdout)
	}
	if r := run(t, srv, "", "db", "private-endpoints", "create", "db_1", "--subnet", "snet_b"); r.err == nil || len(f.sent("POST", path)) != 0 {
		t.Fatalf("a create that costs money must ask: %v", r.err)
	}
	if r := run(t, srv, "", "db", "private-endpoints", "create", "db_1", "--subnet", "snet_b", "--yes"); r.err != nil || f.sentJSON("POST", path)["subnet_id"] != "snet_b" {
		t.Fatal(r.err)
	}
	if r := run(t, srv, "", "db", "private-endpoints", "delete", "db_1", "dbpe_1", "--yes"); r.err != nil || len(f.sent("DELETE", path+"/dbpe_1")) != 1 {
		t.Fatal(r.err)
	}
}
