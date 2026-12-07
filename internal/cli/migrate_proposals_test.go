package cli

import (
	"errors"
	"strings"
	"testing"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
)

const (
	proposalRunning = `{"id":"mpr_1","migration_id":"mig_1","status":"running","failure_code":null,"model":"planner-1","safety_level":"safe","rounds":0,"input_tokens":0,"output_tokens":0,"proposal":null,"created_at":"2026-12-01T10:00:00Z","completed_at":null,"applied_at":null}`
	proposalDone    = `{"id":"mpr_1","migration_id":"mig_1","status":"proposed","failure_code":null,"model":"planner-1","safety_level":"safe","rounds":3,"input_tokens":1200,"output_tokens":300,
"proposal":{"items":[
{"item_key":"volume:us-east-1:vol-9","action":"leave_behind","pantech_plan_slug":null,"wave":0,"downtime_note":"Unattached; nothing reads it.","monthly_saving_minor":4000},
{"item_key":"instance:us-east-1:i-0abc","action":"move","pantech_plan_slug":"standard-2","wave":1,"downtime_note":"A few minutes at cut-over.","monthly_saving_minor":1500},
{"item_key":"database:us-east-1:orders","action":"move","pantech_plan_slug":"db-2","wave":2,"downtime_note":"","monthly_saving_minor":-200}],
"safety_summary":"Small, ordinary estate.","risks":["The database is written to all day."],"customer_questions":["Can writes stop for ten minutes?"],"total_monthly_saving_minor":5300,"currency":"USD"},
"created_at":"2026-12-01T10:00:00Z","completed_at":"2026-12-01T10:00:40Z","applied_at":null}`
	proposalFailed = `{"id":"mpr_1","migration_id":"mig_1","status":"failed","failure_code":"time_limit","model":"planner-1","safety_level":"safe","rounds":9,"input_tokens":0,"output_tokens":0,"proposal":null,"created_at":"2026-12-01T10:00:00Z","completed_at":"2026-12-01T10:01:30Z","applied_at":null}`
)

func TestMigrateProposalsCreateWaitsForTheProposal(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /migrations/mig_1/proposals", 202, proposalRunning)
	f.on("GET /migrations/mig_1/proposals/mpr_1", 200, proposalRunning).on("GET /migrations/mig_1/proposals/mpr_1", 200, proposalDone)

	r := run(t, srv, "", "migrate", "proposals", "create", "mig_1")
	if r.err != nil {
		t.Fatal(r.err)
	}
	if n := len(f.sent("GET", "/migrations/mig_1/proposals/mpr_1")); n != 2 {
		t.Fatalf("polled %d times, want 2", n)
	}
	for _, want := range []string{"ready to review and apply", "2 items", "USD 53.00 less", "Small, ordinary estate.", "written to all day", "Can writes stop",
		"instance:us-east-1:i-0abc", "standard-2", "leave behind", "USD 2.00 more", "A few minutes at cut-over."} {
		if !strings.Contains(r.stdout, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, r.stdout)
		}
	}
	// Moves in wave order, then what is left behind.
	w1, w2, left := strings.Index(r.stdout, "i-0abc"), strings.Index(r.stdout, "orders"), strings.Index(r.stdout, "vol-9")
	if w1 < 0 || w2 < w1 || left < w2 {
		t.Fatalf("items out of order (%d, %d, %d):\n%s", w1, w2, left, r.stdout)
	}
	if strings.Contains(r.stdout, "planner-1") || strings.Contains(r.stdout, "1200") {
		t.Fatalf("the model and token counts are shown:\n%s", r.stdout)
	}
	if !strings.Contains(r.stderr, "pantech migrate proposals apply mig_1 mpr_1") {
		t.Fatalf("stderr %q", r.stderr)
	}
}

func TestMigrateProposalsCreateNoWait(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /migrations/mig_1/proposals", 202, proposalRunning)
	r := run(t, srv, "", "migrate", "proposals", "create", "mig_1", "--no-wait")
	if r.err != nil || r.stdout != "mpr_1\n" {
		t.Fatalf("stdout %q, err %v", r.stdout, r.err)
	}
	if len(f.sent("GET", "/migrations/mig_1/proposals/mpr_1")) != 0 {
		t.Fatal("waited with --no-wait")
	}
	if calls := f.sent("POST", "/migrations/mig_1/proposals"); calls[0].IdempotencyKey == "" {
		t.Fatal("no Idempotency-Key")
	}
}

func TestMigrateProposalsCreateFailedExitsAsFailed(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /migrations/mig_1/proposals", 202, proposalRunning)
	f.on("GET /migrations/mig_1/proposals/mpr_1", 200, proposalFailed)
	r := run(t, srv, "", "migrate", "proposals", "create", "mig_1")
	var failed *api.MigrateFailed
	if !errors.As(r.err, &failed) || !strings.Contains(r.err.Error(), "ran out of time") || !strings.Contains(r.err.Error(), "pantech migrate proposals create mig_1") {
		t.Fatalf("err = %v", r.err)
	}
}

func TestMigrateProposalsPlannerUnavailable(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /migrations/mig_1/proposals", 503, `{"status":503,"code":"MIGRATE_PLANNER_UNAVAILABLE","detail":"The migration planner is not configured on this deployment."}`)
	r := run(t, srv, "", "migrate", "proposals", "create", "mig_1")
	if r.err == nil || !strings.Contains(r.err.Error(), "AI planner is not available right now") || !strings.Contains(r.err.Error(), "pantech migrate item") {
		t.Fatalf("err = %v", r.err)
	}
}

func TestMigrateProposalsListGetApply(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /migrations/mig_1/proposals", 200, `{"data":[`+proposalDone+`,`+proposalFailed+`],"next_cursor":null}`)
	f.on("GET /migrations/mig_1/proposals/mpr_1", 200, proposalDone)
	f.on("POST /migrations/mig_1/proposals/mpr_1/apply", 200, strings.Replace(proposalDone, `"status":"proposed"`, `"status":"applied"`, 1))

	r := run(t, srv, "", "migrate", "proposals", "list", "mig_1")
	if r.err != nil || !strings.Contains(r.stdout, "proposed") || !strings.Contains(r.stdout, "failed") || !strings.Contains(r.stdout, "USD 53.00 less") {
		t.Fatalf("stdout %q, err %v", r.stdout, r.err)
	}
	r = run(t, srv, "", "migrate", "proposals", "get", "mig_1", "mpr_1")
	if r.err != nil || !strings.Contains(r.stdout, "standard-2") {
		t.Fatalf("stdout %q, err %v", r.stdout, r.err)
	}
	r = run(t, srv, "", "migrate", "proposals", "apply", "mig_1", "mpr_1")
	if r.err != nil || !strings.Contains(r.stderr, "Applied mpr_1 to mig_1: 2 items to move, 1 item left behind.") {
		t.Fatalf("stderr %q, err %v", r.stderr, r.err)
	}
	if calls := f.sent("POST", "/migrations/mig_1/proposals/mpr_1/apply"); len(calls) != 1 || calls[0].IdempotencyKey == "" {
		t.Fatalf("calls %+v", calls)
	}
}

func TestMigrateReviewAndProposalErrorsSayWhatToDo(t *testing.T) {
	for _, c := range []struct {
		route, code string
		args        []string
		want        []string
	}{
		{"POST /migrations/mig_1/proposals/mpr_1/apply", "MIGRATION_PROPOSAL_HELD", []string{"migrate", "proposals", "apply", "mig_1", "mpr_1"},
			[]string{"needs a review by Pantech", "pantech migrate show mig_1"}},
		{"POST /migrations/mig_1/proposals/mpr_1/apply", "MIGRATION_PROPOSAL_STALE", []string{"migrate", "proposals", "apply", "mig_1", "mpr_1"},
			[]string{"pantech migrate proposals create mig_1"}},
		{"POST /migrations/mig_1/server-copies", "MIGRATION_REVIEW_REQUIRED", []string{"migrate", "servers", "start", "mig_1", "--key", "instance:us-east-1:i-0abc"},
			[]string{"Pantech is reviewing this plan", "emailed", "pantech migrate show mig_1"}},
		{"POST /migrations/mig_1/database-imports", "MIGRATION_REVIEW_REJECTED", []string{"migrate", "databases", "start", "mig_1", "--key", "database:x", "--into", "db_1", "--source-ref", "prod"},
			[]string{"did not approve moves from this plan", "support", "pantech migrate show mig_1"}},
		{"POST /migrations/mig_1/kubernetes-moves", "MIGRATION_REVIEW_REQUIRED", []string{"migrate", "kubernetes", "start", "mig_1", "--key", "kubernetes_cluster:x", "--cluster", "k8s_1"},
			[]string{"Pantech is reviewing this plan", "pantech migrate show mig_1"}},
		{"POST /bucket-imports", "MIGRATION_REVIEW_REQUIRED", []string{"migrate", "buckets", "start", "--connection", "ccn_1", "--source", "logs", "--to-new", "acme-logs", "--migration", "mig_2", "--yes"},
			[]string{"Pantech is reviewing this plan", "pantech migrate show mig_2"}},
		{"POST /bucket-imports", "MIGRATION_REVIEW_REJECTED", []string{"migrate", "buckets", "start", "--connection", "ccn_1", "--source", "logs", "--to-new", "acme-logs", "--yes"},
			[]string{"did not approve", "pantech migrate show <migration id>"}},
	} {
		f, srv := newFakeAPI(t)
		f.on(c.route, 409, `{"status":409,"code":"`+c.code+`","detail":"Refused."}`)
		r := run(t, srv, "", c.args...)
		if r.err == nil || !api.IsCode(r.err, c.code) {
			t.Errorf("%s: err = %v", c.code, r.err)
			continue
		}
		for _, w := range c.want {
			if !strings.Contains(r.err.Error(), w) {
				t.Errorf("%s %v: error lacks %q:\n%v", c.code, c.args, w, r.err)
			}
		}
	}
}

func TestMigrateShowsRiskReviewAndListPrice(t *testing.T) {
	f, srv := newFakeAPI(t)
	held := strings.Replace(migrationBody, `"created_at":"2026-10-20T10:00:00Z","updated_at":"2026-10-20T10:00:00Z"}`,
		`"created_at":"2026-10-20T10:00:00Z","updated_at":"2026-10-20T10:00:00Z","risk_level":"review","risk_reasons":[{"code":"gpu_instances","message":"The plan includes GPU or accelerator servers.","count":1}],"review_status":"pending"}`, 1)
	// A cloud whose bill can't be read: the figure for it is the servers at public prices.
	held = strings.Replace(held, `"source_known":true,"source_monthly_minor":123456`, `"source_known":false,"source_monthly_minor":null`, 1)
	held = strings.Replace(held, `"source_scope":"whole_account"}`, `"source_scope":"whole_account","source_list_priced":true,"source_list_monthly_minor":30368,"source_list_servers":2,"source_list_unpriced":0}`, 1)
	if held == migrationBody {
		t.Fatal("fixture not changed")
	}
	f.on("GET /migrations/mig_1", 200, held)
	f.on("POST /migrations", 201, held)
	f.on("GET /migrations", 200, `{"data":[`+strings.Replace(held, `"items":[`, `"items_":[`, 1)+`],"next_cursor":null}`)

	r := run(t, srv, "", "migrate", "show", "mig_1")
	if r.err != nil {
		t.Fatal(r.err)
	}
	for _, want := range []string{"Risk", "review", "The plan includes GPU or accelerator servers. (gpu_instances)", "pending: Pantech reviews the plan", "Now on your cloud", "about USD 303.68", "a month for 2 servers at public on-demand prices", "Same size on Pantech"} {
		if !strings.Contains(r.stdout, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, r.stdout)
		}
	}
	r = run(t, srv, "", "migrate", "plans")
	if r.err != nil || !strings.Contains(r.stdout, "pending") || !strings.Contains(r.stdout, "review") {
		t.Fatalf("stdout %q, err %v", r.stdout, r.err)
	}
	r = run(t, srv, "", "migrate", "plan", "csn_1", "--name", "Move to Pantech")
	if r.err != nil || !strings.Contains(r.stderr, "Pantech reviews this plan before anything moves") || !strings.Contains(r.stderr, "pantech migrate proposals create mig_1") {
		t.Fatalf("stderr %q, err %v", r.stderr, r.err)
	}

	// A plan made before plans were reviewed shows no review lines.
	f.routes["GET /migrations/mig_1"] = []reply{{status: 200, body: migrationBody}}
	f.served = map[string]int{}
	r = run(t, srv, "", "migrate", "show", "mig_1")
	if r.err != nil || strings.Contains(r.stdout, "Review") || strings.Contains(r.stdout, "public on-demand prices") {
		t.Fatalf("stdout %q, err %v", r.stdout, r.err)
	}
}

func TestMigrateScanShowsUsageAndSecurityFindings(t *testing.T) {
	f, srv := newFakeAPI(t)
	inv := strings.Replace(scanDone, `"warnings":["region_denied:eu-south-1"]`, `"warnings":["usage_unavailable:permission_denied","security_findings_unavailable:not_enabled"]`, 1)
	inv = strings.Replace(inv, `"inventory":null`, `"security_findings":{"source":"guardduty","findings":[{"type":"CryptoCurrency:EC2/BitcoinTool.B!DNS","count":4,"instances":1}]},"inventory":{"instances":[
{"id":"i-0abc","name":"web-1","region":"us-east-1","instance_type":"t3.medium","state":"running","usage":{"window_days":14,"samples":336,"cpu_average_percent":12.5,"cpu_p95_percent":41,"network_out_bytes_per_day":1073741824,"network_in_bytes_per_day":null,"disk_read_bytes_per_day":null,"disk_write_bytes_per_day":null,"source":"cloudwatch"}},
{"id":"i-0def","name":"batch","region":"us-east-1","instance_type":"c5.large","state":"stopped","usage":null}]}`, 1)
	f.on("GET /cloud-scans/csn_1", 200, inv)

	r := run(t, srv, "", "migrate", "scan-show", "csn_1", "--inventory")
	if r.err != nil {
		t.Fatal(r.err)
	}
	for _, want := range []string{"CPU 12.5% avg, p95 41%, out 1.0 GiB/day over 14 days", "read for 1 of 2 servers",
		"CryptoCurrency:EC2/BitcoinTool.B!DNS: 4 findings on 1 server",
		"the access cannot read the cloud's monitoring (usage_unavailable:permission_denied)",
		"threat detection is not turned on (security_findings_unavailable:not_enabled)"} {
		if !strings.Contains(r.stdout, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, r.stdout)
		}
	}
}
