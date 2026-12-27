package cli

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const (
	functionBody = `{"id":"fn_1","name":"hello","zone_id":"af-abj-1","url":"https://k3j9.fn.pantechdynamics.com","auth":"key",
"max_concurrency":10,"latest_version":1,"active_version":1,"state":"active","created_at":"2026-11-29T09:00:00Z"}`
	functionsList = `{"data":[` + functionBody + `]}`
	deployBody    = `{"operation_id":"op_1","status":"submitting","version":{"number":2,"runtime":"nodejs22","handler":"index.handler",
"memory_mib":128,"timeout_seconds":30,"environment":[],"state":"building","failure_reason":null,"active":false}}`
	versionsBuilding = `{"data":[{"number":2,"runtime":"nodejs22","handler":"index.handler","memory_mib":128,"state":"building","active":false}]}`
	versionsReady    = `{"data":[{"number":2,"runtime":"nodejs22","handler":"index.handler","memory_mib":128,"state":"ready","active":true}]}`
)

// byName answers the lookup a function named by name makes.
func functionsByName(f *fakeAPI) { f.on("GET /functions", 200, functionsList) }

func TestFunctionsCreatePublic(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /functions", 201, functionBody)
	r := run(t, srv, "", "functions", "create", "hello", "--public", "--max-concurrency", "20")
	if r.err != nil || !strings.Contains(r.stderr, "k3j9.fn.pantechdynamics.com") {
		t.Fatalf("stderr %q err %v", r.stderr, r.err)
	}
	if body := f.sentJSON("POST", "/functions"); body["auth"] != "public" || body["max_concurrency"] != float64(20) || body["zone_id"] != "af-abj-1" {
		t.Fatalf("body %v", body)
	}
}

func TestFunctionsDeployOneFileWithSecretsWaitsUntilReady(t *testing.T) {
	f, srv := newFakeAPI(t)
	functionsByName(f)
	f.on("POST /functions/fn_1/deploy", 202, deployBody)
	f.on("GET /functions/fn_1/versions", 200, versionsBuilding).on("GET /functions/fn_1/versions", 200, versionsReady)
	dir := t.TempDir()
	file := filepath.Join(dir, "index.mjs")
	if err := os.WriteFile(file, []byte("export function handler() { return 1 }"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := run(t, srv, "", "functions", "deploy", "hello", file, "--runtime", "nodejs22", "--env", "API_URL=https://x.example", "--secret", "TOKEN=s3cret=v")
	if r.err != nil || !strings.Contains(r.stderr, "Version 2 of hello is serving") {
		t.Fatalf("stderr %q err %v", r.stderr, r.err)
	}
	body := f.sentJSON("POST", "/functions/fn_1/deploy")
	src := body["source"].(map[string]any)
	if body["runtime"] != "nodejs22" || src["filename"] != "index.mjs" || !strings.Contains(src["content"].(string), "handler") {
		t.Fatalf("body %v", body)
	}
	env := body["environment"].([]any)
	if len(env) != 2 || env[1].(map[string]any)["value"] != "s3cret=v" || env[1].(map[string]any)["secret"] != true {
		t.Fatalf("environment %v", env)
	}
	if strings.Contains(r.stdout+r.stderr, "s3cret") {
		t.Fatal("the secret was printed")
	}
}

func TestFunctionsDeployFolderZipsItWithoutNodeModules(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /functions/fn_1/deploy", 202, deployBody)
	dir := t.TempDir()
	for path, content := range map[string]string{
		"index.mjs": "export function handler() {}", "package.json": "{}", "lib/util.mjs": "export const x = 1",
		"node_modules/big/index.js": "x", ".git/HEAD": "ref",
	} {
		full := filepath.Join(dir, path)
		_ = os.MkdirAll(filepath.Dir(full), 0o755)
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if r := run(t, srv, "", "functions", "deploy", "fn_1", dir, "--runtime", "nodejs22", "--no-wait"); r.err != nil {
		t.Fatal(r.err)
	}
	sent := f.sent("POST", "/functions/fn_1/deploy")
	if len(sent) != 1 {
		t.Fatalf("%d deploys", len(sent))
	}
	_, params, err := mime.ParseMediaType(sent[0].Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	mr := multipart.NewReader(bytes.NewReader(sent[0].Body), params["boundary"])
	var names, files []string
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(p)
		names = append(names, p.FormName())
		switch p.FormName() {
		case "spec":
			var spec map[string]any
			if json.Unmarshal(b, &spec) != nil || spec["runtime"] != "nodejs22" || spec["source"] != nil {
				t.Fatalf("spec %s", b)
			}
		case "code":
			zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
			if err != nil {
				t.Fatal(err)
			}
			for _, zf := range zr.File {
				files = append(files, zf.Name)
			}
		}
	}
	sort.Strings(files)
	if strings.Join(names, ",") != "spec,code" || strings.Join(files, ",") != "index.mjs,lib/util.mjs,package.json" {
		t.Fatalf("parts %v, files %v", names, files)
	}
}

func TestFunctionsDeployReportsAFailedBuild(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /functions/fn_1/deploy", 202, deployBody)
	f.on("GET /functions/fn_1/versions", 200, `{"data":[{"number":2,"state":"failed","failure_reason":"index.mjs does not export a function \"handler\"","active":false}]}`)
	dir := t.TempDir()
	file := filepath.Join(dir, "main.py")
	_ = os.WriteFile(file, []byte("x = 1"), 0o644)
	r := run(t, srv, "", "functions", "deploy", "fn_1", file, "--runtime", "python3.13")
	if r.err == nil || !strings.Contains(r.err.Error(), "does not export") || !strings.Contains(r.err.Error(), "still serves") {
		t.Fatalf("err %v", r.err)
	}
}

func TestFunctionsDeployRefusesBadInputBeforeCalling(t *testing.T) {
	f, srv := newFakeAPI(t)
	dir := t.TempDir()
	big := filepath.Join(dir, "big.mjs")
	_ = os.WriteFile(big, bytes.Repeat([]byte("x"), 300<<10), 0o644)
	for _, args := range [][]string{
		{"functions", "deploy", "fn_1", big, "--runtime", "nodejs22"},
		{"functions", "deploy", "fn_1", big, "--runtime", "ruby"},
		{"functions", "deploy", "fn_1", big, "--runtime", "nodejs22", "--env", "NOEQUALS"},
	} {
		if r := run(t, srv, "", args...); r.err == nil {
			t.Errorf("%v: accepted", args)
		}
	}
	if len(f.calls) != 0 {
		t.Fatalf("%d calls reached the API", len(f.calls))
	}
}

func TestFunctionsInvokeFromDataAndStdin(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /functions/fn_1/invocations", 200, `{"request_id":"req_1","version":2,"outcome":"ok","duration_ms":12,"response":{"status":200,"body":"hi"}}`)
	r := run(t, srv, "", "functions", "invoke", "fn_1", "--data", `{"name":"Ada"}`)
	if r.err != nil || !strings.Contains(r.stdout, `"body":"hi"`) {
		t.Fatalf("stdout %q err %v", r.stdout, r.err)
	}
	if r := run(t, srv, `{"piped":true}`, "functions", "invoke", "fn_1"); r.err != nil {
		t.Fatal(r.err)
	}
	sent := f.sent("POST", "/functions/fn_1/invocations")
	if len(sent) != 2 || string(sent[0].Body) != `{"name":"Ada"}` || string(sent[1].Body) != `{"piped":true}` {
		t.Fatalf("sent %q", sent)
	}
	if r := run(t, srv, "", "functions", "invoke", "fn_1", "--data", "{not json"); r.err == nil {
		t.Fatal("bad JSON accepted")
	}
}

func TestFunctionsInvokeErrorPointsAtTheLogs(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /functions/fn_1/invocations", 200, `{"request_id":"req_9","version":2,"outcome":"error","duration_ms":3,"response":null}`)
	r := run(t, srv, "", "functions", "invoke", "fn_1")
	if r.err == nil || !strings.Contains(r.err.Error(), "--request req_9") {
		t.Fatalf("err %v", r.err)
	}
}

func TestFunctionsLogsFiltersAndShowsOneCall(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /functions/fn_1/invocations", 200, `{"data":[{"request_id":"req_2","version":2,"started_at":"2026-11-29T09:01:00Z","duration_ms":5,"outcome":"error","status":502,"line_count":1},
{"request_id":"req_1","version":2,"started_at":"2026-11-29T09:00:00Z","duration_ms":4,"outcome":"error","status":502,"line_count":0}],"next_cursor":null}`)
	f.on("GET /functions/fn_1/invocations/req_2", 200, `{"request_id":"req_2","version":2,"started_at":"2026-11-29T09:01:00Z","duration_ms":5,"outcome":"error","status":502,"line_count":1,
"lines":[{"at":"2026-11-29T09:01:00Z","stream":"stderr","text":"boom"}]}`)
	r := run(t, srv, "", "functions", "logs", "fn_1", "--outcome", "error", "--search", "boom")
	if r.err != nil || strings.Index(r.stdout, "req_1") > strings.Index(r.stdout, "req_2") {
		t.Fatalf("not oldest first: %q %v", r.stdout, r.err)
	}
	if q := f.sent("GET", "/functions/fn_1/invocations")[0].Query; !strings.Contains(q, "outcome=error") || !strings.Contains(q, "q=boom") {
		t.Fatalf("query %q", q)
	}
	if r := run(t, srv, "", "functions", "logs", "fn_1", "--request", "req_2"); r.err != nil || !strings.Contains(r.stdout, "boom") {
		t.Fatalf("one call: %q %v", r.stdout, r.err)
	}
}

func TestFunctionsKeyIsPrintedOnceAloneOnStdout(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /functions/fn_1/keys", 201, `{"id":"fnk_1","name":"ci","hint":"x9","created_at":"2026-11-29T09:00:00Z","revoked_at":null,"key":"pfk_secretvalue"}`)
	r := run(t, srv, "", "functions", "keys", "create", "fn_1", "--name", "ci")
	if r.err != nil || strings.TrimSpace(r.stdout) != "pfk_secretvalue" || strings.Contains(r.stderr, "pfk_secretvalue") {
		t.Fatalf("stdout %q stderr %q err %v", r.stdout, r.stderr, r.err)
	}
}

func TestFunctionsDestructiveCommandsAsk(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("DELETE /functions/fn_1", 202, `{"operation_id":"op_1","resource_id":"fn_1","status":"submitting"}`)
	f.on("DELETE /functions/fn_1/keys/fnk_1", 200, `{"id":"fnk_1","name":"ci","hint":"x9","revoked_at":"2026-11-29T09:00:00Z"}`)
	f.on("POST /functions/fn_1/versions/1/activate", 200, functionBody)
	for _, args := range [][]string{
		{"functions", "delete", "fn_1"},
		{"functions", "keys", "revoke", "fn_1", "fnk_1"},
		{"functions", "rollback", "fn_1", "1"},
	} {
		if r := run(t, srv, "", args...); r.err == nil {
			t.Errorf("%v: ran without --yes and no terminal", args)
		}
		if r := run(t, srv, "", append(args, "--yes")...); r.err != nil {
			t.Errorf("%v --yes: %v", args, r.err)
		}
	}
	if n := len(f.sent("DELETE", "/functions/fn_1")); n != 1 {
		t.Fatalf("%d deletes, want 1 (only with --yes)", n)
	}
}

func TestFunctionsSchedules(t *testing.T) {
	f, srv := newFakeAPI(t)
	sched := `{"id":"fns_1","expression":"0 6 * * 1-5","time_zone":"Africa/Lagos","description":"","state":"active","next_run_at":"2026-12-01T05:00:00Z"}`
	f.on("POST /functions/fn_1/schedules", 201, sched)
	f.on("PATCH /functions/fn_1/schedules/fns_1", 200, strings.Replace(sched, `"active"`, `"paused"`, 1))
	if r := run(t, srv, "", "functions", "schedules", "create", "fn_1", "--cron", "0 6 * * 1-5", "--tz", "Africa/Lagos", "--input", `{"full":true}`); r.err != nil {
		t.Fatal(r.err)
	}
	body := f.sentJSON("POST", "/functions/fn_1/schedules")
	if body["expression"] != "0 6 * * 1-5" || body["time_zone"] != "Africa/Lagos" || body["input"].(map[string]any)["full"] != true {
		t.Fatalf("body %v", body)
	}
	if r := run(t, srv, "", "functions", "schedules", "pause", "fn_1", "fns_1"); r.err != nil || !strings.Contains(r.stderr, "paused") {
		t.Fatalf("pause %q %v", r.stderr, r.err)
	}
	if body := f.sentJSON("PATCH", "/functions/fn_1/schedules/fns_1"); body["state"] != "paused" {
		t.Fatalf("pause body %v", body)
	}
}

func TestFunctionsMetricsPeriod(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /functions/fn_1/metrics", 200, `{"period":"1h","total":{"requests":3,"errors":1,"p95_ms":9},"month":{"requests":100,"gib_seconds":1.5}}`)
	r := run(t, srv, "", "functions", "metrics", "fn_1", "--period", "1h")
	if r.err != nil || !strings.Contains(r.stdout, "9 ms") || f.sent("GET", "/functions/fn_1/metrics")[0].Query != "period=1h" {
		t.Fatalf("stdout %q err %v", r.stdout, r.err)
	}
	if r := run(t, srv, "", "functions", "metrics", "fn_1", "--period", "1y"); r.err == nil {
		t.Fatal("a bad period was accepted")
	}
}

func TestFunctionsDeployEveryRuntime(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "handler.go")
	if err := os.WriteFile(file, []byte("package main"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, rt := range functionRuntimes {
		f, srv := newFakeAPI(t)
		functionsByName(f)
		f.on("POST /functions/fn_1/deploy", 202, deployBody)
		if r := run(t, srv, "", "functions", "deploy", "hello", file, "--runtime", rt, "--no-wait"); r.err != nil {
			t.Fatalf("%s: %v", rt, r.err)
		}
		if body := f.sentJSON("POST", "/functions/fn_1/deploy"); body["runtime"] != rt {
			t.Fatalf("%s: body %v", rt, body)
		}
	}
	_, srv := newFakeAPI(t)
	r := run(t, srv, "", "functions", "deploy", "hello", file, "--runtime", "java21")
	if r.err == nil || !strings.Contains(r.err.Error(), "go1.25") {
		t.Fatalf("java21: want a refusal naming the runtimes, got %v", r.err)
	}
}

const asyncBody = `{"id":"fna_1","function_id":"fn_1","status":"failed","attempts":3,"max_retries":2,"max_event_age_seconds":21600,
"last_outcome":"error","last_request_id":"req_9","created_at":"2026-11-29T09:00:00Z","next_attempt_at":null,"finished_at":"2026-11-29T09:03:00Z"}`

// --async hands the event over with its options and prints the id; async
// list and get read it back; options without --async are refused.
func TestFunctionsInvokeAsync(t *testing.T) {
	f, srv := newFakeAPI(t)
	functionsByName(f)
	f.on("POST /functions/fn_1/async-invocations", 202, strings.Replace(asyncBody, `"status":"failed"`, `"status":"queued"`, 1))
	r := run(t, srv, "", "functions", "invoke", "hello", "--async", "--data", `{"order":42}`, "--max-retries", "1", "--max-age", "30m")
	if r.err != nil || !strings.Contains(r.stderr, "Queued fna_1") {
		t.Fatalf("stderr %q err %v", r.stderr, r.err)
	}
	calls := f.sent("POST", "/functions/fn_1/async-invocations")
	q, _ := url.ParseQuery(calls[0].Query)
	if len(calls) != 1 || q.Get("max_retries") != "1" || q.Get("max_event_age_seconds") != "1800" || calls[0].IdempotencyKey == "" {
		t.Fatalf("calls %+v", calls)
	}
	if body := f.sentJSON("POST", "/functions/fn_1/async-invocations"); body["order"] != float64(42) {
		t.Fatalf("body %v", body)
	}
	if r := run(t, srv, "", "functions", "invoke", "hello", "--max-retries", "1"); r.err == nil {
		t.Fatal("--max-retries without --async was accepted")
	}

	f.on("GET /functions/fn_1/async-invocations/fna_1", 200, asyncBody)
	r = run(t, srv, "", "functions", "async", "get", "hello", "fna_1")
	if r.err != nil || !strings.Contains(r.stdout, "3 of 3") || !strings.Contains(r.stdout, "req_9") {
		t.Fatalf("get stdout %q err %v", r.stdout, r.err)
	}
	f.on("GET /functions/fn_1/async-invocations", 200, `{"data":[`+asyncBody+`],"next_cursor":null}`)
	r = run(t, srv, "", "functions", "async", "list", "hello", "--status", "failed")
	if r.err != nil || !strings.Contains(r.stdout, "fna_1") {
		t.Fatalf("list stdout %q err %v", r.stdout, r.err)
	}
}

func TestFunctionsDeployReuseCodeKeepsSecretsAndReadsEnvFile(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /functions/fn_1/deploy", 202, deployBody)
	dir := t.TempDir()
	envFile := filepath.Join(dir, ".env")
	_ = os.WriteFile(envFile, []byte("# settings\nexport MODE=\"live\"\nREGION='af'\n\nMODE_OLD=1\n"), 0o644)
	r := run(t, srv, "", "functions", "deploy", "fn_1", "--reuse-code", "--runtime", "nodejs22", "--memory", "512",
		"--env-file", envFile, "--env", "REGION=eu", "--keep-secret", "TOKEN", "--no-wait")
	if r.err != nil {
		t.Fatalf("stderr %q err %v", r.stderr, r.err)
	}
	body := f.sentJSON("POST", "/functions/fn_1/deploy")
	if body["reuse_code"] != true || body["source"] != nil || body["memory_mib"] != float64(512) {
		t.Fatalf("body %v", body)
	}
	got := map[string]map[string]any{}
	for _, e := range body["environment"].([]any) {
		m := e.(map[string]any)
		got[m["name"].(string)] = m
	}
	if len(got) != 4 || got["MODE"]["value"] != "live" || got["REGION"]["value"] != "eu" || got["MODE_OLD"]["value"] != "1" ||
		got["TOKEN"]["keep"] != true || got["TOKEN"]["secret"] != true || got["TOKEN"]["value"] != "" {
		t.Fatalf("environment %v", got)
	}
	if len(body["environment"].([]any)) != 4 {
		t.Fatalf("a variable was sent twice: %v", body["environment"])
	}
}

func TestFunctionsDeployReuseCodeRefusesBadInputBeforeCalling(t *testing.T) {
	f, srv := newFakeAPI(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "index.mjs")
	_ = os.WriteFile(file, []byte("x"), 0o644)
	bad := filepath.Join(dir, "bad.env")
	_ = os.WriteFile(bad, []byte("NOEQUALS\n"), 0o644)
	for _, args := range [][]string{
		{"functions", "deploy", "fn_1", file, "--reuse-code", "--runtime", "nodejs22"},
		{"functions", "deploy", "fn_1", "--runtime", "nodejs22"},
		{"functions", "deploy", "fn_1", "--reuse-code", "--runtime", "nodejs22", "--keep-secret", "A=b"},
		{"functions", "deploy", "fn_1", "--reuse-code", "--runtime", "nodejs22", "--env-file", bad},
		{"functions", "secrets", "set"},
		{"functions", "secrets", "set", "NOEQUALS"},
		{"functions", "secrets", "set", "A=1", "B", "--stdin"},
	} {
		if r := run(t, srv, "", args...); r.err == nil {
			t.Errorf("%v: accepted", args)
		}
	}
	if len(f.calls) != 0 {
		t.Fatalf("%d calls reached the API", len(f.calls))
	}
}

func TestFunctionsSecrets(t *testing.T) {
	f, srv := newFakeAPI(t)
	list := `{"data":[{"name":"STRIPE_KEY","digest":"0123456789abcdef","updated_at":"2026-11-30T09:00:00Z"}]}`
	f.on("GET /function-secrets", 200, list).on("PUT /function-secrets", 200, list).on("PUT /function-secrets", 200, list)
	f.on("DELETE /function-secrets/STRIPE_KEY", 204, "")
	r := run(t, srv, "", "functions", "secrets", "list")
	if r.err != nil || !strings.Contains(r.stdout, "STRIPE_KEY") || !strings.Contains(r.stdout, "0123456789ab") {
		t.Fatalf("list stdout %q err %v", r.stdout, r.err)
	}
	dir := t.TempDir()
	envFile := filepath.Join(dir, ".env")
	_ = os.WriteFile(envFile, []byte("STRIPE_KEY=from_file\nSENTRY_DSN=https://x\n"), 0o644)
	r = run(t, srv, "", "functions", "secrets", "set", "--env-file", envFile, "STRIPE_KEY=sk_live_1")
	if r.err != nil {
		t.Fatalf("set: %q %v", r.stderr, r.err)
	}
	if strings.Contains(r.stdout+r.stderr, "sk_live_1") {
		t.Fatal("a secret was printed")
	}
	sent := f.sentJSON("PUT", "/function-secrets")["secrets"].([]any)
	if len(sent) != 2 || sent[0].(map[string]any)["name"] != "STRIPE_KEY" || sent[0].(map[string]any)["value"] != "sk_live_1" {
		t.Fatalf("set sent %v", sent)
	}
	r = run(t, srv, "s3cret-from-stdin\n", "functions", "secrets", "set", "DB_PASSWORD", "--stdin")
	if r.err != nil {
		t.Fatalf("set --stdin: %q %v", r.stderr, r.err)
	}
	puts := f.sent("PUT", "/function-secrets")
	var last map[string]any
	_ = json.Unmarshal(puts[len(puts)-1].Body, &last)
	one := last["secrets"].([]any)[0].(map[string]any)
	if one["name"] != "DB_PASSWORD" || one["value"] != "s3cret-from-stdin" {
		t.Fatalf("stdin secret sent as %v", one)
	}
	if r := run(t, srv, "", "functions", "secrets", "unset", "STRIPE_KEY"); r.err == nil {
		t.Fatal("unset ran without --yes and no terminal")
	}
	if r := run(t, srv, "", "functions", "secrets", "unset", "STRIPE_KEY", "--yes"); r.err != nil {
		t.Fatalf("unset --yes: %v", r.err)
	}
	if n := len(f.sent("DELETE", "/function-secrets/STRIPE_KEY")); n != 1 {
		t.Fatalf("%d deletes", n)
	}
}

func TestFunctionsGetShowsTheDefaultURL(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /functions/fn_1", 200, strings.Replace(functionBody, `"auth"`, `"default_url":"https://abcd1234.fn.pantechdynamics.com","auth"`, 1))
	r := run(t, srv, "", "functions", "get", "fn_1")
	if r.err != nil || !strings.Contains(r.stdout+r.stderr, "abcd1234.fn.pantechdynamics.com") {
		t.Fatalf("stdout %q err %v", r.stdout, r.err)
	}
}

// A malformed secret is refused without echoing what may be its value.
func TestFunctionsSecretErrorsNeverEchoValues(t *testing.T) {
	_, srv := newFakeAPI(t)
	for _, args := range [][]string{
		{"functions", "secrets", "set", "=sk_live_LEAK"},
		{"functions", "secrets", "set", "sk_live_LEAK"},
		{"functions", "deploy", "fn_1", "--reuse-code", "--runtime", "nodejs22", "--secret", "=sk_live_LEAK"},
		{"functions", "deploy", "fn_1", "--reuse-code", "--runtime", "nodejs22", "--secret", "sk_live_LEAK"},
	} {
		r := run(t, srv, "", args...)
		if r.err == nil {
			t.Errorf("%v: accepted", args)
		}
		if strings.Contains(r.stdout+r.stderr+r.err.Error(), "LEAK") {
			t.Errorf("%v: the value was echoed: %v", args, r.err)
		}
	}
	if r := run(t, srv, "s3cret", "functions", "secrets", "set", "", "--stdin"); r.err == nil || strings.Contains(r.err.Error(), "s3cret") {
		t.Errorf("empty name with --stdin: %v", r.err)
	}
}

// A deploy to a deprecated runtime goes ahead, and the API's notice is
// shown as a warning (on stderr, so it never mixes with --json output).
func TestFunctionsDeployWarnsOnADeprecatedRuntime(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "handler.go")
	if err := os.WriteFile(file, []byte("package main"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, srv := newFakeAPI(t)
	functionsByName(f)
	f.on("POST /functions/fn_1/deploy", 202, `{"operation_id":"op_1","status":"submitting","version":{"number":2,"runtime":"go1.25",`+
		`"handler":"main.Handler","memory_mib":128,"timeout_seconds":30,"environment":[],"state":"building","failure_reason":null,"active":false,`+
		`"created_at":"2026-12-27T10:00:00Z","finished_at":null,"runtime_notice":"Go 1.25 (go1.25) is deprecated: move to Go 1.27 (go1.27)."}}`)
	r := run(t, srv, "", "functions", "deploy", "hello", file, "--runtime", "go1.25", "--no-wait")
	if r.err != nil || !strings.Contains(r.stderr, "go1.25) is deprecated") || strings.Contains(r.stdout, "deprecated") {
		t.Fatalf("stdout %q stderr %q err %v", r.stdout, r.stderr, r.err)
	}
}
