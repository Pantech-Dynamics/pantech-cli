package cli

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
	"github.com/Pantech-Dynamics/pantech-cli/internal/output"
)

// Goals: say what you want (stop dev VMs at night, right-size, stop idle VMs,
// remove old storage) and Pantech proposes the changes, each for a person to
// approve. Nothing runs without asking unless the goal's approval mode allows
// it, and a delete always needs a person.

var goalKind = kind{prefix: "goal_", path: "/goals", noun: "goal", listCmd: "pantech goals list", noSearch: true}

var goalKinds = []string{"stop_on_schedule", "rightsize", "stop_idle", "cleanup_storage"}

var approvalModes = []string{"ask_every_change", "allow_low_risk", "allow_all"}

func goalPath(id string) string { return "/goals/" + url.PathEscape(id) }

func resolveGoal(cmd *cobra.Command, c *api.Client, ref string) (string, error) {
	return resolve(cmd, c, goalKind, ref, func(g api.Goal) (string, string) { return g.ID, g.Name })
}

func newGoalsCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "goals",
		Aliases: []string{"goal"},
		Short:   "Say what you want; Pantech proposes the changes for you to approve",
		Long: `Set goals and decide on the changes they propose. A goal is one of four kinds:

  stop_on_schedule  stop VMs at a time of day and start them again
  rightsize         resize VMs that really struggle; advise a smaller plan for
                    those that are too big (never done for you)
  stop_idle         stop VMs that did almost nothing for a week
  cleanup_storage   delete volumes unattached for 14 days and/or snapshots
                    older than 30 days

Pantech evaluates each goal every 15 minutes and proposes changes, one each,
with what it does to the monthly bill and a risk. Nothing changes until a
person approves a proposal ("pantech goals proposals approve"), unless the
goal's approval mode lets it run without asking:

  ask_every_change  a person approves every change (the default)
  allow_low_risk    a schedule's stops and starts run by themselves
  allow_all         every change but a delete runs by itself

A delete always needs a person. Changes that run by themselves run as the
goal's creator. Access policies use goals:Read, goals:Create, goals:Update,
goals:Delete and goals:Approve.`,
	}
	cmd.AddCommand(
		newGoalsListCmd(a),
		newGoalsGetCmd(a),
		newGoalsCreateCmd(a),
		newGoalsDraftCmd(a),
		newGoalsUpdateCmd(a),
		newGoalsDeleteCmd(a),
		newGoalProposalsCmd(a),
	)
	return cmd
}

// goalsError explains the errors of goals with what to do next.
func goalsError(err error) error {
	switch {
	case api.IsCode(err, "GOALS_UNAVAILABLE"):
		return fmt.Errorf("%w\nGoals are not available right now. Try again later.", err)
	case api.IsCode(err, "RATE_LIMITED"):
		return fmt.Errorf("%w\nToo many requests. Try again %s.", err, retryText(err))
	case api.IsCode(err, "INSUFFICIENT_SCOPE"):
		return fmt.Errorf("%w\nThis key lacks the scope this needs; an AI app's key also needs its delete scope to approve a delete.", err)
	case api.IsCode(err, "GOAL_PLANNER_UNAVAILABLE"):
		return fmt.Errorf("%w\nDrafting from a sentence is not available right now; everything else about goals works.\nChoose a kind and fill in its fields: pantech goals create --help", err)
	case api.IsCode(err, "GOAL_DRAFT_INVALID"):
		return fmt.Errorf("%w\nSay it another way, or choose a kind and fill in its fields: pantech goals create --help", err)
	case api.IsCode(err, "GOAL_LIMIT_REACHED"):
		return fmt.Errorf("%w\nDelete a goal first: pantech goals list", err)
	case api.IsCode(err, "GOAL_MODE_CREATOR_ONLY"):
		return fmt.Errorf("%w\nOnly the goal's creator can let it run changes without asking; anyone may set it back to ask_every_change.", err)
	case api.IsCode(err, "GOAL_PAUSED_BY_PANTECH"):
		return fmt.Errorf("%w\nPantech paused this goal, so nothing of it runs; only Pantech support can resume it.\nYou can still reject its proposals or delete the goal.", err)
	case api.IsCode(err, "CONFLICT"):
		return fmt.Errorf("%w\nIt changed while this was asked for. Read it again: pantech goals proposals list <goal>", err)
	case api.IsCode(err, "PROPOSAL_STALE"):
		return fmt.Errorf("%w\nThe resource or the proposal changed since you read it. Read the proposals again: pantech goals proposals list <goal>", err)
	case api.IsCode(err, "PROPOSAL_EXPIRED"):
		return fmt.Errorf("%w\nProposals expire after 24 hours; the goal proposes the change again if it still applies.", err)
	case api.IsCode(err, "PROPOSAL_ALREADY_DECIDED"):
		return fmt.Errorf("%w\nIt was already approved, rejected or closed.", err)
	case api.IsCode(err, "PROPOSAL_NOT_APPROVABLE"):
		return fmt.Errorf("%w\nThis proposal is advice: create the new VM yourself if you want it, or dismiss it with pantech goals proposals reject.", err)
	}
	return err
}

// retryText says when to try again after a 429: "in 42 s", "in 3 h".
func retryText(err error) string {
	var p *api.Problem
	if !errors.As(err, &p) || p.RetryAfter <= 0 {
		return "later"
	}
	switch d := p.RetryAfter; {
	case d < time.Minute:
		return fmt.Sprintf("in %d s", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("in %d min", int((d+time.Minute-1)/time.Minute))
	default:
		return fmt.Sprintf("in %d h", int((d+time.Hour-1)/time.Hour))
	}
}

func kindText(k string) string {
	switch k {
	case "stop_on_schedule":
		return "stop on a schedule"
	case "rightsize":
		return "right-size"
	case "stop_idle":
		return "stop idle VMs"
	case "cleanup_storage":
		return "clean up storage"
	}
	return k
}

func approvalText(m string) string {
	switch m {
	case "ask_every_change":
		return "ask for every change"
	case "allow_low_risk":
		return "low-risk changes run without asking"
	case "allow_all":
		return "every change but a delete runs without asking"
	}
	return m
}

func pausedText(g *api.Goal) string {
	if g.PausedReason == nil {
		return ""
	}
	switch *g.PausedReason {
	case "paused_by_member":
		return "paused by a member"
	case "creator_not_member":
		return "paused: its creator left the organization"
	case "creator_lacks_permission":
		return "paused: its creator may no longer " + output.Or(g.PausedAction)
	case "paused_by_pantech":
		return "paused by Pantech: only Pantech support resumes it"
	}
	return *g.PausedReason
}

func pausedByPantech(g *api.Goal) bool {
	return g.PausedReason != nil && *g.PausedReason == "paused_by_pantech"
}

// targetText says what a template covers in a few words.
func targetText(t api.GoalTemplate) string {
	var parts []string
	if i := t.Instances; i != nil {
		switch {
		case i.All:
			parts = append(parts, "every VM")
		case i.TagKey != nil && *i.TagKey != "":
			tag := *i.TagKey
			if i.TagValue != nil && *i.TagValue != "" {
				tag += "=" + *i.TagValue
			}
			parts = append(parts, "VMs tagged "+tag)
		case len(i.InstanceIDs) > 0:
			parts = append(parts, count(len(i.InstanceIDs), "VM")+": "+strings.Join(i.InstanceIDs, ", "))
		}
	}
	if t.Volumes {
		parts = append(parts, "volumes unattached for 14 days")
	}
	if t.Snapshots {
		parts = append(parts, "snapshots older than 30 days")
	}
	if len(parts) == 0 {
		return "—"
	}
	return strings.Join(parts, "; ")
}

func scheduleText(s *api.GoalSchedule) string {
	if s == nil {
		return ""
	}
	days := "every day"
	if len(s.Days) > 0 {
		days = strings.Join(s.Days, ", ")
	}
	tz := s.TimeZone
	if tz == "" {
		tz = "your organization's time zone"
	}
	return fmt.Sprintf("stop at %s, start at %s (%s), %s", s.StopAt, s.StartAt, tz, days)
}

func goalDetail(out *output.Printer, g *api.Goal) output.Detail {
	state := out.State(g.Status)
	if p := pausedText(g); p != "" {
		state += out.Dim("  " + p)
	}
	what := []output.Pair{{"Kind", kindText(g.Kind)}, {"Covers", targetText(g.Template)}}
	if s := scheduleText(g.Template.Schedule); s != "" {
		what = append(what, output.Pair{"Schedule", s})
	}
	what = append(what, output.Pair{"Approval", approvalText(g.ApprovalMode)})
	d := output.Detail{
		Title:    g.Name,
		State:    state,
		Subtitle: g.ID,
		Sections: [][]output.Pair{
			what,
			{{"Created by", g.CreatedBy}, {"Created", output.When(g.CreatedAt)}, {"Updated", output.When(g.UpdatedAt)}},
		},
		Next: [][2]string{{"See its proposals", "pantech goals proposals list " + g.ID}},
	}
	// A goal Pantech paused is resumed only by Pantech support: its state
	// says so, and no resume command is offered.
	if g.Status == "paused" && !pausedByPantech(g) {
		d.Next = append(d.Next, [2]string{"Resume it", "pantech goals update " + g.ID + " --resume"})
	}
	return d
}

func newGoalsListCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List your goals, newest first",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			goals, raw, err := listItems[api.Goal](cmd, c, "/goals", nil)
			if err != nil {
				return goalsError(err)
			}
			if printList(a, goals, raw, func(g api.Goal) string { return g.ID }, "No goals yet.", "pantech goals draft \"stop my dev VMs at 7pm on weekdays\"") {
				return nil
			}
			rows := make([][]string, len(goals))
			for i := range goals {
				g := &goals[i]
				status := a.out.State(g.Status)
				if pausedByPantech(g) {
					status += a.out.Dim(" by Pantech")
				}
				rows[i] = []string{g.Name, a.out.Dim(g.ID), g.Kind, status, g.ApprovalMode, output.Ago(g.CreatedAt)}
			}
			a.out.Table([]string{"name", "id", "kind", "status", "approval", "created"}, rows)
			a.out.Summary(count(len(goals), "goal"))
			return nil
		},
	}
}

func newGoalsGetCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:     "get <goal>",
		Aliases: []string{"show"},
		Short:   "Show a goal, by id or name",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveGoal(cmd, c, args[0])
			if err != nil {
				return goalsError(err)
			}
			var g api.Goal
			show, err := getOne(a, cmd, c, goalPath(id), &g)
			if err != nil || !show {
				return goalsError(err)
			}
			if a.out.Quiet {
				a.out.Line("%s", output.Clean(g.ID))
				return nil
			}
			a.out.Print(goalDetail(a.out, &g))
			return nil
		},
	}
}

// confirmApprovalMode asks before letting a goal run changes without asking.
func (a *app) confirmApprovalMode(mode string) error {
	switch mode {
	case "", "ask_every_change":
		return nil
	case "allow_low_risk", "allow_all":
		return a.confirm(fmt.Sprintf("With %s, %s, as you. Go ahead?", mode, approvalText(mode)))
	}
	return checkOneOf("--approval-mode", mode, approvalModes)
}

func checkOneOf(flag, value string, allowed []string) error {
	for _, v := range allowed {
		if v == value {
			return nil
		}
	}
	return fmt.Errorf("%s %q: use one of %s", flag, value, strings.Join(allowed, ", "))
}

// printGoal prints a goal a write returned.
func (a *app) printGoal(g *api.Goal, raw []byte, done string) {
	switch {
	case a.out.JSON:
		a.out.RawJSON(raw)
	case a.out.Quiet:
		a.out.Line("%s", output.Clean(g.ID))
	default:
		a.out.Success("%s goal %s (%s).", done, g.Name, g.ID)
		a.out.Print(goalDetail(a.out, g))
	}
}

func newGoalsCreateCmd(a *app) *cobra.Command {
	var (
		name, goalKindFlag, tag, stopAt, startAt, timeZone, mode string
		vms, days                                                []string
		allVMs, volumes, snapshots                               bool
	)
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Set a goal: a kind, what it covers, and how changes are approved",
		Long: `Set a goal. Choose its --kind and what it covers:

  stop_on_schedule  --vm or --tag (never --all-vms), --stop-at and --start-at
                    (HH:MM), optionally --time-zone and --days
  rightsize         --vm, --tag or --all-vms
  stop_idle         --vm, --tag or --all-vms
  cleanup_storage   --volumes and/or --snapshots

Nothing changes until a person approves a proposal, unless --approval-mode
lets the goal run some changes without asking (you are asked first). Or let
"pantech goals draft" fill this in from a sentence.`,
		Example: `  pantech goals create --name "Dev VMs at night" --kind stop_on_schedule --tag env=dev --stop-at 19:00 --start-at 07:00 --days mon,tue,wed,thu,fri
  pantech goals create --name "Right-size web" --kind rightsize --vm web-1 --vm web-2
  pantech goals create --name "Old storage" --kind cleanup_storage --volumes --snapshots`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if name == "" || goalKindFlag == "" {
				return &usageError{err: errors.New("--name and --kind are required"), cmd: cmd}
			}
			if err := checkOneOf("--kind", goalKindFlag, goalKinds); err != nil {
				return &usageError{err: err, cmd: cmd}
			}
			if mode != "" {
				if err := checkOneOf("--approval-mode", mode, approvalModes); err != nil {
					return &usageError{err: err, cmd: cmd}
				}
			}
			chosen := 0
			for _, set := range []bool{len(vms) > 0, tag != "", allVMs} {
				if set {
					chosen++
				}
			}
			if chosen > 1 {
				return &usageError{err: errors.New("pass one of --vm, --tag and --all-vms"), cmd: cmd}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			var t api.GoalTemplate
			switch {
			case allVMs:
				t.Instances = &api.GoalInstances{All: true}
			case tag != "":
				k, v, _ := strings.Cut(tag, "=")
				t.Instances = &api.GoalInstances{TagKey: &k}
				if v != "" {
					t.Instances.TagValue = &v
				}
			case len(vms) > 0:
				ids, err := resolveVMs(cmd, c, vms)
				if err != nil {
					return err
				}
				t.Instances = &api.GoalInstances{InstanceIDs: ids}
			}
			if stopAt != "" || startAt != "" {
				t.Schedule = &api.GoalSchedule{StopAt: stopAt, StartAt: startAt, TimeZone: timeZone, Days: days}
			}
			t.Volumes, t.Snapshots = volumes, snapshots
			if err := a.confirmApprovalMode(mode); err != nil {
				return err
			}
			return a.createGoal(cmd, c, api.CreateGoalRequest{Name: name, Kind: goalKindFlag, Template: t, ApprovalMode: mode})
		},
	}
	f := cmd.Flags()
	f.StringVar(&name, "name", "", "1 to 100 characters, for you (required)")
	f.StringVar(&goalKindFlag, "kind", "", "stop_on_schedule, rightsize, stop_idle or cleanup_storage (required)")
	f.StringArrayVar(&vms, "vm", nil, "a VM it covers, by id or name (repeatable, at most 100)")
	f.StringVar(&tag, "tag", "", "the VMs carrying this tag: key or key=value")
	f.BoolVar(&allVMs, "all-vms", false, "every VM of the organization (not for a schedule)")
	f.StringVar(&stopAt, "stop-at", "", "stop_on_schedule: when to stop, HH:MM (24-hour)")
	f.StringVar(&startAt, "start-at", "", "stop_on_schedule: when to start again, HH:MM (24-hour)")
	f.StringVar(&timeZone, "time-zone", "", "stop_on_schedule: an IANA time zone (default: your organization's)")
	f.StringSliceVar(&days, "days", nil, "stop_on_schedule: mon,tue,wed,thu,fri,sat,sun (default: every day)")
	f.BoolVar(&volumes, "volumes", false, "cleanup_storage: propose deleting volumes unattached for 14 days")
	f.BoolVar(&snapshots, "snapshots", false, "cleanup_storage: propose deleting snapshots older than 30 days")
	f.StringVar(&mode, "approval-mode", "", "ask_every_change (default), allow_low_risk or allow_all")
	return cmd
}

func (a *app) createGoal(cmd *cobra.Command, c *api.Client, req api.CreateGoalRequest) error {
	var g api.Goal
	res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPost, Path: "/goals", Body: req}, &g)
	if err != nil {
		return goalsError(api.AsFlags(err, map[string]string{
			"name": "--name", "kind": "--kind", "approval_mode": "--approval-mode",
			"template.schedule.stop_at": "--stop-at", "template.schedule.start_at": "--start-at",
			"template.schedule.time_zone": "--time-zone", "template.schedule.days": "--days",
			"template.instances.tag_key": "--tag", "template.instances.tag_value": "--tag",
		}))
	}
	a.printGoal(&g, res.Body, "Created")
	return nil
}

func newGoalsDraftCmd(a *app) *cobra.Command {
	var create bool
	cmd := &cobra.Command{
		Use:   "draft <sentence>",
		Short: "Turn one sentence into a goal for you to check (creates nothing)",
		Long: `Turn one sentence ("stop my dev VMs at 7pm on weekdays") into a goal: a kind
and what it covers, with every change asked for. It creates nothing: check it,
then run the create command it prints, or pass --create to create it at once.
Your VMs' names and tags reach Pantech's planner only as data, and its answer
must fit a kind exactly and name only your VMs.`,
		Example: `  pantech goals draft "stop my dev VMs at 7pm on weekdays and start them at 7:30"
  pantech goals draft "stop VMs that do nothing" --create`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			sentence := strings.Join(args, " ")
			var d api.GoalDraft
			res, err := c.Do(ctx(cmd), api.Request{
				Method: http.MethodPost, Path: "/goals/draft", NoIdempotencyKey: true,
				Body: map[string]string{"sentence": sentence},
			}, &d)
			if api.IsCode(err, "RATE_LIMITED") {
				return fmt.Errorf("%w\nToo many goal drafts: your organization may draft 5 goals a minute and 100 a day. Try again %s,\nor choose a kind and fill in its fields: pantech goals create --help", err, retryText(err))
			}
			if err != nil {
				return goalsError(err)
			}
			req := api.CreateGoalRequest{Name: d.Name, Kind: d.Kind, Template: d.Template.Input(), ApprovalMode: d.ApprovalMode}
			if create {
				if !a.out.JSON && !a.out.Quiet {
					a.out.Print(draftDetail(&d))
					a.out.Line("")
				}
				return a.createGoal(cmd, c, req)
			}
			switch {
			case a.out.JSON:
				a.out.RawJSON(res.Body)
			case a.out.Quiet:
				a.out.Line("%s", output.Clean(d.Kind))
			default:
				a.out.Print(draftDetail(&d))
				a.out.Note("\nNothing is created yet.")
				a.out.Next("Create it", draftCreateCommand(&d))
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&create, "create", false, "create the drafted goal at once")
	return cmd
}

func draftDetail(d *api.GoalDraft) output.Detail {
	what := []output.Pair{{"Kind", kindText(d.Kind)}, {"Covers", targetText(d.Template)}}
	if s := scheduleText(d.Template.Schedule); s != "" {
		what = append(what, output.Pair{"Schedule", s})
	}
	what = append(what, output.Pair{"Approval", approvalText(d.ApprovalMode)})
	return output.Detail{Title: d.Name, State: "draft", Sections: [][]output.Pair{what}}
}

// draftCreateCommand is the pantech goals create command that creates the
// draft, quoted for a POSIX shell.
func draftCreateCommand(d *api.GoalDraft) string {
	parts := []string{"pantech goals create", "--name " + shellQuote(d.Name), "--kind " + d.Kind}
	if i := d.Template.Instances; i != nil {
		switch {
		case i.All:
			parts = append(parts, "--all-vms")
		case i.TagKey != nil && *i.TagKey != "":
			tag := *i.TagKey
			if i.TagValue != nil && *i.TagValue != "" {
				tag += "=" + *i.TagValue
			}
			parts = append(parts, "--tag "+shellQuote(tag))
		default:
			for _, id := range i.InstanceIDs {
				parts = append(parts, "--vm "+shellQuote(id))
			}
		}
	}
	if s := d.Template.Schedule; s != nil {
		parts = append(parts, "--stop-at "+s.StopAt, "--start-at "+s.StartAt)
		if s.TimeZone != "" {
			parts = append(parts, "--time-zone "+shellQuote(s.TimeZone))
		}
		if len(s.Days) > 0 {
			parts = append(parts, "--days "+strings.Join(s.Days, ","))
		}
	}
	if d.Template.Volumes {
		parts = append(parts, "--volumes")
	}
	if d.Template.Snapshots {
		parts = append(parts, "--snapshots")
	}
	return strings.Join(parts, " ")
}

// shellQuote quotes s for a POSIX shell when it needs it.
func shellQuote(s string) string {
	if s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_./:=@", r))
	}) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func newGoalsUpdateCmd(a *app) *cobra.Command {
	var pause, resume bool
	var mode string
	cmd := &cobra.Command{
		Use:   "update <goal>",
		Short: "Pause or resume a goal, or change how its changes are approved",
		Long: `Pause (--pause) or resume (--resume) a goal, or change its --approval-mode.
Only the goal's creator can let it run changes without asking, since those
changes run as them (you are asked first); anyone who may update it can set
it back to ask_every_change. A goal Pantech paused is resumed only by Pantech
support.`,
		Example: `  pantech goals update "Dev VMs at night" --pause
  pantech goals update goal_123 --approval-mode allow_low_risk`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if pause && resume {
				return &usageError{err: errors.New("pass --pause or --resume, not both"), cmd: cmd}
			}
			body := map[string]string{}
			switch {
			case pause:
				body["status"] = "paused"
			case resume:
				body["status"] = "active"
			}
			if mode != "" {
				if err := checkOneOf("--approval-mode", mode, approvalModes); err != nil {
					return &usageError{err: err, cmd: cmd}
				}
				body["approval_mode"] = mode
			}
			if len(body) == 0 {
				return &usageError{err: errors.New("nothing to change: pass --pause, --resume or --approval-mode"), cmd: cmd}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveGoal(cmd, c, args[0])
			if err != nil {
				return goalsError(err)
			}
			if err := a.confirmApprovalMode(mode); err != nil {
				return err
			}
			var g api.Goal
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPatch, Path: goalPath(id), Body: body}, &g)
			if err != nil {
				return goalsError(err)
			}
			a.printGoal(&g, res.Body, "Updated")
			return nil
		},
	}
	f := cmd.Flags()
	f.BoolVar(&pause, "pause", false, "pause the goal: it proposes nothing until resumed")
	f.BoolVar(&resume, "resume", false, "resume a paused goal")
	f.StringVar(&mode, "approval-mode", "", "ask_every_change, allow_low_risk or allow_all")
	return cmd
}

func newGoalsDeleteCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:     "delete <goal>",
		Aliases: []string{"rm"},
		Short:   "Delete a goal, by id or name; its open proposals are withdrawn",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveGoal(cmd, c, args[0])
			if err != nil {
				return goalsError(err)
			}
			if err := a.confirm(fmt.Sprintf("Delete goal %s (%s)? Its open proposals are withdrawn; approved ones run to their end.", args[0], id)); err != nil {
				return err
			}
			if _, err := c.Do(ctx(cmd), api.Request{Method: http.MethodDelete, Path: goalPath(id)}, nil); err != nil {
				return goalsError(err)
			}
			if a.out.Quiet || a.out.JSON {
				return nil
			}
			a.out.Success("Deleted goal %s.", args[0])
			return nil
		},
	}
}
