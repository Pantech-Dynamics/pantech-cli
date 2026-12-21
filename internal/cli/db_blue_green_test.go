package cli

import (
	"strings"
	"testing"
)

const blueGreenBody = `{"id":"dbbg_1","source_database_id":"db_1","target_engine_version":"18","status":"provisioning","target_plan_id":"pln_large","created_at":"2026-12-14T09:00:00Z"}`

// Creating a green costs money, so it asks; only the flags given are sent.
func TestDBBlueGreenCreate(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /databases/db_1", 200, dbBody).on("POST /databases/db_1/blue-green", 202, blueGreenBody)
	if r := run(t, srv, "", "db", "blue-green", "create", "db_1", "--plan", "db-large"); r.err == nil || len(f.sent("POST", "/databases/db_1/blue-green")) != 0 {
		t.Fatalf("create without --yes must refuse: %v", r.err)
	}
	r := run(t, srv, "", "db", "blue-green", "create", "db_1", "--plan", "db-large", "--yes")
	if r.err != nil {
		t.Fatal(r.err)
	}
	if got := f.sentJSON("POST", "/databases/db_1/blue-green"); got["target_plan"] != "db-large" || len(got) != 1 {
		t.Fatalf("body = %v", got)
	}
	if !strings.Contains(r.stdout+r.stderr, "pantech db blue-green switchover db_1 dbbg_1") {
		t.Errorf("no switchover hint in %q", r.stdout+r.stderr)
	}
}

// Switchover and cancel ask first and call their own paths.
func TestDBBlueGreenSwitchoverAndCancelAsk(t *testing.T) {
	for _, c := range []struct{ cmd, path, body string }{
		{"switchover", "/databases/db_1/blue-green/dbbg_1/switchover", opAccepted},
		{"cancel", "/databases/db_1/blue-green/dbbg_1/cancel", strings.Replace(blueGreenBody, "provisioning", "cancelled", 1)},
	} {
		f, srv := newFakeAPI(t)
		code := 202
		if c.cmd == "cancel" {
			code = 200
		}
		f.on("GET /databases/db_1", 200, dbBody).on("POST "+c.path, code, c.body)
		if r := run(t, srv, "", "db", "blue-green", c.cmd, "db_1", "dbbg_1"); r.err == nil || len(f.sent("POST", c.path)) != 0 {
			t.Fatalf("%s without --yes must refuse: %v", c.cmd, r.err)
		}
		args := []string{"db", "blue-green", c.cmd, "db_1", "dbbg_1", "--yes"}
		if c.cmd == "switchover" {
			args = append(args, "--no-wait")
		}
		if r := run(t, srv, "", args...); r.err != nil || len(f.sent("POST", c.path)) != 1 {
			t.Fatalf("%s: %v", c.cmd, r.err)
		}
	}
}

func TestDBBlueGreenList(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /databases/db_1", 200, dbBody).on("GET /databases/db_1/blue-green", 200, `{"deployments":[`+blueGreenBody+`]}`)
	r := run(t, srv, "", "db", "blue-green", "list", "db_1")
	if r.err != nil {
		t.Fatal(r.err)
	}
	if !strings.Contains(r.stdout, "dbbg_1") || !strings.Contains(r.stdout, "pln_large") {
		t.Fatalf("list = %q", r.stdout)
	}
}

// A version upgrade sends the version; the list shows it, and a failed
// deployment's reason.
func TestDBBlueGreenVersionUpgrade(t *testing.T) {
	f, srv := newFakeAPI(t)
	failed := strings.Replace(strings.Replace(blueGreenBody, `"18"`, `"19"`, 1), `"provisioning"`, `"failed","failure_code":"DATABASE_UPGRADE_LARGE_OBJECTS"`, 1)
	f.on("GET /databases/db_1", 200, dbBody).on("POST /databases/db_1/blue-green", 202, blueGreenBody).
		on("GET /databases/db_1/blue-green", 200, `{"deployments":[`+failed+`]}`)
	if r := run(t, srv, "", "db", "blue-green", "create", "db_1", "--engine-version", "19", "--yes"); r.err != nil {
		t.Fatal(r.err)
	}
	if got := f.sentJSON("POST", "/databases/db_1/blue-green"); got["target_engine_version"] != "19" || len(got) != 1 {
		t.Fatalf("body = %v", got)
	}
	r := run(t, srv, "", "db", "blue-green", "list", "db_1")
	if r.err != nil {
		t.Fatal(r.err)
	}
	for _, want := range []string{"VERSION", "19", "failed (DATABASE_UPGRADE_LARGE_OBJECTS)"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("list output lacks %q:\n%s", want, r.stdout)
		}
	}
}
