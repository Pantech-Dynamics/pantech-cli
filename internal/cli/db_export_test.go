package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// fileHost serves one file like the object storage gateway: Range
// requests answer 206. It cuts the first answer short, as a dropped
// connection does, and records every request's headers.
type fileHost struct {
	mu      sync.Mutex
	body    []byte
	cutOnce bool
	headers []http.Header
}

func (h *fileHost) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	h.headers = append(h.headers, r.Header.Clone())
	cut := h.cutOnce
	h.cutOnce = false
	h.mu.Unlock()
	from := 0
	if rg := r.Header.Get("Range"); rg != "" {
		n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(rg, "bytes="), "-"))
		if err != nil {
			http.Error(w, "bad range", http.StatusBadRequest)
			return
		}
		if n >= len(h.body) {
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		from = n
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", n, len(h.body)-1, len(h.body)))
		w.Header().Set("Content-Length", strconv.Itoa(len(h.body)-n))
		w.WriteHeader(http.StatusPartialContent)
	} else {
		w.Header().Set("Content-Length", strconv.Itoa(len(h.body)))
		w.WriteHeader(http.StatusOK)
	}
	rest := h.body[from:]
	if cut {
		// Promise the whole file, send half, then drop the connection.
		_, _ = w.Write(rest[:len(rest)/2])
		if hj, ok := w.(http.Hijacker); ok {
			if conn, _, err := hj.Hijack(); err == nil {
				_ = conn.Close()
			}
		}
		return
	}
	_, _ = w.Write(rest)
}

func exportsBody(link, sha string, size int) string {
	return fmt.Sprintf(`{"exports":[{"id":"dbx_1","database_id":"db_1","operation_id":"op_7","status":"succeeded","data_bytes":440401920,"size_bytes":%d,"sha256":%q,"failure_code":null,"created_at":"2026-12-13T10:00:00Z","completed_at":"2026-12-13T10:01:00Z","expires_at":"2026-12-14T10:01:00Z","download_url":%q}]}`, size, sha, link)
}

func TestDBExportPrintsTheLink(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /databases/db_1", 200, dbBody).
		on("POST /databases/db_1/export", 202, opAccepted).
		on("GET /operations/op_7", 200, opSucceeded).
		on("GET /databases/db_1/exports", 200, exportsBody("https://s3.example.test/x?sig", "ab", 1000))
	r := run(t, srv, "", "db", "export", "db_1", "--yes")
	if r.err != nil {
		t.Fatal(r.err)
	}
	if strings.TrimSpace(r.stdout) != "https://s3.example.test/x?sig" {
		t.Errorf("stdout = %q, want only the link", r.stdout)
	}
	if !strings.Contains(r.stderr, "2026-12-14T10:01:00Z") {
		t.Errorf("stderr = %q, want the expiry", r.stderr)
	}
	calls := f.sent("POST", "/databases/db_1/export")
	if len(calls) != 1 || len(calls[0].Body) != 0 || calls[0].IdempotencyKey == "" {
		t.Fatalf("export request = %+v; want no body and an Idempotency-Key", calls)
	}
}

// It costs money: with no terminal and no --yes it refuses and sends nothing.
func TestDBExportRefusesWithoutYes(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /databases/db_1", 200, dbBody)
	r := run(t, srv, "", "db", "export", "db_1")
	if r.err == nil || len(f.sent("POST", "/databases/db_1/export")) != 0 {
		t.Fatalf("export without --yes must refuse and send nothing: %v", r.err)
	}
}

func TestDBExportDownloadsResumingAfterADrop(t *testing.T) {
	body := []byte(strings.Repeat("-- a sql dump line\n", 5000))
	sum := sha256.Sum256(body)
	host := &fileHost{body: body, cutOnce: true}
	files := httptest.NewServer(host)
	t.Cleanup(files.Close)

	f, srv := newFakeAPI(t)
	f.on("GET /databases/db_1", 200, dbBody).
		on("POST /databases/db_1/export", 202, opAccepted).
		on("GET /operations/op_7", 200, opSucceeded).
		on("GET /databases/db_1/exports", 200, exportsBody(files.URL+"/f?sig", hex.EncodeToString(sum[:]), len(body)))
	out := filepath.Join(t.TempDir(), "app.sql.gz")
	r := run(t, srv, "", "db", "export", "db_1", "--yes", "--output", out)
	if r.err != nil {
		t.Fatalf("%v\n%s", r.err, r.stderr)
	}
	got, err := os.ReadFile(out)
	if err != nil || string(got) != string(body) {
		t.Fatalf("downloaded %d bytes (%v), want %d identical", len(got), err, len(body))
	}
	if _, err := os.Stat(out + ".part"); !os.IsNotExist(err) {
		t.Errorf(".part left behind: %v", err)
	}
	host.mu.Lock()
	defer host.mu.Unlock()
	if len(host.headers) < 2 || host.headers[1].Get("Range") == "" {
		t.Errorf("requests = %d; want a second one with Range after the drop", len(host.headers))
	}
	for _, h := range host.headers {
		if h.Get("Authorization") != "" || h.Get("X-Api-Key") != "" || strings.Contains(fmt.Sprint(h), "PAN_test") {
			t.Fatalf("the API key went to the file host: %v", h)
		}
	}
}

func TestDBExportsDownloadRefusesAMismatchedFile(t *testing.T) {
	host := &fileHost{body: []byte("not the dump")}
	files := httptest.NewServer(host)
	t.Cleanup(files.Close)
	f, srv := newFakeAPI(t)
	f.on("GET /databases/db_1", 200, dbBody).
		on("GET /databases/db_1/exports", 200, exportsBody(files.URL+"/f?sig", strings.Repeat("ab", 32), len("not the dump")))
	out := filepath.Join(t.TempDir(), "app.sql.gz")
	r := run(t, srv, "", "db", "exports", "db_1", "--download", "dbx_1", "--output", out)
	if r.err == nil || !strings.Contains(r.err.Error(), "SHA-256") {
		t.Fatalf("err = %v", r.err)
	}
	for _, p := range []string{out, out + ".part"} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s kept after a mismatch", p)
		}
	}
}

func TestDBExportsLists(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /databases/db_1", 200, dbBody).
		on("GET /databases/db_1/exports", 200, `{"exports":[
			{"id":"dbx_2","operation_id":"op_8","status":"failed","data_bytes":0,"size_bytes":0,"sha256":null,"failure_code":"DATABASE_EXPORT_TOO_LARGE","created_at":"2026-12-13T11:00:00Z","expires_at":null,"download_url":null},
			{"id":"dbx_1","operation_id":"op_7","status":"succeeded","data_bytes":440401920,"size_bytes":170917888,"sha256":"ab","failure_code":null,"created_at":"2026-12-13T10:00:00Z","expires_at":"2026-12-14T10:01:00Z","download_url":null}]}`)
	r := run(t, srv, "", "db", "exports", "db_1")
	if r.err != nil {
		t.Fatal(r.err)
	}
	for _, want := range []string{"dbx_2", "DATABASE_EXPORT_TOO_LARGE", "dbx_1", "163.0 MiB", "expired"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, r.stdout)
		}
	}
}

// With an internet link offered, it is the one printed; --private-network
// prints the private network's link instead.
func TestDBExportPrefersTheInternetLink(t *testing.T) {
	body := strings.Replace(exportsBody("https://s3.example.test/x?sig", "ab", 1000), `"download_url":`, `"internet_download_url":"https://download.example.test/x?sig","download_url":`, 1)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"db", "export", "db_1", "--yes"}, "https://download.example.test/x?sig"},
		{[]string{"db", "export", "db_1", "--yes", "--private-network"}, "https://s3.example.test/x?sig"},
	} {
		f, srv := newFakeAPI(t)
		f.on("GET /databases/db_1", 200, dbBody).
			on("POST /databases/db_1/export", 202, opAccepted).
			on("GET /operations/op_7", 200, opSucceeded).
			on("GET /databases/db_1/exports", 200, body)
		r := run(t, srv, "", tc.args...)
		if r.err != nil {
			t.Fatal(r.err)
		}
		if strings.TrimSpace(r.stdout) != tc.want {
			t.Errorf("%v: stdout = %q, want %q", tc.args, r.stdout, tc.want)
		}
	}
}
