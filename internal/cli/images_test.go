package cli

import (
	"reflect"
	"strings"
	"testing"
)

const customImagesBody = `{"data":[
{"id":"cimg_1","slug":"cimg-1","name":"web-base","version":"","zones":["af-abj-1"],"visibility":"private","owner":"org","description":"nginx","status":"available","size_bytes":3221225472,"min_disk_gb":25,"source_instance_id":"vm_1","source_image_id":"img_1","created_at":"2026-12-27T09:00:00Z"},
{"id":"cimg_2","slug":"cimg-2","name":"dup","version":"","zones":["af-abj-1"],"visibility":"private","status":"creating"},
{"id":"cimg_3","slug":"cimg-3","name":"dup","version":"","zones":["af-abj-1"],"visibility":"private","status":"available"}
],"next_cursor":null}`

func TestImagesListShowsCustomImagesAndFiltersByVisibility(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /images", 200, customImagesBody)
	r := run(t, srv, "", "images", "list", "--visibility", "private")
	if r.err != nil {
		t.Fatal(r.err)
	}
	if q := f.sent("GET", "/images")[0].Query; q != "visibility=private" {
		t.Fatalf("query %q", q)
	}
	for _, want := range []string{"cimg_1", "web-base", "custom", "available", "TYPE"} {
		if !strings.Contains(r.stdout, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, r.stdout)
		}
	}
	// --quiet prints what vm create takes: a custom image's id.
	r = run(t, srv, "", "images", "--quiet", "--visibility", "private")
	if r.err != nil || !strings.HasPrefix(r.stdout, "cimg_1\ncimg_2\n") {
		t.Fatalf("quiet stdout %q err %v", r.stdout, r.err)
	}
	if r := run(t, srv, "", "images", "list", "--visibility", "secret"); !IsUsage(r.err) {
		t.Fatalf("err = %v, want a usage error", r.err)
	}
}

func TestImagesGetByNameAndAmbiguous(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /images", 200, customImagesBody).
		on("GET /images/cimg_1", 200, `{"id":"cimg_1","slug":"cimg-1","name":"web-base","version":"","zones":["af-abj-1"],"visibility":"private","status":"available","size_bytes":3221225472,"min_disk_gb":25,"source_instance_id":"vm_1"}`)
	r := run(t, srv, "", "images", "get", "web-base")
	if r.err != nil {
		t.Fatal(r.err)
	}
	for _, want := range []string{"3.0 GiB", "25 GB", "vm_1", "--image-id cimg_1"} {
		if !strings.Contains(r.stdout+r.stderr, want) {
			t.Fatalf("output lacks %q:\n%s%s", want, r.stdout, r.stderr)
		}
	}
	if r := run(t, srv, "", "images", "get", "dup"); r.err == nil || !strings.Contains(r.err.Error(), "cimg_2, cimg_3") {
		t.Fatalf("err = %v, want both ids", r.err)
	}
}

func TestImagesCreateFromInstanceWaits(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /instances", 200, `{"data":[{"id":"vm_1","name":"web-1"}],"next_cursor":null}`).
		on("POST /images", 202, `{"operation_id":"op_1","resource_id":"cimg_9","status":"submitting"}`).
		on("GET /operations/op_1", 200, `{"id":"op_1","status":"succeeded"}`)
	// Billed, so it asks; with no terminal it needs --yes.
	if r := run(t, srv, "", "images", "create", "--name", "web-base", "--from-instance", "web-1"); r.err == nil || !strings.Contains(r.err.Error(), "--yes") {
		t.Fatalf("err = %v, want a refusal without --yes", r.err)
	}
	if n := len(f.sent("POST", "/images")); n != 0 {
		t.Fatalf("%d creates sent before confirming", n)
	}
	r := run(t, srv, "", "images", "create", "--name", "web-base", "--from-instance", "web-1", "--description", "nginx", "--wait", "--yes")
	if r.err != nil || r.stdout != "cimg_9\n" {
		t.Fatalf("stdout %q err %v", r.stdout, r.err)
	}
	want := map[string]any{"name": "web-base", "description": "nginx", "source": map[string]any{"instance_id": "vm_1"}}
	if got := f.sentJSON("POST", "/images"); !reflect.DeepEqual(got, want) {
		t.Fatalf("body = %v", got)
	}
	if len(f.sent("GET", "/operations/op_1")) == 0 {
		t.Fatal("--wait did not wait")
	}
}

func TestImagesCreateFromSnapshotNoWaitAndChecks(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /images", 202, `{"operation_id":"op_1","resource_id":"cimg_9","status":"submitting"}`)
	r := run(t, srv, "", "images", "create", "--name", "b", "--from-snapshot", "snap_1", "--yes")
	if r.err != nil || r.stdout != "cimg_9\n" || len(f.sent("GET", "/operations/op_1")) != 0 {
		t.Fatalf("stdout %q err %v", r.stdout, r.err)
	}
	if got := f.sentJSON("POST", "/images")["source"]; !reflect.DeepEqual(got, map[string]any{"snapshot_id": "snap_1"}) {
		t.Fatalf("source = %v", got)
	}
	for _, args := range [][]string{
		{"images", "create", "--name", "b", "--yes"},
		{"images", "create", "--name", "b", "--from-instance", "vm_1", "--from-snapshot", "snap_1", "--yes"},
		{"images", "create", "--name", " b", "--from-instance", "vm_1", "--yes"},
		{"images", "create", "--name", strings.Repeat("x", 65), "--from-instance", "vm_1", "--yes"},
	} {
		if r := run(t, srv, "", args...); !IsUsage(r.err) {
			t.Fatalf("%v: err = %v, want a usage error", args, r.err)
		}
	}
}

func TestImagesCreateExplainsAStoppedVM(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /images", 422, `{"status":422,"code":"IMAGE_SOURCE_NOT_STOPPED","detail":"The instance must be stopped."}`)
	r := run(t, srv, "", "images", "create", "--name", "b", "--from-instance", "vm_1", "--yes")
	if r.err == nil || !strings.Contains(r.err.Error(), "pantech vm stop") {
		t.Fatalf("err = %v, want a hint to stop the VM", r.err)
	}
}

func TestImagesUpdateAndDelete(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("PATCH /images/cimg_1", 200, `{"id":"cimg_1","name":"web-base-2","zones":[]}`).
		on("DELETE /images/cimg_1", 202, `{"operation_id":"op_2","resource_id":"cimg_1"}`).
		on("GET /operations/op_2", 200, `{"id":"op_2","status":"succeeded"}`)
	r := run(t, srv, "", "images", "update", "cimg_1", "--name", "web-base-2", "--description", "")
	if r.err != nil {
		t.Fatal(r.err)
	}
	if got := f.sentJSON("PATCH", "/images/cimg_1"); !reflect.DeepEqual(got, map[string]any{"name": "web-base-2", "description": ""}) {
		t.Fatalf("body = %v", got)
	}
	if r := run(t, srv, "", "images", "update", "cimg_1"); !IsUsage(r.err) {
		t.Fatalf("err = %v, want a usage error", r.err)
	}
	if r := run(t, srv, "", "images", "delete", "cimg_1"); r.err == nil || !strings.Contains(r.err.Error(), "--yes") {
		t.Fatalf("err = %v, want a refusal without --yes", r.err)
	}
	if r := run(t, srv, "", "images", "delete", "cimg_1", "--yes"); r.err != nil {
		t.Fatal(r.err)
	}
	if n := len(f.sent("DELETE", "/images/cimg_1")); n != 1 {
		t.Fatalf("%d deletes", n)
	}
}

func TestImagesNotEnabledSaysSo(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /images", 403, `{"status":403,"code":"CUSTOM_IMAGES_NOT_ENABLED","detail":"Custom images are not enabled."}`)
	r := run(t, srv, "", "images", "list", "--visibility", "private")
	if r.err == nil || !strings.Contains(r.err.Error(), "request access") {
		t.Fatalf("err = %v", r.err)
	}
}
