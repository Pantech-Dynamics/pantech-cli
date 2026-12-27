package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const httpsLBBody = `{"id":"lb_1","name":"web","kind":"appliance","zone_id":"af-abj-1","protocol":"https","algorithm":"roundrobin","public_port":443,"private_port":80,
"members":[],"desired_state":"present","observed_state":"active","appliance":{"vcpu":2,"memory_mb":2048,"waf_capable":true},
"security":{"waf":{"mode":"detect","paranoia":1,"fail_closed":false,"body_inspect_limit_kb":16,"disabled_rule_ids":[942100],"exclusions":[]},
"rate_limits":[{"path_prefix":"/login","requests":10,"window_seconds":60,"key":"ip","action":"429"}],"ip_allow":[],"ip_deny":["203.0.113.0/24"],
"geo":{"block_countries":[],"allow_countries":[]},"trusted_proxies":{"preset":"none","cidrs":[],"header":null},"cidr_presets":[]},
"waf_status":{"state":"active","reported_at":"2026-12-27T09:00:00Z","engine_down_since":null}}`

func lbSecurityAPI(t *testing.T, lb string) (*fakeAPI, func(args ...string) result) {
	f, srv := newFakeAPI(t)
	f.on("GET /load-balancers/lb_1", 200, lb).
		on("PUT /load-balancers/lb_1/security", 202, `{"operation_id":"op_1","resource_id":"lb_1"}`).
		on("GET /operations/op_1", 200, `{"id":"op_1","status":"succeeded"}`)
	return f, func(args ...string) result { return run(t, srv, "", args...) }
}

func TestLBSecurityShow(t *testing.T) {
	_, cli := lbSecurityAPI(t, httpsLBBody)
	r := cli("lb", "security", "show", "lb_1")
	if r.err != nil {
		t.Fatal(r.err)
	}
	for _, want := range []string{"detect, paranoia 1, body 16 KiB", "engine active", "942100", "/login: 10 per 60s per ip, then 429", "203.0.113.0/24", "WAF capable"} {
		if !strings.Contains(r.stdout, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, r.stdout)
		}
	}
	r = cli("lb", "security", "show", "lb_1", "--json")
	var got map[string]json.RawMessage
	if r.err != nil || json.Unmarshal([]byte(r.stdout), &got) != nil || got["security"] == nil || got["waf_status"] == nil {
		t.Fatalf("json %q err %v", r.stdout, r.err)
	}
}

func TestLBSecuritySetChangesOnlyWhatIsPassed(t *testing.T) {
	f, cli := lbSecurityAPI(t, httpsLBBody)
	r := cli("lb", "security", "set", "lb_1", "--waf", "block", "--exclude", "/api/upload=920420,920430", "--deny", "none",
		"--rate-limit", "path=/api,requests=100,window=1m,key=ip_path,action=deny", "--trust-cloudflare", "--only-cloudflare", "--yes")
	if r.err != nil {
		t.Fatal(r.err)
	}
	got := f.sentJSON("PUT", "/load-balancers/lb_1/security")
	want := map[string]any{
		"waf": map[string]any{"mode": "block", "paranoia": float64(1), "body_inspect_limit_kb": float64(16), "disabled_rule_ids": []any{float64(942100)},
			"exclusions": []any{map[string]any{"path_prefix": "/api/upload", "rule_ids": []any{float64(920420), float64(920430)}}}},
		"rate_limits":     []any{map[string]any{"path_prefix": "/api", "requests": float64(100), "window_seconds": float64(60), "key": "ip_path", "action": "deny"}},
		"trusted_proxies": map[string]any{"preset": "cloudflare"},
		"cidr_presets":    []any{"cloudflare"},
	}
	if !reflect.DeepEqual(got, want) {
		gotJSON, _ := json.Marshal(got)
		wantJSON, _ := json.Marshal(want)
		t.Fatalf("body = %s\nwant   %s", gotJSON, wantJSON)
	}
}

func TestLBSecuritySetAsksAndNamesTheCharge(t *testing.T) {
	off := strings.Replace(httpsLBBody, `"mode":"detect"`, `"mode":"off"`, 1)
	f, cli := lbSecurityAPI(t, off)
	r := cli("lb", "security", "set", "lb_1", "--waf", "detect")
	if r.err == nil || !strings.Contains(r.err.Error(), "billed monthly") || !strings.Contains(r.err.Error(), "--yes") {
		t.Fatalf("err = %v", r.err)
	}
	if len(f.sent("PUT", "/load-balancers/lb_1/security")) != 0 {
		t.Fatal("changed without asking")
	}
}

func TestLBSecuritySetRefusesBadInputBeforeSending(t *testing.T) {
	for _, args := range [][]string{
		{"--waf", "on"},
		{"--paranoia", "5"},
		{"--body-limit-kb", "65"},
		{"--disable-rule", "abc"},
		{"--exclude", "api=1"},
		{"--exclude", "/a<script>=1"},
		{"--rate-limit", "requests=10"},
		{"--rate-limit", "requests=10,window=7200"},
		{"--rate-limit", "requests=10,window=60,key=user"},
		{"--rate-limit", "requests=10,window=60,action=drop"},
		{"--rate-limit", "requests=10,window=60,bogus=1"},
		{"--deny", "2001:db8::/32"},
		{"--allow", "not-an-ip"},
		{"--block-countries", "Nigeria"},
		{"--block-countries", "NG", "--allow-countries", "GH"},
		{"--proxy-header", "X-Client"},
		{},
	} {
		f, cli := lbSecurityAPI(t, httpsLBBody)
		r := cli(append([]string{"lb", "security", "set", "lb_1", "--yes"}, args...)...)
		if !IsUsage(r.err) {
			t.Fatalf("%v: err = %v, want a usage error", args, r.err)
		}
		if len(f.sent("PUT", "/load-balancers/lb_1/security")) != 0 {
			t.Fatalf("%v: sent anyway", args)
		}
	}
}

func TestLBSecuritySetFromFileRefusesUnknownFields(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.json")
	_ = os.WriteFile(good, []byte(`{"waf":{"mode":"block","paranoia":2},"ip_deny":["198.51.100.0/24"]}`), 0o600)
	bad := filepath.Join(dir, "bad.json")
	_ = os.WriteFile(bad, []byte(`{"waf":{"mode":"block","paranioa":2}}`), 0o600)
	f, cli := lbSecurityAPI(t, httpsLBBody)
	if r := cli("lb", "security", "set", "lb_1", "--from-file", bad, "--yes"); !IsUsage(r.err) || !strings.Contains(r.err.Error(), "paranioa") {
		t.Fatalf("err = %v", r.err)
	}
	if r := cli("lb", "security", "set", "lb_1", "--from-file", good, "--fail-closed", "--yes"); r.err != nil {
		t.Fatal(r.err)
	}
	want := map[string]any{"waf": map[string]any{"mode": "block", "paranoia": float64(2), "fail_closed": true}, "ip_deny": []any{"198.51.100.0/24"}}
	if got := f.sentJSON("PUT", "/load-balancers/lb_1/security"); !reflect.DeepEqual(got, want) {
		t.Fatalf("body = %v", got)
	}
}

func TestLBSecuritySetOnTCPOrSmallApplianceIsExplained(t *testing.T) {
	tcp := strings.Replace(httpsLBBody, `"protocol":"https"`, `"protocol":"tcp"`, 1)
	_, cli := lbSecurityAPI(t, tcp)
	if r := cli("lb", "security", "set", "lb_1", "--deny", "203.0.113.9", "--yes"); r.err == nil || !strings.Contains(r.err.Error(), "https appliance") {
		t.Fatalf("err = %v", r.err)
	}
	small := strings.NewReplacer(`"mode":"detect"`, `"mode":"off"`, `"waf_capable":true`, `"waf_capable":false`).Replace(httpsLBBody)
	f, cli := lbSecurityAPI(t, small)
	if r := cli("lb", "security", "set", "lb_1", "--waf", "block", "--yes"); r.err == nil || !strings.Contains(r.err.Error(), "--waf detect") {
		t.Fatalf("err = %v", r.err)
	}
	if len(f.sent("PUT", "/load-balancers/lb_1/security")) != 0 {
		t.Fatal("sent anyway")
	}
}

func TestLBWAFEvents(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /load-balancers/lb_1/waf-events", 200, `{"data":[{"id":"wev_1","occurred_at":"2026-12-27T09:00:00Z","rule_id":942100,"severity":"CRITICAL","message":"SQL Injection Attack","uri":"/search?q=1%27%20OR%201=1","client_ip":"203.0.113.4","action":"blocked","request_id":"req_1"}],"next_cursor":"c2"}`)
	r := run(t, srv, "", "lb", "waf-events", "lb_1", "--action", "blocked", "--rule", "942100", "--ip", "203.0.113.4", "--since", "2026-12-27T00:00:00Z")
	if r.err != nil {
		t.Fatal(r.err)
	}
	for _, want := range []string{"942100", "SQL Injection", "203.0.113.4", "/search"} {
		if !strings.Contains(r.stdout, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, r.stdout)
		}
	}
	if !strings.Contains(r.stderr, "--cursor c2") {
		t.Fatalf("stderr = %q", r.stderr)
	}
	q := f.sent("GET", "/load-balancers/lb_1/waf-events")[0].Query
	for _, want := range []string{"action=blocked", "rule_id=942100", "client_ip=203.0.113.4", "since=2026-12-27T00%3A00%3A00Z", "limit=50"} {
		if !strings.Contains(q, want) {
			t.Fatalf("query %q lacks %q", q, want)
		}
	}
	for _, args := range [][]string{{"--action", "allowed"}, {"--ip", "nope"}, {"--since", "yesterday"}, {"--limit", "0"}} {
		if r := run(t, srv, "", append([]string{"lb", "waf-events", "lb_1"}, args...)...); !IsUsage(r.err) {
			t.Fatalf("%v: err = %v", args, r.err)
		}
	}
}

func TestLBCreateWithWAF(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /load-balancers", 202, `{"operation_id":"op_1","resource_id":"lb_1","status":"submitting"}`)
	r := run(t, srv, "", "lb", "create", "--name", "web", "--zone", "af-abj-1", "--port", "443", "--protocol", "https", "--certificate", "cert_1", "--waf", "detect", "--no-wait")
	if r.err == nil || !strings.Contains(r.err.Error(), "WAF add-on") {
		t.Fatalf("err = %v, want the WAF charge asked about", r.err)
	}
	if r := run(t, srv, "", "lb", "create", "--name", "web", "--zone", "af-abj-1", "--port", "443", "--protocol", "https", "--certificate", "cert_1", "--waf", "detect", "--no-wait", "--yes"); r.err != nil {
		t.Fatal(r.err)
	}
	if got := f.sentJSON("POST", "/load-balancers")["security"]; !reflect.DeepEqual(got, map[string]any{"waf": map[string]any{"mode": "detect"}}) {
		t.Fatalf("security = %v", got)
	}
	for _, args := range [][]string{
		{"--name", "web", "--zone", "af-abj-1", "--port", "80", "--waf", "block"},
		{"--name", "web", "--zone", "af-abj-1", "--port", "443", "--protocol", "https", "--certificate", "cert_1", "--waf", "strict"},
	} {
		if r := run(t, srv, "", append([]string{"lb", "create", "--yes"}, args...)...); !IsUsage(r.err) {
			t.Fatalf("%v: err = %v", args, r.err)
		}
	}
}

func TestLBGetShowsTheWAF(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /load-balancers/lb_1", 200, httpsLBBody)
	r := run(t, srv, "", "lb", "get", "lb_1")
	if r.err != nil || !strings.Contains(r.stdout, "detect") || !strings.Contains(r.stdout, "pantech lb security show web") {
		t.Fatalf("stdout %q err %v", r.stdout, r.err)
	}
}

func TestIPPresetsGet(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /ip-presets/cloudflare", 200, `{"name":"cloudflare","cidrs":["173.245.48.0/20","103.21.244.0/22"],"updated_at":"2026-12-27T00:00:00Z","source":"https://www.cloudflare.com/ips-v4"}`)
	r := run(t, srv, "", "ip-presets", "get", "cloudflare", "--quiet")
	if r.err != nil || r.stdout != "173.245.48.0/20\n103.21.244.0/22\n" {
		t.Fatalf("stdout %q err %v", r.stdout, r.err)
	}
	if r := run(t, srv, "", "ip-presets", "get", "other"); !IsUsage(r.err) {
		t.Fatalf("err = %v", r.err)
	}
}
