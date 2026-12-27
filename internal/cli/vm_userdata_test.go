package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const secretUserData = "#cloud-config\nwrite_files:\n  - path: /etc/app.env\n    content: API_TOKEN=s3cr3t-value\n"

func vmCreateAPI(t *testing.T) (*fakeAPI, func(args ...string) result) {
	f, srv := newFakeAPI(t)
	f.on("GET /plans", 200, plansBody).on("POST /instances", 202, orderAccepted)
	return f, func(args ...string) result {
		base := []string{"vm", "create", "--ssh-key", "sshk_test1", "--name", "web-1", "--plan", "starter", "--yes", "--no-wait"}
		return run(t, srv, "", append(base, args...)...)
	}
}

func TestVMCreateSendsUserDataFromAFileAsIsAndNeverPrintsIt(t *testing.T) {
	f, create := vmCreateAPI(t)
	path := filepath.Join(t.TempDir(), "cloud-init.yaml")
	if err := os.WriteFile(path, []byte(secretUserData), 0o600); err != nil {
		t.Fatal(err)
	}
	r := create("--image", "ubuntu-24-04", "--user-data", "@"+path)
	if r.err != nil {
		t.Fatal(r.err)
	}
	body := f.sentJSON("POST", "/instances")
	if body["user_data"] != secretUserData {
		t.Fatalf("user_data = %q, want the file's text as is (not base64)", body["user_data"])
	}
	if strings.Contains(r.stdout+r.stderr, "s3cr3t") {
		t.Fatalf("the user data was printed:\n%s%s", r.stdout, r.stderr)
	}
}

func TestVMCreateTakesUserDataTextAndStdin(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /plans", 200, plansBody).on("POST /instances", 202, orderAccepted)
	r := run(t, srv, "#!/bin/sh\necho hi\n", "vm", "create", "--ssh-key", "sshk_test1", "--name", "web-1", "--plan", "starter", "--image", "ubuntu-24-04", "--yes", "--no-wait", "--user-data", "@-")
	if r.err != nil {
		t.Fatal(r.err)
	}
	if got := f.sentJSON("POST", "/instances")["user_data"]; got != "#!/bin/sh\necho hi\n" {
		t.Fatalf("user_data = %q", got)
	}
	f2, create := vmCreateAPI(t)
	if r := create("--image", "ubuntu-24-04", "--user-data", "#cloud-config\npackages: [nginx]\n"); r.err != nil {
		t.Fatal(r.err)
	}
	if got := f2.sentJSON("POST", "/instances")["user_data"]; got != "#cloud-config\npackages: [nginx]\n" {
		t.Fatalf("user_data = %q", got)
	}
}

func TestVMCreateRefusesBadUserDataWithoutEchoingIt(t *testing.T) {
	dir := t.TempDir()
	big := filepath.Join(dir, "big.yaml")
	_ = os.WriteFile(big, []byte("#cloud-config\n"+strings.Repeat("a", maxUserData)), 0o600)
	bin := filepath.Join(dir, "bin.gz")
	_ = os.WriteFile(bin, []byte{0x1f, 0x8b, 0xff, 0xfe}, 0o600)
	for _, c := range []struct{ arg, want string }{
		{"API_TOKEN=s3cr3t-value", "must start with"},
		{"I2Nsb3VkLWNvbmZpZwo=", "base64"},
		{"@" + big, "10 KiB"},
		{"@" + bin, "not UTF-8"},
		{"@" + filepath.Join(dir, "missing.yaml"), "missing.yaml"},
		{"@" + dir, "directory"},
		{"   ", "empty"},
	} {
		f, create := vmCreateAPI(t)
		r := create("--image", "ubuntu-24-04", "--user-data", c.arg)
		if r.err == nil || !strings.Contains(r.err.Error(), c.want) {
			t.Fatalf("%q: err = %v, want %q", c.arg, r.err, c.want)
		}
		if strings.Contains(r.err.Error(), "s3cr3t") {
			t.Fatalf("the user data was echoed: %v", r.err)
		}
		if len(f.sent("POST", "/instances")) != 0 {
			t.Fatalf("%q: ordered anyway", c.arg)
		}
	}
	if !strings.Contains(checkUserData([]byte("nope"), false).Error(), "@cloud-init.yaml") {
		t.Fatal("no hint to use @file for text")
	}
}

func TestVMCreateFromACustomImageByName(t *testing.T) {
	f, create := vmCreateAPI(t)
	f.on("GET /images", 200, customImagesBody)
	r := create("--image-id", "web-base")
	if r.err != nil {
		t.Fatal(r.err)
	}
	body := f.sentJSON("POST", "/instances")
	if body["image_id"] != "cimg_1" || body["image_slug"] != nil {
		t.Fatalf("body = %v", body)
	}
	if q := f.sent("GET", "/images")[0].Query; q != "visibility=private" {
		t.Fatalf("query %q", q)
	}
}

func TestVMCreateImageFlagsGoTogether(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{nil, "--image is required"},
		{[]string{"--image", "ubuntu-24-04", "--image-id", "cimg_1"}, "not both"},
		{[]string{"--image-id", "cimg_1", "--encrypted"}, "--encrypted"},
		{[]string{"--app", "wordpress", "--user-data", "#!/bin/sh"}, "--user-data cannot be used"},
		{[]string{"--app", "wordpress", "--image-id", "cimg_1"}, "app's own image"},
		{[]string{"--image", "ubuntu-24-04", "--app-domain", "blog.example.com"}, "go with --app"},
		{[]string{"--app", "wordpress", "--app-public-ip"}, "--subnet"},
		{[]string{"--app", "wordpress", "--app-admin-cidr", "10.0.0.1"}, "not a public address"},
		{[]string{"--app", "wordpress", "--app-admin-cidr", "203.0.0.0/8"}, "/16 to /32"},
		{[]string{"--app", "wordpress", "--app-admin-email", "nope"}, "not an email"},
	} {
		f, create := vmCreateAPI(t)
		r := create(c.args...)
		if !IsUsage(r.err) || !strings.Contains(r.err.Error(), c.want) {
			t.Fatalf("%v: err = %v, want a usage error with %q", c.args, r.err, c.want)
		}
		if len(f.sent("POST", "/instances")) != 0 {
			t.Fatalf("%v: ordered anyway", c.args)
		}
	}
}

func TestVMCreateWithAnApp(t *testing.T) {
	f, create := vmCreateAPI(t)
	r := create("--app", "wordpress", "--app-admin-email", "ada@example.com", "--app-domain", "blog.example.com", "--app-admin-cidr", "203.0.113.4")
	if r.err != nil {
		t.Fatal(r.err)
	}
	body := f.sentJSON("POST", "/instances")
	want := map[string]any{"name": "web-1", "plan_slug": "starter", "ssh_key_id": "sshk_test1", "app_slug": "wordpress",
		"app_settings": map[string]any{"admin_email": "ada@example.com", "domain": "blog.example.com", "admin_access_cidr": "203.0.113.4"}}
	if !reflect.DeepEqual(body, want) {
		t.Fatalf("body = %v\nwant   %v", body, want)
	}
}

func TestVMCreateExplainsAppErrors(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /plans", 200, plansBody).
		on("POST /instances", 422, `{"status":422,"code":"VALIDATION_FAILED","title":"Invalid","detail":"app_slug: too small.","errors":[{"field":"plan_slug","code":"APP_PLAN_TOO_SMALL","message":"too small"}]}`)
	r := run(t, srv, "", "vm", "create", "--ssh-key", "sshk_test1", "--name", "web-1", "--plan", "starter", "--app", "nextcloud", "--yes", "--no-wait")
	if r.err == nil || !strings.Contains(r.err.Error(), "pantech apps get") || !strings.Contains(r.err.Error(), "--plan") {
		t.Fatalf("err = %v", r.err)
	}
}

func TestVMRebuild(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /instances", 200, `{"data":[{"id":"vm_1","name":"web-1"}],"next_cursor":null}`).
		on("GET /images", 200, customImagesBody).
		on("POST /instances/vm_1/rebuild", 202, `{"operation_id":"op_1","resource_id":"vm_1"}`).
		on("GET /operations/op_1", 200, `{"id":"op_1","status":"succeeded"}`)
	if r := run(t, srv, "", "vm", "rebuild", "web-1"); r.err == nil || !strings.Contains(r.err.Error(), "--yes") {
		t.Fatalf("err = %v, want a refusal without --yes", r.err)
	}
	if len(f.sent("POST", "/instances/vm_1/rebuild")) != 0 {
		t.Fatal("rebuilt without asking")
	}
	path := filepath.Join(t.TempDir(), "ud.yaml")
	_ = os.WriteFile(path, []byte(secretUserData), 0o600)
	r := run(t, srv, "", "vm", "rebuild", "web-1", "--image-id", "web-base", "--user-data", "@"+path, "--yes")
	if r.err != nil {
		t.Fatal(r.err)
	}
	want := map[string]any{"image_id": "cimg_1", "user_data": secretUserData}
	if got := f.sentJSON("POST", "/instances/vm_1/rebuild"); !reflect.DeepEqual(got, want) {
		t.Fatalf("body = %v", got)
	}
	if strings.Contains(r.stdout+r.stderr, "s3cr3t") {
		t.Fatal("the user data was printed")
	}
	if r := run(t, srv, "", "vm", "rebuild", "web-1", "--image", "a", "--image-id", "b", "--yes"); !IsUsage(r.err) {
		t.Fatalf("err = %v, want a usage error", r.err)
	}
}

func TestVMGetSaysUserDataWasGivenButNotWhat(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /instances/vm_1", 200, `{"id":"vm_1","name":"web-1","observed_state":"running","desired_state":"running","user_data_present":true,"custom_image_id":"cimg_1","image_slug":null}`)
	r := run(t, srv, "", "vm", "get", "vm_1")
	if r.err != nil {
		t.Fatal(r.err)
	}
	for _, want := range []string{"User data", "never shown", "cimg_1", "custom image"} {
		if !strings.Contains(r.stdout, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, r.stdout)
		}
	}
}
