package cli

import (
	"strings"
	"testing"
)

// Point-in-time recovery: --pitr on update, and a copy at a time on create.

func TestDBUpdatePITR(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /databases/db_1", 200, dbBody).
		on("PATCH /databases/db_1", 200, dbBody)
	if r := run(t, srv, "", "db", "update", "db_1", "--backup-retention", "7", "--pitr"); r.err != nil {
		t.Fatal(r.err)
	}
	if got := f.sentJSON("PATCH", "/databases/db_1")["pitr_enabled"]; got != true {
		t.Fatalf("pitr_enabled = %v, want true", got)
	}
}

func TestDBUpdatePITROff(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /databases/db_1", 200, dbBody).
		on("PATCH /databases/db_1", 200, dbBody)
	if r := run(t, srv, "", "db", "update", "db_1", "--pitr=false"); r.err != nil {
		t.Fatal(r.err)
	}
	if got := f.sentJSON("PATCH", "/databases/db_1")["pitr_enabled"]; got != false {
		t.Fatalf("pitr_enabled = %v, want false", got)
	}
}

func TestDBCreateAtAPointInTime(t *testing.T) {
	f, create := dbCreateAPI(t, strings.Replace(strings.Replace(dbAccepted, "%s", "true", 1), "%s", `"`+generated+`"`, 1))
	r := create("", "--restore-from", "db_src0000000000000000000000", "--restore-time", "2026-12-15T03:46:30Z")
	if r.err != nil {
		t.Fatal(r.err)
	}
	body := f.sentJSON("POST", "/databases")
	if body["restore_from_database_id"] != "db_src0000000000000000000000" || body["restore_target_time"] != "2026-12-15T03:46:30Z" {
		t.Fatalf("body = %v", body)
	}
}

func TestDBCreateAtAPointInTimeRefusesBadFlags(t *testing.T) {
	for name, args := range map[string][]string{
		"no time":   {"--restore-from", "db_src0000000000000000000000"},
		"no source": {"--restore-time", "2026-12-15T03:46:30Z"},
		"bad time":  {"--restore-from", "db_src0000000000000000000000", "--restore-time", "yesterday"},
	} {
		f, create := dbCreateAPI(t, dbAccepted)
		if r := create("", args...); !IsUsage(r.err) {
			t.Errorf("%s: err = %v", name, r.err)
		}
		if len(f.sent("POST", "/databases")) != 0 {
			t.Errorf("%s: ordered anyway", name)
		}
	}
}

func TestDBGetShowsTheRestoreWindow(t *testing.T) {
	f, srv := newFakeAPI(t)
	withWindow := strings.Replace(dbBody, `"admin_username"`, `"pitr_enabled":true,"earliest_restorable_time":"2026-12-14T02:02:00Z","latest_restorable_time":"2026-12-15T09:55:00Z","admin_username"`, 1)
	f.on("GET /databases/db_1", 200, withWindow)
	r := run(t, srv, "", "db", "get", "db_1")
	if r.err != nil {
		t.Fatal(r.err)
	}
	if !strings.Contains(r.stdout, "2026-12-14T02:02:00Z to 2026-12-15T09:55:00Z") {
		t.Fatalf("no restore window in:\n%s", r.stdout)
	}
}
