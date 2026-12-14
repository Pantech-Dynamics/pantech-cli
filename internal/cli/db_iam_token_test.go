package cli

import (
	"strings"
	"testing"
)

const iamTokenBody = `{"login":"pantech_iam_k3v9x0q2m7d1w8ab","token":"tok-secret","database_user":"app","expires_at":"2026-12-14T10:15:00Z"}`

// The login acts as --user; the request has no Idempotency-Key, since a
// token is never kept to replay.
func TestDBIAMToken(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /databases/db_1", 200, dbBody).on("POST /databases/db_1/iam-token", 200, iamTokenBody)
	r := run(t, srv, "", "db", "iam-token", "db_1", "--user", "app")
	if r.err != nil {
		t.Fatal(r.err)
	}
	if got := f.sentJSON("POST", "/databases/db_1/iam-token"); got["database_user"] != "app" || len(got) != 1 {
		t.Fatalf("body = %v", got)
	}
	if c := f.sent("POST", "/databases/db_1/iam-token"); len(c) != 1 || c[0].IdempotencyKey != "" {
		t.Fatalf("calls = %+v, want one with no Idempotency-Key", c)
	}
	for _, want := range []string{"pantech_iam_k3v9x0q2m7d1w8ab", "tok-secret", "app", "2026-12-14T10:15:00Z"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, r.stdout)
		}
	}
}

// --quiet prints the token alone, for a password variable.
func TestDBIAMTokenQuiet(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /databases/db_1", 200, dbBody).on("POST /databases/db_1/iam-token", 200, iamTokenBody)
	r := run(t, srv, "", "db", "iam-token", "db_1", "--user", "app", "-q")
	if r.err != nil || strings.TrimSpace(r.stdout) != "tok-secret" {
		t.Fatalf("stdout = %q, err = %v", r.stdout, r.err)
	}
}

func TestDBIAMTokenNeedsUser(t *testing.T) {
	f, srv := newFakeAPI(t)
	r := run(t, srv, "", "db", "iam-token", "db_1")
	if r.err == nil || len(f.sent("POST", "/databases/db_1/iam-token")) != 0 {
		t.Fatalf("no --user must refuse and send nothing: %v", r.err)
	}
}

// A 503 is not retried: a second request would make a second login.
func TestDBIAMTokenNotRetried(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /databases/db_1", 200, dbBody).
		on("POST /databases/db_1/iam-token", 503, `{"code":"DATABASE_SERVER_UNREACHABLE","title":"Unavailable","status":503}`)
	r := run(t, srv, "", "db", "iam-token", "db_1", "--user", "app")
	if r.err == nil || len(f.sent("POST", "/databases/db_1/iam-token")) != 1 {
		t.Fatalf("err = %v, calls = %d; want one call and an error", r.err, len(f.sent("POST", "/databases/db_1/iam-token")))
	}
}

func TestDBUpdateTemporaryLogins(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /databases/db_1", 200, dbBody).on("PATCH /databases/db_1", 200, dbBody)
	if r := run(t, srv, "", "db", "update", "db_1", "--temporary-logins"); r.err != nil {
		t.Fatal(r.err)
	}
	if got := f.sentJSON("PATCH", "/databases/db_1"); got["iam_auth_enabled"] != true || len(got) != 1 {
		t.Fatalf("body = %v", got)
	}
}
