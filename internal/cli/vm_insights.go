package cli

import (
	"net/url"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
	"github.com/Pantech-Dynamics/pantech-cli/internal/output"
)

func newVMSizingCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "sizing <vm>",
		Short: "Show what a VM costs, what it uses and whether its plan fits",
		Long: `Show what a VM costs a month and so far this billing period, how much of its
plan it uses, and whether the plan is the right size, too small or too big.
When another plan fits better, its price and how to get there are shown too.
Prices are before VAT.

It only reads: nothing about the VM changes. "Not enough data yet" means it
cannot be judged: it has run for less than a day, its memory is not measured
inside it, or there are no prices to compare right now. The line under it says
which. "Idle" means it has done almost nothing for a week: no plan is
suggested, and nothing is ever stopped for you. "Partner recommendation" marks
advice our sizing partner's recommendation produced or agreed with; the advice
only ever names Pantech plans.`,
		Example: `  pantech vm sizing web-1
  pantech instances sizing vm_123 --json
  pantech vm sizing web-1 -q       # only the verdict: right_size, too_small, too_big, not_enough_data or idle`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveVM(cmd, c, args[0])
			if err != nil {
				return err
			}
			var s api.InstanceSizing
			show, err := getOne(a, cmd, c, "/instances/"+url.PathEscape(id)+"/sizing", &s)
			if err != nil || !show {
				return err
			}
			if a.out.Quiet {
				a.out.Line("%s", output.Clean(s.Verdict))
				return nil
			}
			a.out.Print(sizingDetail(id, &s))
			return nil
		},
	}
}

func sizingDetail(id string, s *api.InstanceSizing) output.Detail {
	cost := []output.Pair{{"Plan", s.Plan.Name}}
	if p := s.MonthlyPrice; p != nil {
		cost = append(cost, output.Pair{"Price", money(p.AmountMinor, p.Currency) + "/month before VAT"})
	}
	if s.MonthToDate != nil {
		cost = append(cost, output.Pair{"This period so far", money(s.MonthToDate.AmountMinor, s.MonthToDate.Currency) + " before VAT"})
	}
	d := output.Detail{
		Title:    id,
		State:    verdictText(s.Verdict),
		Subtitle: s.Reason,
		Sections: [][]output.Pair{cost},
	}
	if s.PartnerRecommendation {
		d.Sections[0] = append(d.Sections[0], output.Pair{"Advice", "partner recommendation"})
	}
	if u := s.Usage; u.WindowDays > 0 {
		var use []output.Pair
		if v := averageText(u.CPUAvgPercent, u.CPUP95Percent); v != "" {
			use = append(use, output.Pair{"CPU", v})
		}
		if v := averageText(u.MemoryAvgPercent, u.MemoryP95Percent); v != "" {
			use = append(use, output.Pair{"Memory", v})
		}
		if u.DiskUsedPercent != nil {
			use = append(use, output.Pair{"Disk", percent1(u.DiskUsedPercent) + " full"})
		}
		if len(use) > 0 {
			use = append(use, output.Pair{"Measured", "over " + count(u.WindowDays, "day") + ", " + sourceText(s.Source)})
		}
		d.Sections = append(d.Sections, use)
	}
	if g := s.Suggestion; g != nil {
		d.Sections = append(d.Sections, []output.Pair{
			{"Better fit", g.Plan.Name},
			{"Its price", money(g.MonthlyPrice.AmountMinor, g.MonthlyPrice.Currency) + "/month before VAT" + differenceText(g.MonthlyDifference)},
			{"How", howText(g.How)},
		})
		d.Next = [][2]string{{"Read how", "https://docs.pantechdynamics.com/compute/right-size"}}
	}
	switch s.Verdict {
	case "too_small":
		d.Next = append(d.Next, [2]string{"See what uses it", "pantech vm activity " + id})
	case "idle":
		d.Next = append(d.Next, [2]string{"If you do not need it", "pantech vm stop " + id})
	}
	if s.AsOf != nil {
		d.Sections = append(d.Sections, []output.Pair{{"As of", output.When(s.AsOf)}})
	}
	return d
}

func newVMActivityCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "activity <vm>",
		Short: "Show what uses a VM right now: CPU, memory, disk, network and programs",
		Long: `Show what uses a VM right now: its CPU, memory, disk and network, and the
busiest programs of the last half hour by name, without their arguments. Start
here when a VM is slow; "pantech vm sizing" says whether its plan is simply too
small.`,
		Example: `  pantech vm activity web-1
  pantech instances activity vm_123 --json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveVM(cmd, c, args[0])
			if err != nil {
				return err
			}
			var act api.InstanceActivity
			show, err := getOne(a, cmd, c, "/instances/"+url.PathEscape(id)+"/activity", &act)
			if err != nil || !show {
				return err
			}
			if a.out.Quiet {
				for _, p := range act.Programs {
					a.out.Line("%s", output.Clean(p.Name))
				}
				return nil
			}
			now := []output.Pair{
				{"CPU", percent1(act.CPUPercent)}, {"Memory", percent1(act.MemoryPercent)}, {"Disk", percent1(act.DiskPercent)},
				{"Network in", rateText(act.NetworkInBPS)}, {"Network out", rateText(act.NetworkOutBPS)},
			}
			a.out.Print(output.Detail{
				Title:    id,
				Subtitle: "as of " + output.When(act.AsOf) + ", " + sourceText(act.Source),
				Sections: [][]output.Pair{now},
			})
			if len(act.Programs) == 0 {
				a.out.Note("\nNo programs reported for this VM.")
				return nil
			}
			rows := make([][]string, len(act.Programs))
			for i, p := range act.Programs {
				rows[i] = []string{p.Name, percent1(&p.CPUPercent), strconv.FormatFloat(p.MemoryMB, 'f', 0, 64) + " MB"}
			}
			a.out.Line("")
			a.out.Table([]string{"program", "cpu", "memory"}, rows)
			return nil
		},
	}
}

// verdictText is a sizing verdict in words; one this version does not know
// is shown as the API sent it.
func verdictText(v string) string {
	switch v {
	case "right_size":
		return "right size"
	case "too_small":
		return "too small"
	case "too_big":
		return "too big"
	case "not_enough_data":
		return "not enough data yet"
	case "idle":
		return "idle"
	}
	return v
}

func sourceText(s string) string {
	switch s {
	case "measured_in_vm":
		return "measured inside the VM"
	case "measured_by_platform":
		return "measured by the platform"
	}
	return s
}

func howText(how string) string {
	switch how {
	case "resize":
		return "resize this VM (it reboots, with about 90 seconds of downtime)"
	case "new_instance":
		return "create a new VM on that plan and move to it: a VM's disk cannot shrink"
	}
	return how
}

// differenceText says what a suggestion changes on the bill each month.
func differenceText(m api.Money) string {
	switch {
	case m.AmountMinor < 0:
		return ", " + money(-m.AmountMinor, m.Currency) + " less"
	case m.AmountMinor > 0:
		return ", " + money(m.AmountMinor, m.Currency) + " more"
	}
	return ", the same as now"
}

// averageText is "12.5% on average, 40% at the 95th percentile", or "" when
// neither was measured.
func averageText(avg, p95 *float64) string {
	switch {
	case avg != nil && p95 != nil:
		return percent1(avg) + " on average, " + percent1(p95) + " at the 95th percentile"
	case avg != nil:
		return percent1(avg) + " on average"
	case p95 != nil:
		return percent1(p95) + " at the 95th percentile"
	}
	return ""
}

// percent1 is a share to one decimal, or a dash when it was not measured.
func percent1(f *float64) string {
	if f == nil {
		return "—"
	}
	s, err := strconv.ParseFloat(strconv.FormatFloat(*f, 'f', 1, 64), 64)
	if err != nil {
		return "—"
	}
	return percent(s)
}

// rateText is a transfer rate, or a dash when it was not measured.
func rateText(bps *float64) string {
	if bps == nil {
		return "—"
	}
	return bytesText(int64(*bps)) + "/s"
}
