package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const focusCSV = "BilledCost,BillingCurrency,ChargeCategory\n12.50,USD,Usage\n"

func TestBillingFocusCSVToStdout(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /billing/focus", 200, focusCSV)
	r := run(t, srv, "", "billing", "focus", "--month", "2026-11")
	if r.err != nil {
		t.Fatal(r.err)
	}
	if r.stdout != focusCSV {
		t.Fatalf("stdout %q", r.stdout)
	}
	calls := f.sent("GET", "/billing/focus")
	if len(calls) != 1 || calls[0].Query != "format=csv&month=2026-11" || calls[0].Header.Get("Accept") != "text/csv" {
		t.Fatalf("calls %+v", calls)
	}
}

func TestBillingFocusJSONToFile(t *testing.T) {
	f, srv := newFakeAPI(t)
	body := `{"month":"2026-11","focus_version":"1.2","columns":["BilledCost"],"rows":[{"BilledCost":"12.50"}]}`
	f.on("GET /billing/focus", 200, body)
	out := filepath.Join(t.TempDir(), "focus.json")

	r := run(t, srv, "", "billing", "focus", "--month", "2026-11", "--format", "json", "--output", out)
	if r.err != nil {
		t.Fatal(r.err)
	}
	if got, err := os.ReadFile(out); err != nil || string(got) != body {
		t.Fatalf("file %q, err %v", got, err)
	}
	if r.stdout != "" || !strings.Contains(r.stderr, "Saved the FOCUS export for 2026-11 to "+out) {
		t.Fatalf("stdout %q stderr %q", r.stdout, r.stderr)
	}
	if calls := f.sent("GET", "/billing/focus"); calls[0].Query != "format=json&month=2026-11" || calls[0].Header.Get("Accept") != "application/json" {
		t.Fatalf("calls %+v", calls)
	}

	// The file is there now: kept without --force.
	r = run(t, srv, "", "billing", "focus", "--month", "2026-11", "--format", "json", "--output", out)
	if r.err == nil || !strings.Contains(r.err.Error(), "--force") {
		t.Fatalf("err = %v", r.err)
	}
	if len(f.sent("GET", "/billing/focus")) != 1 {
		t.Fatal("asked the API before refusing to overwrite")
	}
	if r := run(t, srv, "", "billing", "focus", "--month", "2026-11", "--json", "-o", out, "--force"); r.err != nil {
		t.Fatal(r.err)
	}
	if calls := f.sent("GET", "/billing/focus"); calls[1].Query != "format=json&month=2026-11" {
		t.Fatalf("--json did not ask for JSON: %+v", calls[1])
	}
}

func TestBillingFocusUsageErrors(t *testing.T) {
	_, srv := newFakeAPI(t)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--month", "2026-13"}, "--month must be"},
		{[]string{"--month", "11-2026"}, "--month must be"},
		{[]string{"--month", "2026-11", "--format", "xml"}, "--format must be csv or json"},
		{[]string{"--month", "2026-11", "--format", "csv", "--json"}, "--json gives JSON"},
	} {
		r := run(t, srv, "", append([]string{"billing", "focus"}, c.args...)...)
		if r.err == nil || !strings.Contains(r.err.Error(), c.want) || !IsUsage(r.err) {
			t.Errorf("%v: err = %v, want a usage error with %q", c.args, r.err, c.want)
		}
	}
	if r := run(t, srv, "", "billing", "focus"); r.err == nil || !strings.Contains(r.err.Error(), `"month" not set`) {
		t.Errorf("no --month: err = %v", r.err)
	}
}

func TestBillingFocusFutureMonth(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /billing/focus", 400, `{"status":400,"code":"INVALID_MONTH","detail":"month is in the future."}`)
	r := run(t, srv, "", "billing", "focus", "--month", "2099-01")
	if r.err == nil || !strings.Contains(r.err.Error(), "month is in the future") || !strings.Contains(r.err.Error(), "past or the current month") {
		t.Fatalf("err = %v", r.err)
	}
}
