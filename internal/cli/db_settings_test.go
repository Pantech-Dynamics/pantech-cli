package cli

import (
	"strings"
	"testing"
)

func TestDBCreateSendsServerSettings(t *testing.T) {
	create := []string{"db", "create", "--name", "app", "--engine", "mysql", "--version", "8.4", "--plan", "starter", "--zone", "af-abj-1", "--yes", "--no-wait"}
	accepted := strings.Replace(strings.Replace(dbAccepted, "%s", "false", 1), "%s", "null", 1)
	f, srv := newFakeAPI(t)
	f.on("GET /plans", 200, plansBody).on("POST /databases", 202, accepted)
	r := run(t, srv, "", append(create, "--port", "5544", "--charset", "latin1", "--collation", "latin1_bin",
		"--timezone", "Africa/Lagos", "--initial-db", "shop", "--audit-logging", "--auto-pause-minutes", "60", "--iops", "6000")...)
	if r.err != nil {
		t.Fatal(r.err)
	}
	got := f.sentJSON("POST", "/databases")
	for k, v := range map[string]any{
		"custom_port": float64(5544), "charset": "latin1", "collation": "latin1_bin", "timezone": "Africa/Lagos",
		"initial_database_name": "shop", "audit_logging_enabled": true, "auto_pause_minutes": float64(60),
		"storage_tier": "provisioned_iops", "provisioned_iops": float64(6000),
	} {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}

	// Left out, none is sent: the engine's own defaults apply.
	f, srv = newFakeAPI(t)
	f.on("GET /plans", 200, plansBody).on("POST /databases", 202, accepted)
	if r := run(t, srv, "", create...); r.err != nil {
		t.Fatal(r.err)
	}
	got = f.sentJSON("POST", "/databases")
	for _, k := range []string{"custom_port", "charset", "collation", "timezone", "initial_database_name", "audit_logging_enabled", "auto_pause_minutes", "storage_tier", "provisioned_iops"} {
		if v, ok := got[k]; ok {
			t.Errorf("sent %s = %v without its flag", k, v)
		}
	}

	if r := run(t, srv, "", append(create, "--storage-tier", "provisioned_iops")...); !IsUsage(r.err) {
		t.Fatalf("the tier without --iops: err = %v", r.err)
	}
}

func TestDBUpdateAuditLogAndAutoPause(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /databases/db_1", 200, dbBody).on("PATCH /databases/db_1", 200, dbBody)
	if r := run(t, srv, "", "db", "update", "db_1", "--audit-logging=false", "--auto-pause-minutes", "0"); r.err != nil {
		t.Fatal(r.err)
	}
	got := f.sentJSON("PATCH", "/databases/db_1")
	if len(got) != 2 || got["audit_logging_enabled"] != false || got["auto_pause_minutes"] != float64(0) {
		t.Fatalf("sent %v", got)
	}
}

func TestDBPublicAccess(t *testing.T) {
	f, srv := newFakeAPI(t)
	body := strings.Replace(dbBody, `"port":5432,`, `"port":5432,"publicly_accessible":true,"public_endpoint":"db-1-public.af-abj-2.db.example.com",`, 1)
	f.on("GET /databases/db_1", 200, body).on("PATCH /databases/db_1", 200, body)
	// It costs money, so it is not sent without an answer.
	if r := run(t, srv, "", "db", "update", "db_1", "--public-access"); r.err == nil || len(f.sent("PATCH", "/databases/db_1")) != 0 {
		t.Fatalf("sent without a confirmation: %v", r.err)
	}
	if r := run(t, srv, "", "db", "update", "db_1", "--public-access", "--yes"); r.err != nil {
		t.Fatal(r.err)
	}
	if got := f.sentJSON("PATCH", "/databases/db_1"); len(got) != 1 || got["publicly_accessible"] != true {
		t.Fatalf("sent %v", got)
	}
	if r := run(t, srv, "", "db", "get", "db_1"); !strings.Contains(r.stdout, "db-1-public.af-abj-2.db.example.com:5432") {
		t.Fatalf("get shows:\n%s", r.stdout)
	}
}
