package cli

import (
	"strings"
	"testing"
)

func TestDBCreateWithAStandby(t *testing.T) {
	f, create := dbCreateAPI(t, strings.Replace(strings.Replace(dbAccepted, "%s", "false", 1), "%s", "null", 1))
	if r := create("", "--standby", "--no-wait"); r.err != nil {
		t.Fatal(r.err)
	}
	if got := f.sentJSON("POST", "/databases"); got["ha_enabled"] != true {
		t.Fatalf("body = %v", got)
	}
}

func TestDBReplicaCreate(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /databases/db_1", 200, dbBody).on("POST /databases/db_1/replicas", 202, opAccepted)
	if r := run(t, srv, "", "db", "replicas", "create", "db_1", "--name", "app-ro", "--yes", "--no-wait"); r.err != nil {
		t.Fatal(r.err)
	}
	if got := f.sentJSON("POST", "/databases/db_1/replicas"); got["name"] != "app-ro" || len(got) != 1 {
		t.Fatalf("body = %v", got)
	}
}

// Promote and failover cannot be undone, so they ask first.
func TestDBPromoteAndFailoverAsk(t *testing.T) {
	for _, c := range []struct{ cmd, path string }{{"promote", "/databases/db_1/promote"}, {"failover", "/databases/db_1/failover"}} {
		f, srv := newFakeAPI(t)
		f.on("GET /databases/db_1", 200, dbBody).on("POST "+c.path, 202, opAccepted)
		if r := run(t, srv, "", "db", c.cmd, "db_1"); r.err == nil || len(f.sent("POST", c.path)) != 0 {
			t.Fatalf("%s without --yes must refuse: %v", c.cmd, r.err)
		}
		if r := run(t, srv, "", "db", c.cmd, "db_1", "--yes", "--no-wait"); r.err != nil || len(f.sent("POST", c.path)) != 1 {
			t.Fatalf("%s: %v", c.cmd, r.err)
		}
	}
}
