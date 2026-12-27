package cli

import (
	"reflect"
	"strconv"
	"strings"
	"testing"
)

const tunnelBody = `{"id":"tun_1","name":"my-app","hostname":"my-app.example.test","url":"https://my-app.example.test","description":"demo","status":"online",
"takedown_reason":null,"connections":[{"edge":"edge-a","client_version":"1.0.0","os":"linux","arch":"amd64","client_address":"198.51.100.7","connected_at":"2026-12-27T09:00:00Z"}],
"last_seen_at":"2026-12-27T09:05:00Z","traffic_this_month":{"bytes_in":1048576,"bytes_out":2097152,"requests":42},
"custom_domains":[{"id":"tud_1","hostname":"app.example.com","status":"verified","serving":true}],"run_command":"pantech-tunnel http <port> --name my-app","created_at":"2026-12-27T08:00:00Z"}`

const tunnelSummaryFree = `{"domain":"example.test","edges":[],"client_download_url":"https://downloads.example.test/tunnel","period_start":"2026-12-01T00:00:00Z","period_end":"2027-01-01T00:00:00Z",
"tunnels":0,"free_tunnels":1,"billable_tunnels":0,"max_tunnels":25,"data_bytes":0,"free_data_bytes":10737418240,"billable_data_bytes":0,"data_capped":true,"interstitial":true,
"prices":{"currency":"NGN","extra_tunnel_monthly_minor":300000,"data_per_gb_micros":50000000000}}`

const tunnelDomainBody = `{"id":"tud_1","tunnel_id":"tun_1","hostname":"app.example.com","status":"pending_verification","serving":false,
"records":[{"type":"CNAME","name":"app.example.com","value":"my-app.example.test","found":false},{"type":"TXT","name":"_pantech-tunnel.app.example.com","value":"tok","found":true}],
"certificate_id":null,"verified_at":null,"verification_deadline_at":"2026-12-30T09:00:00Z","created_at":"2026-12-27T09:00:00Z"}`

func TestTunnelListAndGetByName(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /tunnels", 200, `{"data":[`+tunnelBody+`],"next_cursor":null}`).on("GET /tunnels/tun_1", 200, tunnelBody)
	r := run(t, srv, "", "tunnel", "list")
	if r.err != nil || !strings.Contains(r.stdout, "https://my-app.example.test") || !strings.Contains(r.stdout, "3.0 MiB") {
		t.Fatalf("stdout %q err %v", r.stdout, r.err)
	}
	r = run(t, srv, "", "tunnel", "get", "my-app")
	if r.err != nil {
		t.Fatal(r.err)
	}
	for _, want := range []string{"198.51.100.7", "edge-a", "app.example.com (verified, serving)", "42 requests", "pantech-tunnel http"} {
		if !strings.Contains(r.stdout+r.stderr, want) {
			t.Fatalf("output lacks %q:\n%s%s", want, r.stdout, r.stderr)
		}
	}
}

func TestTunnelCreateFreeAsksNothing(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /tunnel-summary", 200, tunnelSummaryFree).on("POST /tunnels", 201, tunnelBody)
	r := run(t, srv, "", "tunnel", "create", "--name", "my-app", "--description", "demo")
	if r.err != nil {
		t.Fatal(r.err)
	}
	if got := f.sentJSON("POST", "/tunnels"); !reflect.DeepEqual(got, map[string]any{"name": "my-app", "description": "demo"}) {
		t.Fatalf("body = %v", got)
	}
	if !strings.Contains(r.stderr, "pantech tunnel run my-app") {
		t.Fatalf("stderr = %q", r.stderr)
	}
}

func TestTunnelCreateBilledAsksFirst(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /tunnel-summary", 200, strings.Replace(tunnelSummaryFree, `"tunnels":0`, `"tunnels":1`, 1)).on("POST /tunnels", 201, tunnelBody)
	r := run(t, srv, "", "tunnel", "create")
	if r.err == nil || !strings.Contains(r.err.Error(), "NGN 3,000.00") || !strings.Contains(r.err.Error(), "--yes") {
		t.Fatalf("err = %v", r.err)
	}
	if len(f.sent("POST", "/tunnels")) != 0 {
		t.Fatal("created without asking")
	}
	if r := run(t, srv, "", "tunnel", "create", "--yes"); r.err != nil {
		t.Fatal(r.err)
	}
	if got := f.sentJSON("POST", "/tunnels"); len(got) != 0 {
		t.Fatalf("body = %v, want {} for a random name", got)
	}
}

func TestTunnelCreateChecksTheName(t *testing.T) {
	_, srv := newFakeAPI(t)
	for _, name := range []string{"ab", "My-App", "my-app-", "1app", strings.Repeat("a", 41), "my_app"} {
		if r := run(t, srv, "", "tunnel", "create", "--name", name); !IsUsage(r.err) {
			t.Fatalf("%q: err = %v, want a usage error", name, r.err)
		}
	}
}

func TestTunnelCreateExplainsErrors(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /tunnel-summary", 403, `{"status":403,"code":"TUNNELS_NOT_ENABLED","detail":"Not enabled."}`).
		on("POST /tunnels", 403, `{"status":403,"code":"TUNNELS_NOT_ENABLED","detail":"Not enabled."}`)
	if r := run(t, srv, "", "tunnel", "create", "--name", "my-app"); r.err == nil || !strings.Contains(r.err.Error(), "request access") {
		t.Fatalf("err = %v", r.err)
	}
}

func TestTunnelUpdateAndDelete(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("PATCH /tunnels/tun_1", 200, tunnelBody).on("DELETE /tunnels/tun_1", 204, "")
	if r := run(t, srv, "", "tunnel", "update", "tun_1", "--description", "new"); r.err != nil {
		t.Fatal(r.err)
	}
	if got := f.sentJSON("PATCH", "/tunnels/tun_1"); !reflect.DeepEqual(got, map[string]any{"description": "new"}) {
		t.Fatalf("body = %v", got)
	}
	if r := run(t, srv, "", "tunnel", "update", "tun_1"); !IsUsage(r.err) {
		t.Fatalf("err = %v", r.err)
	}
	if r := run(t, srv, "", "tunnel", "delete", "tun_1"); r.err == nil || !strings.Contains(r.err.Error(), "--yes") {
		t.Fatalf("err = %v", r.err)
	}
	if r := run(t, srv, "", "tunnel", "delete", "tun_1", "--yes"); r.err != nil || !strings.Contains(r.stderr, "Deleted") {
		t.Fatalf("stderr %q err %v", r.stderr, r.err)
	}
}

func TestTunnelSummaryAndRun(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /tunnel-summary", 200, tunnelSummaryFree).on("GET /tunnels", 200, `{"data":[`+tunnelBody+`],"next_cursor":null}`).on("GET /tunnels/tun_1", 200, tunnelBody)
	r := run(t, srv, "", "tunnel", "summary")
	if r.err != nil {
		t.Fatal(r.err)
	}
	for _, want := range []string{"0 of 25", "10.0 GiB free", "NGN 3,000.00 a month", "NGN 500.00 per GB", "stop at the free data", "warning page"} {
		if !strings.Contains(r.stdout, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, r.stdout)
		}
	}
	r = run(t, srv, "", "tunnel", "run", "my-app", "--port", "3000")
	if r.err != nil {
		t.Fatal(r.err)
	}
	for _, want := range []string{"https://downloads.example.test/tunnel", "pantech-tunnel login --code", "pantech-tunnel http 3000 --name my-app"} {
		if !strings.Contains(r.stdout, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, r.stdout)
		}
	}
}

func TestTunnelDomains(t *testing.T) {
	f, srv := newFakeAPI(t)
	verified := strings.NewReplacer(`"status":"pending_verification"`, `"status":"verified"`, `"certificate_id":null`, `"certificate_id":"cert_1"`, `"serving":false`, `"serving":true`).Replace(tunnelDomainBody)
	f.on("POST /tunnels/tun_1/domains", 201, tunnelDomainBody).
		on("GET /tunnels/tun_1/domains", 200, `{"data":[`+tunnelDomainBody+`],"next_cursor":null}`).
		on("POST /tunnels/tun_1/domains/tud_1/verify", 200, tunnelDomainBody).
		on("PATCH /tunnels/tun_1/domains/tud_1", 200, verified).
		on("DELETE /tunnels/tun_1/domains/tud_1", 204, "")
	r := run(t, srv, "", "tunnel", "domains", "add", "tun_1", "App.Example.com", "--certificate", "cert_1")
	if r.err != nil {
		t.Fatal(r.err)
	}
	if got := f.sentJSON("POST", "/tunnels/tun_1/domains"); !reflect.DeepEqual(got, map[string]any{"hostname": "app.example.com", "certificate_id": "cert_1"}) {
		t.Fatalf("body = %v", got)
	}
	for _, want := range []string{"CNAME", "my-app.example.test", "(not found yet)", "_pantech-tunnel.app.example.com", "add the DNS records"} {
		if !strings.Contains(r.stdout, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, r.stdout)
		}
	}
	if r := run(t, srv, "", "tunnel", "domains", "verify", "tun_1", "app.example.com"); r.err != nil {
		t.Fatal(r.err)
	}
	if r := run(t, srv, "", "tunnel", "domains", "attach-certificate", "tun_1", "app.example.com"); !IsUsage(r.err) {
		t.Fatalf("err = %v, want --certificate required", r.err)
	}
	if r := run(t, srv, "", "tunnel", "domains", "attach-certificate", "tun_1", "app.example.com", "--certificate", "cert_1"); r.err != nil || !strings.Contains(r.stdout, "Serving") {
		t.Fatalf("stdout %q err %v", r.stdout, r.err)
	}
	if got := f.sentJSON("PATCH", "/tunnels/tun_1/domains/tud_1"); !reflect.DeepEqual(got, map[string]any{"certificate_id": "cert_1"}) {
		t.Fatalf("body = %v", got)
	}
	f.calls = nil
	if r := run(t, srv, "", "tunnel", "domains", "detach-certificate", "tun_1", "tud_1", "--yes"); r.err != nil {
		t.Fatal(r.err)
	}
	if got := f.sentJSON("PATCH", "/tunnels/tun_1/domains/tud_1"); !reflect.DeepEqual(got, map[string]any{"certificate_id": nil}) {
		t.Fatalf("body = %v", got)
	}
	if r := run(t, srv, "", "tunnel", "domains", "remove", "tun_1", "app.example.com", "--yes"); r.err != nil {
		t.Fatal(r.err)
	}
	if r := run(t, srv, "", "tunnel", "domains", "remove", "tun_1", "other.example.com", "--yes"); r.err == nil || !strings.Contains(r.err.Error(), "no custom domain") {
		t.Fatalf("err = %v", r.err)
	}
}

func TestTunnelCredentials(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /tunnel-credentials", 201, `{"id":"tuc_1","name":"laptop","status":"pending_enrollment","enrollment_expires_at":"2026-12-27T09:15:00Z","last_used_at":null,"created_at":"2026-12-27T09:00:00Z","revoked_at":null,"secret":null,"enrollment_code":"ABCDE-FGHIJ","login_command":"pantech-tunnel login --code ABCDE-FGHIJ"}`).
		on("GET /tunnel-credentials", 200, `{"data":[{"id":"tuc_1","name":"laptop","status":"active","created_at":"2026-12-27T09:00:00Z"}],"next_cursor":null}`).
		on("DELETE /tunnel-credentials/tuc_1", 204, "")
	r := run(t, srv, "", "tunnel", "credentials", "create", "laptop", "--code")
	if r.err != nil {
		t.Fatal(r.err)
	}
	if r.stdout != "ABCDE-FGHIJ\n" {
		t.Fatalf("stdout = %q, want the code alone", r.stdout)
	}
	if got := f.sentJSON("POST", "/tunnel-credentials"); !reflect.DeepEqual(got, map[string]any{"name": "laptop", "enrollment": true}) {
		t.Fatalf("body = %v", got)
	}
	if r := run(t, srv, "", "tunnel", "credentials", "list"); r.err != nil || !strings.Contains(r.stdout, "laptop") {
		t.Fatalf("stdout %q err %v", r.stdout, r.err)
	}
	if r := run(t, srv, "", "tunnel", "credentials", "revoke", "laptop", "--yes"); r.err != nil {
		t.Fatal(r.err)
	}
	if len(f.sent("DELETE", "/tunnel-credentials/tuc_1")) != 1 {
		t.Fatal("not revoked")
	}
}

func TestTunnelCredentialSecretIsNeverRetried(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /tunnel-credentials", 503, `{"status":503,"code":"SERVICE_UNAVAILABLE","detail":"Try later."}`)
	r := run(t, srv, "", "tunnel", "credentials", "create", "ci")
	if r.err == nil || len(f.sent("POST", "/tunnel-credentials")) != 1 {
		t.Fatalf("err %v, %d attempts, want 1", r.err, len(f.sent("POST", "/tunnel-credentials")))
	}
	f.routes = map[string][]reply{}
	f.on("POST /tunnel-credentials", 201, `{"id":"tuc_2","name":"ci","status":"active","secret":"ptc_secretvalue","enrollment_code":null,"login_command":"pantech-tunnel login"}`)
	r = run(t, srv, "", "tunnel", "credentials", "create", "ci")
	if r.err != nil || r.stdout != "ptc_secretvalue\n" || !strings.Contains(r.stderr, "shown once") {
		t.Fatalf("stdout %q stderr %q err %v", r.stdout, r.stderr, r.err)
	}
	f.routes = map[string][]reply{}
	f.on("POST /tunnel-credentials", 409, `{"status":409,"code":"TUNNEL_CREDENTIAL_REPLAYED","detail":"Replayed."}`)
	if r := run(t, srv, "", "tunnel", "credentials", "create", "ci"); r.err == nil || !strings.Contains(r.err.Error(), "revoke the credential") {
		t.Fatalf("err = %v", r.err)
	}
}

// The login hint for a new secret pipes the credential in from the
// environment: the secret is printed once on stdout and never inside a
// command, even when an older API put it in login_command.
func TestTunnelCredentialSecretNeverInLoginCommand(t *testing.T) {
	const want = `printf '%s' "$PANTECH_TUNNEL_CREDENTIAL" | pantech-tunnel login --credential -`
	for name, login := range map[string]string{
		"stdin form from the API": want,
		"secret inline (old API)": "pantech-tunnel login --credential ptc_secretvalue",
		"empty":                   "",
	} {
		f, srv := newFakeAPI(t)
		f.on("POST /tunnel-credentials", 201, `{"id":"tuc_2","name":"ci","status":"active","secret":"ptc_secretvalue","enrollment_code":null,"login_command":`+strconv.Quote(login)+`}`)
		r := run(t, srv, "", "tunnel", "credentials", "create", "ci")
		if r.err != nil || r.stdout != "ptc_secretvalue\n" {
			t.Fatalf("%s: stdout %q err %v", name, r.stdout, r.err)
		}
		if strings.Contains(r.stderr, "ptc_") || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: stderr %q", name, r.stderr)
		}
	}
}

func TestTunnelDomainVerifyTakenElsewhere(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /tunnels/tun_1/domains", 200, `{"data":[`+tunnelDomainBody+`],"next_cursor":null}`).
		on("POST /tunnels/tun_1/domains/tud_1/verify", 409, `{"status":409,"code":"TUNNEL_DOMAIN_TAKEN","detail":"The host name is verified on another tunnel."}`)
	r := run(t, srv, "", "tunnel", "domains", "verify", "tun_1", "app.example.com")
	if r.err == nil || !strings.Contains(r.err.Error(), "verified on another tunnel") || !strings.Contains(r.err.Error(), "tunnel domains remove") {
		t.Fatalf("err = %v", r.err)
	}
}
