package cli

import (
	"strings"
	"testing"
)

func TestDBPoolingOn(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /databases/db_1", 200, dbBody).
		on("PUT /databases/db_1/pooling", 202, opAccepted).
		on("GET /operations/op_7", 200, opSucceeded)
	r := run(t, srv, "", "db", "pooling", "on", "db_1", "--mode", "session", "--size", "40", "--yes")
	if r.err != nil {
		t.Fatal(r.err)
	}
	got := f.sentJSON("PUT", "/databases/db_1/pooling")
	if got["enabled"] != true || got["pool_mode"] != "session" || got["pool_size"] != float64(40) || len(got) != 3 {
		t.Fatalf("body = %v", got)
	}
}

// Defaults are the server's: nothing is sent for a mode or size not given.
func TestDBPoolingOnSendsOnlyWhatIsGiven(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /databases/db_1", 200, dbBody).on("PUT /databases/db_1/pooling", 202, opAccepted)
	if r := run(t, srv, "", "db", "pooling", "on", "db_1", "--yes", "--no-wait"); r.err != nil {
		t.Fatal(r.err)
	}
	if got := f.sentJSON("PUT", "/databases/db_1/pooling"); got["enabled"] != true || len(got) != 1 {
		t.Fatalf("body = %v", got)
	}
}

// Turning it on costs money, so it asks; with no terminal and no --yes it
// refuses and sends nothing.
func TestDBPoolingOnRefusesWithoutYes(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /databases/db_1", 200, dbBody)
	r := run(t, srv, "", "db", "pooling", "on", "db_1")
	if r.err == nil || len(f.sent("PUT", "/databases/db_1/pooling")) != 0 {
		t.Fatalf("on without --yes must refuse and send nothing: %v", r.err)
	}
}

// Turning it off costs nothing, so it does not ask.
func TestDBPoolingOff(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /databases/db_1", 200, dbBody).on("PUT /databases/db_1/pooling", 202, opAccepted)
	if r := run(t, srv, "", "db", "pooling", "off", "db_1", "--no-wait"); r.err != nil {
		t.Fatal(r.err)
	}
	if got := f.sentJSON("PUT", "/databases/db_1/pooling"); got["enabled"] != false || len(got) != 1 {
		t.Fatalf("body = %v", got)
	}
}

func TestDBCreateRefusesPooling(t *testing.T) {
	f, create := dbCreateAPI(t, strings.Replace(strings.Replace(dbAccepted, "%s", "false", 1), "%s", "null", 1))
	r := create("", "--pooling")
	if r.err == nil || !strings.Contains(r.err.Error(), "pantech db pooling on") {
		t.Fatalf("err = %v", r.err)
	}
	if len(f.sent("POST", "/databases")) != 0 {
		t.Fatal("create sent with --pooling")
	}
}

func TestDBGetShowsThePooler(t *testing.T) {
	body := strings.Replace(dbBody, `"port":5432,`, `"port":5432,"pooling_enabled":true,"pool_mode":"transaction","pool_size":25,"pooled_port":6432,`, 1)
	f, srv := newFakeAPI(t)
	f.on("GET /databases/db_1", 200, body)
	r := run(t, srv, "", "db", "get", "db_1")
	if r.err != nil || !strings.Contains(r.stdout, "db-1.af-abj-1.db.pantechdynamics.com:6432") {
		t.Fatalf("stdout %q err %v", r.stdout, r.err)
	}
}
