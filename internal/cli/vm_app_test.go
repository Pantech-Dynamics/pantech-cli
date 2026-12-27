package cli

import (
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
