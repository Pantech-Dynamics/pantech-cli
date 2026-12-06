package cli

import (
	"strings"
	"testing"
	"time"
)

const (
	goalJSON = `{"id":"goal_1","name":"Dev VMs at night","kind":"stop_on_schedule",
"template":{"instances":{"all":false,"instance_ids":[],"tag_key":"env","tag_value":"dev"},
"schedule":{"stop_at":"19:00","start_at":"07:00","time_zone":"Africa/Lagos","days":["mon","fri"]},"volumes":false,"snapshots":false},
"approval_mode":"ask_every_change","status":"active","paused_reason":null,"paused_action":null,"created_by":"usr_1",
"created_at":"2026-12-06T10:00:00Z","updated_at":"2026-12-06T10:00:00Z","version":1}`
	goalProposalOpen = `{"id":"gprop_1","goal_id":"goal_1","change":"stop_instance","resource":{"type":"instance","id":"vm_1","name":"dev-1"},
"current":"running","proposed":"stopped","target_plan":null,"monthly_effect":{"amount_minor":-850000,"currency":"NGN"},"risk":"low","state":"open",
"approvable":true,"expires_at":"2026-12-07T19:00:00Z","decided_by":null,"decided_at":null,"auto_approved":false,"operation_id":null,"failure_code":null,
"created_at":"2026-12-06T19:00:00Z","updated_at":"2026-12-06T19:00:00Z","version":3}`
	goalProposalAdvice = `{"id":"gprop_2","goal_id":"goal_1","change":"new_instance","resource":{"type":"instance","id":"vm_2","name":"big-1"},
"current":"Business","proposed":"Starter","target_plan":"Starter","monthly_effect":{"amount_minor":-1700000,"currency":"NGN"},"risk":"medium","state":"open",
"approvable":false,"expires_at":"2026-12-07T19:00:00Z","decided_by":null,"decided_at":null,"auto_approved":false,"operation_id":null,"failure_code":null,
"created_at":"2026-12-06T18:00:00Z","updated_at":"2026-12-06T18:00:00Z","version":1}`
	goalProposalRunning = `{"id":"gprop_1","goal_id":"goal_1","change":"stop_instance","resource":{"type":"instance","id":"vm_1","name":"dev-1"},
"current":"running","proposed":"stopped","target_plan":null,"monthly_effect":{"amount_minor":-850000,"currency":"NGN"},"risk":"low","state":"running",
"approvable":false,"expires_at":"2026-12-07T19:00:00Z","decided_by":"usr_1","decided_at":"2026-12-06T19:05:00Z","auto_approved":false,"operation_id":"op_9","failure_code":null,
"created_at":"2026-12-06T19:00:00Z","updated_at":"2026-12-06T19:05:00Z","version":4}`
)

func TestGoalsListAndGetByName(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /goals", 200, `{"data":[`+goalJSON+`],"next_cursor":null}`)
	f.on("GET /goals/goal_1", 200, goalJSON)

	r := run(t, srv, "", "goals", "list")
	if r.err != nil {
		t.Fatal(r.err)
	}
	wantAll(t, r.stdout, "Dev VMs at night", "goal_1", "stop_on_schedule", "active", "ask_every_change")

	r = run(t, srv, "", "goals", "get", "Dev VMs at night")
	if r.err != nil {
		t.Fatal(r.err)
	}
	wantAll(t, r.stdout, "stop on a schedule", "VMs tagged env=dev", "stop at 19:00, start at 07:00 (Africa/Lagos), mon, fri", "ask for every change")
	wantAll(t, r.stderr, "pantech goals proposals list goal_1")
	if got := f.sent("GET", "/goals"); len(got) != 2 || got[1].Query != "" {
		t.Fatalf("resolved the name by searching: %+v", got)
	}
}

func TestGoalsCreateSchedule(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /goals", 201, goalJSON)
	r := run(t, srv, "", "goals", "create", "--name", "Dev VMs at night", "--kind", "stop_on_schedule", "--tag", "env=dev",
		"--stop-at", "19:00", "--start-at", "07:00", "--days", "mon,fri")
	if r.err != nil {
		t.Fatal(r.err)
	}
	body := string(f.sent("POST", "/goals")[0].Body)
	want := `{"name":"Dev VMs at night","kind":"stop_on_schedule","template":{"instances":{"tag_key":"env","tag_value":"dev"},"schedule":{"stop_at":"19:00","start_at":"07:00","days":["mon","fri"]}}}`
	if body != want {
		t.Fatalf("body %s\nwant %s", body, want)
	}
	wantAll(t, r.stderr, "Created goal Dev VMs at night (goal_1)")
}

func TestGoalsCreateResolvesVMsAndAsksForAutoApproval(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /instances", 200, `{"data":[{"id":"vm_7","name":"web-1","observed_state":"running"}],"next_cursor":null}`)
	f.on("POST /goals", 201, goalJSON)

	// Letting changes run without asking needs --yes when nobody can be asked.
	r := run(t, srv, "", "goals", "create", "--name", "Idle", "--kind", "stop_idle", "--vm", "web-1", "--approval-mode", "allow_all")
	if r.err == nil || !strings.Contains(r.err.Error(), "--yes") || len(f.sent("POST", "/goals")) != 0 {
		t.Fatalf("err %v, %d creates", r.err, len(f.sent("POST", "/goals")))
	}
	r = run(t, srv, "", "goals", "create", "--name", "Idle", "--kind", "stop_idle", "--vm", "web-1", "--approval-mode", "allow_all", "--yes")
	if r.err != nil {
		t.Fatal(r.err)
	}
	body := string(f.sent("POST", "/goals")[0].Body)
	if body != `{"name":"Idle","kind":"stop_idle","template":{"instances":{"instance_ids":["vm_7"]}},"approval_mode":"allow_all"}` {
		t.Fatalf("body %s", body)
	}
}

func TestGoalsCreateRefusesBadFlags(t *testing.T) {
	_, srv := newFakeAPI(t)
	for _, args := range [][]string{
		{"goals", "create", "--kind", "rightsize"},
		{"goals", "create", "--name", "x", "--kind", "nope"},
		{"goals", "create", "--name", "x", "--kind", "rightsize", "--approval-mode", "always"},
		{"goals", "create", "--name", "x", "--kind", "rightsize", "--all-vms", "--tag", "env"},
	} {
		if r := run(t, srv, "", args...); r.err == nil || !IsUsage(r.err) {
			t.Errorf("%v: err %v", args, r.err)
		}
	}
}

func TestGoalsCreateLimitReached(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /goals", 403, `{"status":403,"code":"GOAL_LIMIT_REACHED","detail":"Your organization already has 20 goals."}`)
	r := run(t, srv, "", "goals", "create", "--name", "x", "--kind", "cleanup_storage", "--volumes")
	if r.err == nil || !strings.Contains(r.err.Error(), "Delete a goal first") {
		t.Fatalf("err %v", r.err)
	}
}

func TestGoalsDraftSendsNoKeyAndPrintsTheCreateCommand(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /goals/draft", 200, `{"name":"Dev VMs at night","kind":"stop_on_schedule",
"template":{"instances":{"all":false,"instance_ids":["vm_1","vm_2"],"tag_key":null,"tag_value":null},
"schedule":{"stop_at":"19:00","start_at":"07:30","time_zone":"Africa/Lagos","days":["mon","tue"]},"volumes":false,"snapshots":false},
"approval_mode":"ask_every_change"}`)
	f.on("POST /goals", 201, goalJSON)

	r := run(t, srv, "", "goals", "draft", "stop my dev VMs at 7pm on weekdays")
	if r.err != nil {
		t.Fatal(r.err)
	}
	if m := f.sentJSON("POST", "/goals/draft"); m["sentence"] != "stop my dev VMs at 7pm on weekdays" {
		t.Fatalf("body %v", m)
	}
	wantAll(t, r.stdout, "Dev VMs at night", "draft", "2 VMs: vm_1, vm_2", "stop at 19:00, start at 07:30")
	wantAll(t, r.stderr, "Nothing is created yet",
		"pantech goals create --name 'Dev VMs at night' --kind stop_on_schedule --vm vm_1 --vm vm_2 --stop-at 19:00 --start-at 07:30 --time-zone Africa/Lagos --days mon,tue")
	if len(f.sent("POST", "/goals")) != 0 {
		t.Fatal("draft created a goal")
	}

	r = run(t, srv, "", "goals", "draft", "stop", "my", "dev", "VMs", "--create")
	if r.err != nil {
		t.Fatal(r.err)
	}
	body := string(f.sent("POST", "/goals")[0].Body)
	want := `{"name":"Dev VMs at night","kind":"stop_on_schedule","template":{"instances":{"instance_ids":["vm_1","vm_2"]},"schedule":{"stop_at":"19:00","start_at":"07:30","time_zone":"Africa/Lagos","days":["mon","tue"]}},"approval_mode":"ask_every_change"}`
	if body != want {
		t.Fatalf("body %s\nwant %s", body, want)
	}
	if k := f.sent("POST", "/goals")[0].IdempotencyKey; k == "" {
		t.Fatal("create sent no Idempotency-Key")
	}
}

func TestGoalsDraftPlannerUnavailable(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /goals/draft", 503, `{"status":503,"code":"GOAL_PLANNER_UNAVAILABLE","detail":"Drafting is not available right now."}`)
	r := run(t, srv, "", "goals", "draft", "anything")
	if r.err == nil || !strings.Contains(r.err.Error(), "pantech goals create --help") {
		t.Fatalf("err %v", r.err)
	}
}

func TestGoalsDraftRateLimited(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.onWithHeader("POST /goals/draft", 429, `{"status":429,"code":"RATE_LIMITED","detail":"The organization drafted 100 goals today."}`, map[string]string{"Retry-After": "7200"})
	start := time.Now()
	r := run(t, srv, "", "goals", "draft", "stop idle VMs")
	if r.err == nil || !strings.Contains(r.err.Error(), "Too many goal drafts") || !strings.Contains(r.err.Error(), "Try again in 2 h") {
		t.Fatalf("err %v", r.err)
	}
	if n := len(f.sent("POST", "/goals/draft")); n != 1 || time.Since(start) > 10*time.Second {
		t.Fatalf("%d drafts sent in %v: a wait of hours is reported, not slept through", n, time.Since(start))
	}
}

func TestGoalsUpdateAndDelete(t *testing.T) {
	f, srv := newFakeAPI(t)
	paused := strings.Replace(goalJSON, `"status":"active","paused_reason":null`, `"status":"paused","paused_reason":"paused_by_member"`, 1)
	f.on("PATCH /goals/goal_1", 200, paused)
	f.on("DELETE /goals/goal_1", 204, ``)

	r := run(t, srv, "", "goals", "update", "goal_1", "--pause")
	if r.err != nil {
		t.Fatal(r.err)
	}
	if string(f.sent("PATCH", "/goals/goal_1")[0].Body) != `{"status":"paused"}` {
		t.Fatalf("body %s", f.sent("PATCH", "/goals/goal_1")[0].Body)
	}
	wantAll(t, r.stdout, "paused by a member")
	if r := run(t, srv, "", "goals", "update", "goal_1"); r.err == nil || !IsUsage(r.err) {
		t.Fatalf("err %v", r.err)
	}

	if r := run(t, srv, "", "goals", "delete", "goal_1"); r.err == nil || !strings.Contains(r.err.Error(), "--yes") {
		t.Fatalf("deleted without asking: %v", r.err)
	}
	if len(f.sent("DELETE", "/goals/goal_1")) != 0 {
		t.Fatal("deleted without asking")
	}
	if r := run(t, srv, "", "goals", "delete", "goal_1", "--yes"); r.err != nil {
		t.Fatal(r.err)
	}
	if len(f.sent("DELETE", "/goals/goal_1")) != 1 {
		t.Fatal("not deleted")
	}
}

func TestGoalProposalsList(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /goals/goal_1/proposals", 200, `{"data":[`+goalProposalOpen+`,`+goalProposalAdvice+`],"next_cursor":null}`)
	r := run(t, srv, "", "goals", "proposals", "list", "goal_1")
	if r.err != nil {
		t.Fatal(r.err)
	}
	wantAll(t, r.stdout, "gprop_1", "stop VM", "dev-1", "running → stopped", "NGN 8,500.00 less", "low", "advice: new VM", "Business → Starter")

	if r := run(t, srv, "", "goals", "proposals", "list", "goal_1", "--state", "open", "-q"); r.err != nil || r.stdout != "gprop_1\ngprop_2\n" {
		t.Fatalf("stdout %q, err %v", r.stdout, r.err)
	}
}

func TestGoalProposalsApproveReadsTheVersionAndAsks(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /goals", 200, `{"data":[`+goalJSON+`],"next_cursor":null}`)
	f.on("GET /goals/goal_1/proposals", 200, `{"data":[`+goalProposalOpen+`],"next_cursor":null}`)
	f.on("POST /goal-proposals/gprop_1/approve", 200, goalProposalRunning)

	// No terminal to ask in: refused before anything runs.
	r := run(t, srv, "", "goals", "proposals", "approve", "gprop_1")
	if r.err == nil || !strings.Contains(r.err.Error(), "stop VM dev-1: running → stopped") || !strings.Contains(r.err.Error(), "--yes") {
		t.Fatalf("err %v", r.err)
	}
	if len(f.sent("POST", "/goal-proposals/gprop_1/approve")) != 0 {
		t.Fatal("approved without asking")
	}

	r = run(t, srv, "", "goals", "proposals", "approve", "gprop_1", "--yes")
	if r.err != nil {
		t.Fatal(r.err)
	}
	if m := f.sentJSON("POST", "/goal-proposals/gprop_1/approve"); m["version"] != float64(3) {
		t.Fatalf("body %v", m)
	}
	wantAll(t, r.stderr, "Approved gprop_1", "pantech operations wait op_9")
}

func TestGoalProposalsApproveWithVersion(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /goal-proposals/gprop_1/approve", 200, goalProposalRunning)
	r := run(t, srv, "", "goals", "proposals", "approve", "gprop_1", "--version", "7", "--yes", "-q")
	if r.err != nil || r.stdout != "op_9\n" {
		t.Fatalf("stdout %q, err %v", r.stdout, r.err)
	}
	if m := f.sentJSON("POST", "/goal-proposals/gprop_1/approve"); m["version"] != float64(7) {
		t.Fatalf("body %v", m)
	}
	if len(f.sent("GET", "/goals")) != 0 {
		t.Fatal("read the proposals although --version was given")
	}
}

func TestGoalProposalsApproveRefusesAdviceAndStale(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /goals/goal_1/proposals", 200, `{"data":[`+goalProposalAdvice+`],"next_cursor":null}`)
	f.on("GET /goals", 200, `{"data":[`+goalJSON+`],"next_cursor":null}`)
	r := run(t, srv, "", "goals", "proposals", "approve", "gprop_2", "--goal", "goal_1", "--yes")
	if r.err == nil || !strings.Contains(r.err.Error(), "advice") || !strings.Contains(r.err.Error(), "reject gprop_2") {
		t.Fatalf("err %v", r.err)
	}

	f.on("POST /goal-proposals/gprop_1/approve", 409, `{"status":409,"code":"PROPOSAL_STALE","detail":"The resource changed."}`)
	r = run(t, srv, "", "goals", "proposals", "approve", "gprop_1", "--version", "3", "--yes")
	if r.err == nil || !strings.Contains(r.err.Error(), "Read the proposals again") {
		t.Fatalf("err %v", r.err)
	}
	if r := run(t, srv, "", "goals", "proposals", "approve", "goal_1"); r.err == nil || !IsUsage(r.err) {
		t.Fatalf("err %v", r.err)
	}
	for _, bad := range []string{"..", "gprop_../../goals/goal_1", "gprop_1/x", "gprop_1?x=1"} {
		for _, verb := range []string{"approve", "reject"} {
			if r := run(t, srv, "", "goals", "proposals", verb, bad, "--yes"); r.err == nil || !IsUsage(r.err) {
				t.Fatalf("%s %q: err %v", verb, bad, r.err)
			}
		}
	}
}

func TestGoalProposalsReject(t *testing.T) {
	f, srv := newFakeAPI(t)
	rejected := strings.Replace(goalProposalAdvice, `"state":"open"`, `"state":"rejected"`, 1)
	f.on("POST /goal-proposals/gprop_2/reject", 200, rejected)
	r := run(t, srv, "", "goals", "proposals", "reject", "gprop_2")
	if r.err != nil {
		t.Fatal(r.err)
	}
	if b := string(f.sent("POST", "/goal-proposals/gprop_2/reject")[0].Body); b != `{}` {
		t.Fatalf("body %s", b)
	}
	wantAll(t, r.stderr, "Rejected gprop_2")
}

func TestGoalsPausedByPantech(t *testing.T) {
	f, srv := newFakeAPI(t)
	paused := strings.Replace(goalJSON, `"status":"active","paused_reason":null`, `"status":"paused","paused_reason":"paused_by_pantech"`, 1)
	f.on("GET /goals/goal_1", 200, paused)
	f.on("PATCH /goals/goal_1", 409, `{"status":409,"code":"GOAL_PAUSED_BY_PANTECH","detail":"Pantech paused this goal."}`)
	r := run(t, srv, "", "goals", "get", "goal_1")
	if r.err != nil {
		t.Fatal(r.err)
	}
	wantAll(t, r.stdout, "paused by Pantech")
	if strings.Contains(r.stderr, "--resume") {
		t.Fatalf("offered to resume a goal Pantech paused:\n%s", r.stderr)
	}
	if r := run(t, srv, "", "goals", "update", "goal_1", "--resume"); r.err == nil || !strings.Contains(r.err.Error(), "only Pantech support") ||
		!strings.Contains(r.err.Error(), "reject its proposals") {
		t.Fatalf("err %v", r.err)
	}

	f.on("GET /goals", 200, `{"data":[`+paused+`],"next_cursor":null}`)
	if r := run(t, srv, "", "goals", "list"); r.err != nil || !strings.Contains(r.stdout, "paused by Pantech") {
		t.Fatalf("stdout %q, err %v", r.stdout, r.err)
	}
}

func TestGoalProposalsApprovePausedByPantechAndConflict(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /goal-proposals/gprop_1/approve", 409, `{"status":409,"code":"GOAL_PAUSED_BY_PANTECH","detail":"Pantech paused this proposal's goal."}`)
	r := run(t, srv, "", "goals", "proposals", "approve", "gprop_1", "--version", "3", "--yes")
	if r.err == nil || !strings.Contains(r.err.Error(), "only Pantech support") || !strings.Contains(r.err.Error(), "reject its proposals") {
		t.Fatalf("err %v", r.err)
	}
	f.on("POST /goal-proposals/gprop_1/approve", 409, `{"status":409,"code":"CONFLICT","detail":"The proposal changed."}`)
	r = run(t, srv, "", "goals", "proposals", "approve", "gprop_1", "--version", "3", "--yes")
	if r.err == nil || !strings.Contains(r.err.Error(), "Read it again") {
		t.Fatalf("err %v", r.err)
	}
	sent := f.sent("POST", "/goal-proposals/gprop_1/approve")
	if len(sent) != 2 || sent[0].Header.Get("Idempotency-Key") == sent[1].Header.Get("Idempotency-Key") {
		t.Fatalf("%d approvals; each needs its own Idempotency-Key", len(sent))
	}
}

func TestGoalProposalsHiddenMonthlyEffect(t *testing.T) {
	f, srv := newFakeAPI(t)
	hidden := strings.Replace(goalProposalOpen, `"monthly_effect":{"amount_minor":-850000,"currency":"NGN"}`, `"monthly_effect":null`, 1)
	f.on("GET /goals/goal_1/proposals", 200, `{"data":[`+hidden+`],"next_cursor":null}`)
	f.on("GET /goals", 200, `{"data":[`+goalJSON+`],"next_cursor":null}`)
	r := run(t, srv, "", "goals", "proposals", "list", "goal_1")
	if r.err != nil {
		t.Fatal(r.err)
	}
	wantAll(t, r.stdout, "hidden")
	if strings.Contains(r.stdout, "no change") || strings.Contains(r.stdout, "0.00") {
		t.Fatalf("a hidden effect shown as zero:\n%s", r.stdout)
	}
	r = run(t, srv, "", "goals", "proposals", "approve", "gprop_1")
	if r.err == nil || !strings.Contains(r.err.Error(), "monthly effect hidden") {
		t.Fatalf("err %v", r.err)
	}
}
