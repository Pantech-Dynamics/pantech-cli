package cli

import "testing"

func TestDBUpdateBackupsMaintenanceAutoscaling(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /databases/db_1", 200, dbBody).
		on("PATCH /databases/db_1", 200, dbBody)
	r := run(t, srv, "", "db", "update", "db_1",
		"--backup-retention", "7", "--backup-hour", "2",
		"--auto-minor-upgrade", "--maintenance-day", "sun", "--maintenance-hour", "3",
		"--storage-autoscale", "--max-storage-gb", "200")
	if r.err != nil {
		t.Fatal(r.err)
	}
	got := f.sentJSON("PATCH", "/databases/db_1")
	want := map[string]any{
		"backup_retention_days": float64(7), "backup_window_hour_utc": float64(2),
		"auto_minor_version_upgrade": true, "maintenance_window_day": float64(0), "maintenance_window_hour_utc": float64(3),
		"storage_autoscaling_enabled": true, "max_storage_gb": float64(200),
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
	if _, ok := got["name"]; ok {
		t.Error("sent a field that was not passed")
	}
}

func TestDBUpdateTurnsBackupsOffAndRefusesBadDay(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /databases/db_1", 200, dbBody).
		on("PATCH /databases/db_1", 200, dbBody)
	if r := run(t, srv, "", "db", "update", "db_1", "--backup-retention", "0"); r.err != nil {
		t.Fatal(r.err)
	}
	if got := f.sentJSON("PATCH", "/databases/db_1")["backup_retention_days"]; got != float64(0) {
		t.Fatalf("backup_retention_days = %v, want 0", got)
	}
	if r := run(t, srv, "", "db", "update", "db_1", "--maintenance-day", "someday"); !IsUsage(r.err) {
		t.Fatalf("bad day: err = %v", r.err)
	}
	if r := run(t, srv, "", "db", "update", "db_1"); !IsUsage(r.err) {
		t.Fatalf("nothing to change: err = %v", r.err)
	}
}

func TestParseWeekday(t *testing.T) {
	for in, want := range map[string]int{"sun": 0, "Monday": 1, "sat": 6, "3": 3} {
		if got, err := parseWeekday(in); err != nil || got != want {
			t.Errorf("parseWeekday(%q) = %d, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "su", "7", "funday"} {
		if _, err := parseWeekday(bad); err == nil {
			t.Errorf("parseWeekday(%q) accepted", bad)
		}
	}
}
