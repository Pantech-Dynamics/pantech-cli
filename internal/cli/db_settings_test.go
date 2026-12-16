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
