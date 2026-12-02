package cli

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
	"github.com/Pantech-Dynamics/pantech-cli/internal/output"
)

// AI migration proposals: Pantech's planner proposes, item by item, what to
// move onto which plan and in which wave, and what to leave behind. A
// proposal changes nothing until it is applied.

func proposalsPath(migrationID string) string { return migrationPath(migrationID) + "/proposals" }
func proposalPath(migrationID, id string) string {
	return proposalsPath(migrationID) + "/" + url.PathEscape(id)
}

func newMigrateProposalsCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "proposals",
		Aliases: []string{"proposal"},
		Short:   "Ask the AI planner which items to move, onto which plans, in which waves",
		Long: `Ask Pantech's migration planner to propose, item by item, which servers,
databases and volumes of a plan to move, onto which Pantech plan, in which
wave, and which to leave behind, with a safety summary, risks and questions to
answer. The planner reads only sizes, instance types, regions, prices and
Pantech's safety verdict. Savings are Pantech's own arithmetic from list and
plan prices, in USD.

A proposal changes nothing until you apply it: apply sets each moved item's
plan (including it again if it was excluded) and excludes each item left
behind, the same edits as pantech migrate item. One proposal runs at a time
per plan, and a plan keeps at most 20. Owners and admins only.`,
	}
	cmd.AddCommand(
		newMigrateProposalsCreateCmd(a),
		newMigrateProposalsListCmd(a),
		newMigrateProposalsGetCmd(a),
		newMigrateProposalsApplyCmd(a),
	)
	return cmd
}

// proposalStatusNote says what a proposal's status means for the user.
func proposalStatusNote(p *api.MigrationProposal) string {
	switch p.Status {
	case "running":
		return "the planner is working on it (at most about 90 seconds)"
	case "proposed":
		return "ready to review and apply"
	case "held":
		return "the plan needs a review by Pantech first, so this proposal cannot be applied"
	case "failed":
		return p.Failed().Failure.Message
	case "applied":
		return "applied to the plan"
	}
	return p.Status
}

func proposalCounts(p *api.MigrationProposal) (moved, left int) {
	if p.Proposal == nil {
		return 0, 0
	}
	for _, it := range p.Proposal.Items {
		if it.Action == "leave_behind" {
			left++
		} else {
			moved++
		}
	}
	return moved, left
}

// saving is a monthly saving as text; negative means Pantech costs more.
func saving(minor int64, currency string) string {
	if currency == "" {
		currency = "USD"
	}
	switch {
	case minor > 0:
		return money(minor, currency) + " less"
	case minor < 0:
		return money(-minor, currency) + " more"
	}
	return "—"
}

func proposalDetail(out *output.Printer, p *api.MigrationProposal) output.Detail {
	d := output.Detail{
		Title:    "Proposal for " + p.MigrationID,
		State:    out.State(p.Status),
		Subtitle: p.ID,
		Sections: [][]output.Pair{
			{{"Status", proposalStatusNote(p)}, {"Safety", p.SafetyLevel}},
		},
	}
	if pl := p.Proposal; pl != nil {
		moved, left := proposalCounts(p)
		d.Sections = append(d.Sections, []output.Pair{
			{"Moves", count(moved, "item")},
			{"Leaves behind", count(left, "item")},
			{"Saving", saving(pl.TotalMonthlySavingMinor, pl.Currency) + out.Dim(" a month at list and plan prices")},
		})
		safety := []output.Pair{{"Safety summary", pl.SafetySummary}}
		for _, r := range pl.Risks {
			safety = append(safety, output.Pair{"Risk", r})
		}
		for _, q := range pl.CustomerQuestions {
			safety = append(safety, output.Pair{"Question", q})
		}
		d.Sections = append(d.Sections, safety)
	}
	d.Sections = append(d.Sections, []output.Pair{{"Created", output.When(p.CreatedAt)}, {"Completed", output.When(p.CompletedAt)}, {"Applied", output.When(p.AppliedAt)}})
	switch p.Status {
	case "running":
		d.Next = [][2]string{{"Follow it", "pantech migrate proposals get " + p.MigrationID + " " + p.ID + " --wait"}}
	case "proposed":
		d.Next = [][2]string{{"Apply it", "pantech migrate proposals apply " + p.MigrationID + " " + p.ID}}
	case "held":
		d.Next = [][2]string{{"See the plan's review", "pantech migrate show " + p.MigrationID}}
	case "failed":
		d.Next = [][2]string{{"Ask again", "pantech migrate proposals create " + p.MigrationID}}
	case "applied":
		d.Next = [][2]string{{"See the plan", "pantech migrate show " + p.MigrationID}}
	}
	return d
}

// printProposalItems lists what the proposal does with each item: moves in
// wave order, then what it leaves behind.
func (a *app) printProposalItems(p *api.MigrationProposal) {
	if p.Proposal == nil || len(p.Proposal.Items) == 0 {
		return
	}
	items := append([]api.MigrationProposalItem{}, p.Proposal.Items...)
	sort.SliceStable(items, func(i, j int) bool {
		wi, wj := items[i].Wave, items[j].Wave
		if wi == 0 {
			wi = 1 << 30
		}
		if wj == 0 {
			wj = 1 << 30
		}
		if wi != wj {
			return wi < wj
		}
		return items[i].ItemKey < items[j].ItemKey
	})
	rows := make([][]string, len(items))
	for i, it := range items {
		wave := strconv.Itoa(it.Wave)
		action := "move"
		if it.Action == "leave_behind" {
			wave, action = "—", "leave behind"
		}
		note := it.DowntimeNote
		if note == "" {
			note = "—"
		}
		rows[i] = []string{it.ItemKey, action, output.Or(it.PantechPlanSlug), wave, saving(it.MonthlySavingMinor, p.Proposal.Currency), note}
	}
	a.out.Line("")
	a.out.Table([]string{"key", "action", "plan", "wave", "a month", "downtime"}, rows)
}

func (a *app) printProposal(p *api.MigrationProposal, raw []byte) {
	switch {
	case a.out.JSON:
		a.out.RawJSON(raw)
	case a.out.Quiet:
		a.out.Line("%s", output.Clean(p.ID))
	default:
		a.out.Print(proposalDetail(a.out, p))
		a.printProposalItems(p)
	}
}

// waitProposal follows a proposal until the planner is done, then prints it.
func (a *app) waitProposal(cmd *cobra.Command, c *api.Client, migrationID, id string) error {
	steps := a.out.Steps()
	steps.Start("Planning")
	var raw []byte
	p, err := api.WaitMigrationProposal(ctx(cmd), c, migrationID, id, &raw)
	if err != nil {
		steps.Fail("", "")
		var failed *api.MigrateFailed
		if errors.As(err, &failed) && p != nil {
			if a.out.JSON {
				a.out.RawJSON(raw)
			}
			return fmt.Errorf("%w\nAsk again: pantech migrate proposals create %s", err, migrationID)
		}
		return migrateError(err, migrationID)
	}
	if p.Status == "held" {
		steps.Mark("Held", "")
	} else {
		steps.Done("Proposed", "")
	}
	a.printProposal(p, raw)
	return nil
}

func newMigrateProposalsCreateCmd(a *app) *cobra.Command {
	var noWait bool
	cmd := &cobra.Command{
		Use:   "create <migration id>",
		Short: "Ask the AI planner for a proposal, and wait for it",
		Long: `Ask the AI planner for a proposal for a plan. It works in the background, for
at most about 90 seconds; this waits for it (checking every 3 seconds) and
shows it, unless --no-wait. A proposal ends proposed (review it, then apply
it), held (the plan needs a review by Pantech first; it cannot be applied) or
failed. Nothing is changed until you apply it.`,
		Example: `  pantech migrate proposals create mig_123
  pantech migrate proposals create mig_123 --no-wait -q`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			var p api.MigrationProposal
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPost, Path: proposalsPath(args[0])}, &p)
			if err != nil {
				return migrateError(err, args[0])
			}
			if !noWait && !p.Done() {
				return a.waitProposal(cmd, c, args[0], p.ID)
			}
			switch {
			case a.out.JSON:
				a.out.RawJSON(res.Body)
			case a.out.Quiet:
				a.out.Line("%s", output.Clean(p.ID))
			case !p.Done():
				a.out.Line("%s", output.Clean(p.ID))
				a.out.Success("Asked the planner for proposal %s.", p.ID)
				a.out.Next("Follow it", "pantech migrate proposals get "+args[0]+" "+p.ID+" --wait")
			default:
				a.printProposal(&p, res.Body)
			}
			if p.Status == "failed" {
				return p.Failed()
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&noWait, "no-wait", false, "return at once with the proposal's id")
	return cmd
}

func newMigrateProposalsListCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:     "list <migration id>",
		Aliases: []string{"ls"},
		Short:   "List a plan's proposals, newest first",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			list, raw, err := listItems[api.MigrationProposal](cmd, c, proposalsPath(args[0]), nil)
			if err != nil {
				return migrateError(err, args[0])
			}
			if printList(a, list, raw, func(p api.MigrationProposal) string { return p.ID }, "No proposals yet.", "") {
				if len(list) == 0 && !a.out.JSON && !a.out.Quiet {
					a.out.Next("Ask for one", "pantech migrate proposals create "+args[0])
				}
				return nil
			}
			rows := make([][]string, len(list))
			for i := range list {
				p := &list[i]
				moved, left := proposalCounts(p)
				save := "—"
				if p.Proposal != nil {
					save = saving(p.Proposal.TotalMonthlySavingMinor, p.Proposal.Currency)
				}
				rows[i] = []string{a.out.Dim(p.ID), a.out.State(p.Status), p.SafetyLevel, strconv.Itoa(moved), strconv.Itoa(left), save, output.Ago(p.CreatedAt)}
			}
			a.out.Table([]string{"id", "status", "safety", "moves", "leaves", "a month", "created"}, rows)
			a.out.Summary(count(len(list), "proposal"))
			return nil
		},
	}
}

func newMigrateProposalsGetCmd(a *app) *cobra.Command {
	var wait bool
	cmd := &cobra.Command{
		Use:     "get <migration id> <proposal id>",
		Aliases: []string{"show"},
		Short:   "Show a proposal: each item's plan and wave, risks and questions",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			var p api.MigrationProposal
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodGet, Path: proposalPath(args[0], args[1])}, &p)
			if err != nil {
				return migrateError(err, args[0])
			}
			if wait && !p.Done() {
				return a.waitProposal(cmd, c, args[0], p.ID)
			}
			a.printProposal(&p, res.Body)
			return nil
		},
	}
	cmd.Flags().BoolVar(&wait, "wait", false, "wait while the planner is still working on it")
	return cmd
}

func newMigrateProposalsApplyCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "apply <migration id> <proposal id>",
		Short: "Write a proposal's choices to its plan (nothing is created or moved)",
		Long: `Write a proposed proposal's choices to its plan: each item it moves gets its
proposed plan (and is included again if it was excluded), each item it leaves
behind is excluded. The proposal is checked again against the plan as it is
now; if the plan changed since, ask for a new one. Nothing is created or moved,
and applying an applied proposal changes nothing.`,
		Example: `  pantech migrate proposals apply mig_123 mpr_456`,
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			var p api.MigrationProposal
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPost, Path: proposalPath(args[0], args[1]) + "/apply"}, &p)
			if err != nil {
				return migrateError(err, args[0])
			}
			switch {
			case a.out.JSON:
				a.out.RawJSON(res.Body)
			case a.out.Quiet:
				a.out.Line("%s", output.Clean(p.ID))
			default:
				moved, left := proposalCounts(&p)
				a.out.Success("Applied %s to %s: %s to move, %s left behind.", p.ID, p.MigrationID, count(moved, "item"), count(left, "item"))
				a.out.Next("See the plan", "pantech migrate show "+p.MigrationID)
			}
			return nil
		},
	}
}
