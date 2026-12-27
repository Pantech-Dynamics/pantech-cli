package cli

import (
	"fmt"
	"strings"
	"testing"
)

const appBody = `{"slug":"wordpress","name":"WordPress","version":"6.9","summary":"Blogs and sites","description":"…","category":"cms",
"licence":{"name":"GPL-2.0-or-later","url":"https://example.org/licence"},"min_plan_slug":"standard","minimums":{"vcpu":1,"memory_mb":2048,"disk_gb":25},
"image_slug":"ubuntu-24-04","ports":[{"port":443,"protocol":"tcp","purpose":"HTTPS","admin_page":false}],"admin_mode":"preseeded",
"admin_email_required":true,"domain_supported":true,"install_minutes":6,"docs_url":"https://docs.example.org/wp","project_url":"https://example.org"}`

const instanceAppBody = `{"instance_id":"vm_1","app_slug":"wordpress","app_name":"WordPress","app_version":"6.9","admin_mode":"first_visitor",
"admin_username":null,"admin_email":"ada@example.com","domain":null,"url":"https://102.211.122.9","password_available":false,"password_shown":false,
"admin_access_cidr":"203.0.113.4/32","admin_open":false,"firewall_managed":true,"public_ip_state":"none",
"ports":[{"port":443,"purpose":"HTTPS","source":"anywhere"}],"install_minutes":6,"docs_url":null,"instance_state":"running"}`

func TestAppsListAndGet(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /apps", 200, `{"data":[`+appBody+`],"next_cursor":null}`).on("GET /apps/wordpress", 200, appBody)
	r := run(t, srv, "", "apps", "list")
	if r.err != nil || !strings.Contains(r.stdout, "wordpress") || !strings.Contains(r.stdout, "standard") {
		t.Fatalf("stdout %q err %v", r.stdout, r.err)
	}
	r = run(t, srv, "", "apps", "get", "wordpress")
	if r.err != nil {
		t.Fatal(r.err)
	}
	for _, want := range []string{"GPL-2.0-or-later", "443/tcp HTTPS", "2 GB RAM", "--app wordpress", "--app-admin-email"} {
		if !strings.Contains(r.stdout+r.stderr, want) {
			t.Fatalf("output lacks %q:\n%s%s", want, r.stdout, r.stderr)
		}
	}
}

func TestVMAppShow(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /instances/vm_1/app", 200, instanceAppBody)
	r := run(t, srv, "", "vm", "app", "show", "vm_1")
	if r.err != nil {
		t.Fatal(r.err)
	}
	for _, want := range []string{"https://102.211.122.9", "only from 203.0.113.4/32", "open-admin", "managed by Pantech"} {
		if !strings.Contains(r.stdout, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, r.stdout)
		}
	}
}

func TestVMAppPasswordIsShownOnceAndNeverToAPipeByAccident(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /instances/vm_1/app/credentials", 200, `{"username":"admin","password":"Gen3rated-Pass","url":"https://blog.example.com/wp-admin"}`)
	// The test's stdout is not a terminal: refused without --yes, before
	// anything is asked of the API.
	r := run(t, srv, "", "vm", "app", "password", "vm_1")
	if r.err == nil || !strings.Contains(r.err.Error(), "--yes") || len(f.sent("POST", "/instances/vm_1/app/credentials")) != 0 {
		t.Fatalf("err = %v, want a refusal with nothing sent", r.err)
	}
	r = run(t, srv, "", "vm", "app", "password", "vm_1", "--yes")
	if r.err != nil {
		t.Fatal(r.err)
	}
	if r.stdout != "Gen3rated-Pass\n" {
		t.Fatalf("stdout = %q, want the password alone", r.stdout)
	}
	if !strings.Contains(r.stderr, "shown once") || !strings.Contains(r.stderr, "admin") {
		t.Fatalf("stderr = %q", r.stderr)
	}
	calls := f.sent("POST", "/instances/vm_1/app/credentials")
	if len(calls) != 1 || calls[0].IdempotencyKey != "" {
		t.Fatalf("calls = %+v, want one without an Idempotency-Key", calls)
	}
}

func TestVMAppPasswordIsNeverRetried(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /instances/vm_1/app/credentials", 503, `{"status":503,"code":"APPS_UNAVAILABLE","detail":"Unavailable."}`)
	r := run(t, srv, "", "vm", "app", "password", "vm_1", "--yes")
	if r.err == nil || len(f.sent("POST", "/instances/vm_1/app/credentials")) != 1 {
		t.Fatalf("err = %v, %d calls, want one", r.err, len(f.sent("POST", "/instances/vm_1/app/credentials")))
	}
}

func TestVMAppPasswordAlreadyShown(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /instances/vm_1/app/credentials", 410, `{"status":410,"code":"APP_CREDENTIALS_ALREADY_SHOWN","detail":"Already shown."}`)
	r := run(t, srv, "", "vm", "app", "password", "vm_1", "--yes")
	if r.err == nil || !strings.Contains(r.err.Error(), "inside the app") {
		t.Fatalf("err = %v", r.err)
	}
	f.routes = map[string][]reply{}
	f.on("POST /instances/vm_1/app/credentials", 403, `{"status":403,"code":"APP_CREDENTIALS_NOT_FOR_AI_APPS","detail":"No."}`)
	if r := run(t, srv, "", "vm", "app", "password", "vm_1", "--yes"); r.err == nil || !strings.Contains(r.err.Error(), "pantech auth login") {
		t.Fatalf("err = %v", r.err)
	}
}

func TestVMAppOpenAdmin(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /instances/vm_1/app/open-admin", 200, strings.Replace(instanceAppBody, `"admin_open":false`, `"admin_open":true`, 1))
	if r := run(t, srv, "", "vm", "app", "open-admin", "vm_1"); r.err == nil || !strings.Contains(r.err.Error(), "--yes") {
		t.Fatalf("err = %v", r.err)
	}
	r := run(t, srv, "", "vm", "app", "open-admin", "vm_1", "--yes")
	if r.err != nil || !strings.Contains(r.stderr, "answers everyone") {
		t.Fatalf("stderr %q err %v", r.stderr, r.err)
	}
	calls := f.sent("POST", "/instances/vm_1/app/open-admin")
	if len(calls) != 1 || calls[0].IdempotencyKey == "" {
		t.Fatalf("calls = %+v", calls)
	}
	f.routes = map[string][]reply{}
	f.on("POST /instances/vm_1/app/open-admin", 409, `{"status":409,"code":"APP_FIREWALL_NOT_MANAGED","detail":"Not managed."}`)
	if r := run(t, srv, "", "vm", "app", "open-admin", "vm_1", "--yes"); r.err == nil || !strings.Contains(r.err.Error(), "security-groups rules add") {
		t.Fatalf("err = %v", r.err)
	}
}

const vpcInstanceAppBody = `{"instance_id":"vm_1","app_slug":"wordpress","app_name":"WordPress","app_version":"6.9","admin_mode":"preseeded",
"admin_username":"admin","admin_email":"ada@example.com","domain":null,"url":null,"password_available":true,"password_shown":false,
"admin_access_cidr":"203.0.113.4/32","admin_open":true,"firewall_managed":false,"public_ip_state":"requested",
"ports":[{"port":22,"purpose":"SSH","source":"203.0.113.4/32"},{"port":443,"purpose":"Web","source":"0.0.0.0/0"}],"install_minutes":6,
"docs_url":null,"instance_state":"running","subnet_id":"sub_1","subnet_access":"not_configured",
"required_subnet_rules":[{"number":null,"direction":"ingress","protocol":"tcp","port_start":22,"port_end":22,"source":"203.0.113.4/32","action":"allow","purpose":"SSH","present":true},
{"number":5000,"direction":"ingress","protocol":"tcp","port_start":443,"port_end":443,"source":"0.0.0.0/0","action":"allow","purpose":"Web","present":false}],
"added_subnet_rule_ids":[]}`

var vpcInstanceAppConfigured = strings.NewReplacer(`"subnet_access":"not_configured"`, `"subnet_access":"configured_by_customer"`,
	`"number":5000`, `"number":null`, `"purpose":"Web","present":false`, `"purpose":"Web","present":true`,
	`"added_subnet_rule_ids":[]`, `"added_subnet_rule_ids":["fwr_9"]`).Replace(vpcInstanceAppBody)

func TestVMAppShowInAVPCListsTheSubnetRules(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /instances/vm_1/app", 200, vpcInstanceAppBody)
	r := run(t, srv, "", "vm", "app", "show", "vm_1")
	if r.err != nil {
		t.Fatal(r.err)
	}
	for _, want := range []string{"sub_1", "not configured", "443/tcp Web from 0.0.0.0/0 (missing, suggested rule #5000)",
		"22/tcp SSH from 203.0.113.4/32 (present)", "every server in the subnet", "subnet-rules vm_1 --acknowledge-subnet-wide", "VPC subnet's rules"} {
		if !strings.Contains(r.stdout+r.stderr, want) {
			t.Fatalf("output lacks %q:\n%s%s", want, r.stdout, r.stderr)
		}
	}
	f.routes = map[string][]reply{}
	f.on("GET /instances/vm_1/app", 200, vpcInstanceAppConfigured)
	r = run(t, srv, "", "vm", "app", "show", "vm_1")
	if r.err != nil || !strings.Contains(r.stdout, "configured: the subnet admits") || !strings.Contains(r.stdout, "fwr_9") ||
		strings.Contains(r.stdout+r.stderr, "--acknowledge-subnet-wide") {
		t.Fatalf("stdout %q stderr %q err %v", r.stdout, r.stderr, r.err)
	}
}

func TestVMAppSubnetRulesNeedsTheAcknowledgement(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /instances/vm_1/app", 200, vpcInstanceAppBody).on("POST /instances/vm_1/app/subnet-rules", 200, vpcInstanceAppConfigured)
	// Never defaulted: without the flag, or with it set false, nothing is sent,
	// even with --yes.
	for _, args := range [][]string{
		{"vm", "app", "subnet-rules", "vm_1"},
		{"vm", "app", "subnet-rules", "vm_1", "--yes"},
		{"vm", "app", "subnet-rules", "vm_1", "--acknowledge-subnet-wide=false", "--yes"},
	} {
		r := run(t, srv, "", args...)
		if r.err == nil || !IsUsage(r.err) || !strings.Contains(r.err.Error(), "--acknowledge-subnet-wide is required") ||
			!strings.Contains(r.err.Error(), "every server") {
			t.Fatalf("%v: err = %v", args, r.err)
		}
	}
	// With the flag but no terminal and no --yes: the question explains the
	// subnet-wide effect and is refused.
	r := run(t, srv, "", "vm", "app", "subnet-rules", "vm_1", "--acknowledge-subnet-wide")
	if r.err == nil || !strings.Contains(r.err.Error(), "--yes") || !strings.Contains(r.err.Error(), "443/tcp Web from 0.0.0.0/0") ||
		!strings.Contains(r.err.Error(), "EVERY server in the subnet") {
		t.Fatalf("err = %v", r.err)
	}
	if n := len(f.sent("POST", "/instances/vm_1/app/subnet-rules")); n != 0 {
		t.Fatalf("%d POSTs before consent", n)
	}
	r = run(t, srv, "", "vm", "app", "subnet-rules", "vm_1", "--acknowledge-subnet-wide", "--yes")
	if r.err != nil || !strings.Contains(r.stderr, "Added 1 rule to subnet sub_1") || !strings.Contains(r.stderr, "removed when vm_1 is deleted") {
		t.Fatalf("stderr %q err %v", r.stderr, r.err)
	}
	if body := f.sentJSON("POST", "/instances/vm_1/app/subnet-rules"); len(body) != 1 || body["acknowledge_subnet_wide"] != true {
		t.Fatalf("body = %v", body)
	}
	if calls := f.sent("POST", "/instances/vm_1/app/subnet-rules"); calls[0].IdempotencyKey == "" {
		t.Fatal("no Idempotency-Key")
	}
}

func TestVMAppSubnetRulesNothingToDo(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /instances/vm_1/app", 200, vpcInstanceAppConfigured)
	r := run(t, srv, "", "vm", "app", "subnet-rules", "vm_1", "--acknowledge-subnet-wide", "--yes")
	if r.err != nil || !strings.Contains(r.stderr, "Nothing to add") {
		t.Fatalf("stderr %q err %v", r.stderr, r.err)
	}
	f.routes = map[string][]reply{}
	f.on("GET /instances/vm_1/app", 200, instanceAppBody)
	r = run(t, srv, "", "vm", "app", "subnet-rules", "vm_1", "--acknowledge-subnet-wide", "--yes")
	if r.err == nil || !strings.Contains(r.err.Error(), "not in a VPC subnet") {
		t.Fatalf("err = %v", r.err)
	}
	if n := len(f.sent("POST", "/instances/vm_1/app/subnet-rules")); n != 0 {
		t.Fatalf("%d POSTs, want none", n)
	}
}

func TestVMAppSubnetRulesErrorsSayWhatToDo(t *testing.T) {
	for code, want := range map[string]string{
		"RULE_NUMBER_TAKEN":            "Run the command again",
		"APP_SERVER_NOT_ACTIVE":        "being deleted or failed",
		"FIREWALL_RULES_NOT_SUPPORTED": "does not take firewall rules",
	} {
		f, srv := newFakeAPI(t)
		status := 409
		if code == "RULE_NUMBER_TAKEN" {
			status = 422
		}
		f.on("GET /instances/vm_1/app", 200, vpcInstanceAppBody).
			on("POST /instances/vm_1/app/subnet-rules", status, `{"status":`+fmt.Sprint(status)+`,"code":"`+code+`","detail":"Refused."}`)
		r := run(t, srv, "", "vm", "app", "subnet-rules", "vm_1", "--acknowledge-subnet-wide", "--yes")
		if r.err == nil || !strings.Contains(r.err.Error(), want) {
			t.Fatalf("%s: err = %v", code, r.err)
		}
	}
}
