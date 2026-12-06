package cli

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
	"github.com/Pantech-Dynamics/pantech-cli/internal/output"
)

// A goal's proposals: one change each, for a person to approve or reject.
// Approving runs the change at once through the resource's own operation.

func goalProposalPath(id string) string { return "/goal-proposals/" + url.PathEscape(id) }

func newGoalProposalsCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "proposals",
		Aliases: []string{"proposal"},
		Short:   "List a goal's proposed changes, and approve or reject them",
		Long: `List the changes a goal proposed, and approve or reject them, one at a time.

Approving runs the change at once, as you, through the resource's own
operation (stop, start, resize or delete): you need goals:Approve and the
change's own permission, such as instances:Stop. You are asked first unless
--yes. A proposal is decided once, and expires after 24 hours. A new_instance
proposal is advice (a smaller plan means a new VM only you can create): it is
never approved, only dismissed with reject.`,
	}
	cmd.AddCommand(newGoalProposalsListCmd(a), newGoalProposalsApproveCmd(a), newGoalProposalsRejectCmd(a))
	return cmd
}

func changeText(c string) string {
	switch c {
	case "stop_instance":
		return "stop VM"
	case "start_instance":
		return "start VM"
	case "resize_instance":
		return "resize VM"
	case "new_instance":
		return "advice: new VM"
	case "delete_volume":
		return "delete volume"
	case "delete_snapshot":
		return "delete snapshot"
	}
	return c
}

// effectText is what a change does to a month's bill. Nil is hidden: the
// change cannot be priced, or the key's member may not read billing
// (billing:Read). It is never shown as no change.
func effectText(m *api.Money) string {
	switch {
	case m == nil:
		return "hidden"
	case m.AmountMinor < 0:
		return money(-m.AmountMinor, m.Currency) + " less"
	case m.AmountMinor > 0:
		return money(m.AmountMinor, m.Currency) + " more"
	}
	return "no change"
}

func proposalChange(p *api.GoalProposal) string {
	return fmt.Sprintf("%s %s: %s → %s", changeText(p.Change), p.Resource.Name, p.Current, p.Proposed)
}

func newGoalProposalsListCmd(a *app) *cobra.Command {
	var state string
	cmd := &cobra.Command{
		Use:     "list <goal>",
		Aliases: []string{"ls"},
		Short:   "List a goal's proposals, newest first",
		Long: `List the changes a goal proposed, newest first, in every state: open (waiting
for a person), approved, running, done, failed, rejected, expired (not
approved within 24 hours) or stale (the resource changed). --state shows one.`,
		Example: `  pantech goals proposals list "Dev VMs at night"
  pantech goals proposals list goal_123 --state open`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveGoal(cmd, c, args[0])
			if err != nil {
				return goalsError(err)
			}
			all, raw, err := listItems[api.GoalProposal](cmd, c, goalPath(id)+"/proposals", nil)
			if err != nil {
				return goalsError(err)
			}
			list, kept := all, raw
			if state != "" {
				list, kept = nil, nil
				for i, p := range all {
					if p.State == state {
						list, kept = append(list, p), append(kept, raw[i])
					}
				}
			}
			if printList(a, list, kept, func(p api.GoalProposal) string { return p.ID }, "No proposals.", "") {
				return nil
			}
			rows := make([][]string, len(list))
			open := 0
			for i := range list {
				p := &list[i]
				if p.Approvable {
					open++
				}
				rows[i] = []string{a.out.Dim(p.ID), changeText(p.Change), p.Resource.Name, p.Current + " → " + p.Proposed, effectText(p.MonthlyEffect), p.Risk, a.out.State(p.State), output.Ago(p.CreatedAt)}
			}
			a.out.Table([]string{"id", "change", "resource", "now → proposed", "a month", "risk", "state", "proposed"}, rows)
			a.out.Summary(count(len(list), "proposal"), fmt.Sprintf("%d to decide", open))
			if open > 0 {
				a.out.Next("Approve one", "pantech goals proposals approve <proposal id>")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&state, "state", "", "only proposals in this state: open, approved, running, done, failed, rejected, expired or stale")
	return cmd
}

// findProposal reads a proposal from its goal's list: the API has no route
// for one proposal. With no goal, every goal is searched (at most 20).
func findProposal(cmd *cobra.Command, c *api.Client, goalRef, proposalID string) (*api.GoalProposal, error) {
	var goalIDs []string
	if goalRef != "" {
		id, err := resolveGoal(cmd, c, goalRef)
		if err != nil {
			return nil, err
		}
		goalIDs = []string{id}
	} else {
		goals, err := api.ListAll[api.Goal](ctx(cmd), c, "/goals", nil)
		if err != nil {
			return nil, err
		}
		for _, g := range goals {
			goalIDs = append(goalIDs, g.ID)
		}
	}
	for _, gid := range goalIDs {
		list, err := api.ListAll[api.GoalProposal](ctx(cmd), c, goalPath(gid)+"/proposals", nil)
		if err != nil {
			return nil, err
		}
		for i := range list {
			if list[i].ID == proposalID {
				return &list[i], nil
			}
		}
	}
	return nil, fmt.Errorf("no goal proposal %s in your goals\nSee: pantech goals proposals list <goal>", proposalID)
}

// checkProposalID refuses anything but a proposal id before a write, so a
// path segment such as ".." can never reach the URL.
func checkProposalID(cmd *cobra.Command, id string) error {
	if !strings.HasPrefix(id, "gprop_") || strings.ContainsAny(id, "/\\?#%") || strings.Contains(id, "..") {
		return &usageError{fmt.Errorf("%q is not a proposal id (gprop_…)", id), cmd}
	}
	return nil
}

func newGoalProposalsApproveCmd(a *app) *cobra.Command {
	var version int
	var goal string
	cmd := &cobra.Command{
		Use:   "approve <proposal id>",
		Short: "Approve one proposed change; it runs at once, as you",
		Long: `Approve one proposed change, at the version you read, and run it at once
through the resource's own operation, as you. Without --version the proposal
is read first (from --goal, or from every goal) and shown, and you are asked
to go ahead unless --yes. If the resource or the proposal changed since it was
read, the approval is refused (PROPOSAL_STALE): read the proposals again.
A goal Pantech paused runs nothing (GOAL_PAUSED_BY_PANTECH): you can still
reject its proposals or delete it.`,
		Example: `  pantech goals proposals approve gprop_123
  pantech goals proposals approve gprop_123 --goal "Dev VMs at night"
  pantech goals proposals approve gprop_123 --version 3 --yes`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := args[0]
			if err := checkProposalID(cmd, id); err != nil {
				return err
			}
			if cmd.Flags().Changed("version") && version < 1 {
				return &usageError{errors.New("--version must be 1 or more"), cmd}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			question := "Approve proposal " + id + "? It runs at once, as you."
			if version == 0 {
				p, err := findProposal(cmd, c, goal, id)
				if err != nil {
					return goalsError(err)
				}
				if !p.Approvable {
					if p.Change == "new_instance" {
						return fmt.Errorf("proposal %s is advice and cannot be approved\nDismiss it: pantech goals proposals reject %s", id, id)
					}
					return fmt.Errorf("proposal %s is %s and cannot be approved", id, p.State)
				}
				version = p.Version
				effect := effectText(p.MonthlyEffect) + " a month"
				if p.MonthlyEffect == nil {
					effect = "monthly effect hidden"
				}
				question = fmt.Sprintf("Approve %s (%s, %s risk)? It runs at once, as you.", proposalChange(p), effect, p.Risk)
			}
			if err := a.confirm(question); err != nil {
				return err
			}
			var p api.GoalProposal
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPost, Path: goalProposalPath(id) + "/approve", Body: map[string]int{"version": version}}, &p)
			if err != nil {
				return goalsError(err)
			}
			if p.State == "failed" {
				if a.out.JSON {
					a.out.RawJSON(res.Body)
				}
				return fmt.Errorf("approved %s, but its change was refused (%s)", id, output.Or(p.FailureCode))
			}
			switch {
			case a.out.JSON:
				a.out.RawJSON(res.Body)
			case a.out.Quiet:
				a.out.Line("%s", output.Clean(output.Or(p.OperationID)))
			default:
				a.out.Success("Approved %s: %s.", id, proposalChange(&p))
				if p.OperationID != nil {
					a.out.Next("Follow it", "pantech operations wait "+*p.OperationID)
				} else {
					a.out.Note("Its change is asked for again within a minute.")
				}
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&version, "version", 0, "the proposal's version as you read it (default: read it now)")
	cmd.Flags().StringVar(&goal, "goal", "", "the proposal's goal, by id or name, to read it from (default: every goal)")
	return cmd
}

func newGoalProposalsRejectCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "reject <proposal id>",
		Short: "Close a proposal without running it (advice is dismissed this way)",
		Long: `Close an open proposal without running it. The same change for the same
resource is not proposed again that week; a stop or a resize is proposed at
most once a week for a VM, whatever it does meanwhile, and other changes come
back sooner only when the resource itself changed.`,
		Example: `  pantech goals proposals reject gprop_123`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := checkProposalID(cmd, args[0]); err != nil {
				return err
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			var p api.GoalProposal
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPost, Path: goalProposalPath(args[0]) + "/reject", Body: struct{}{}}, &p)
			if err != nil {
				return goalsError(err)
			}
			switch {
			case a.out.JSON:
				a.out.RawJSON(res.Body)
			case a.out.Quiet:
				a.out.Line("%s", output.Clean(p.ID))
			default:
				a.out.Success("Rejected %s: %s.", p.ID, proposalChange(&p))
			}
			return nil
		},
	}
}
