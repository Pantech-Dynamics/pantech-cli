package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
	"github.com/Pantech-Dynamics/pantech-cli/internal/output"
)

// mapKinds is the order the map's kinds are shown in, with their headings.
var mapKinds = []struct{ kind, heading string }{
	{"instance", "VMs"},
	{"volume", "Volumes"},
	{"database", "Databases"},
	{"kubernetes_cluster", "Kubernetes clusters"},
	{"load_balancer", "Load balancers"},
	{"function", "Functions"},
	{"bucket", "Buckets"},
	{"public_ip", "Public IPs"},
	{"network", "Networks"},
	{"subnet", "Subnets"},
}

func newMapCmd(a *app) *cobra.Command {
	var kind string
	cmd := &cobra.Command{
		Use:     "map",
		Aliases: []string{"resource-map"},
		Short:   "Show everything you run, what each costs this month and how it connects",
		Long: `Show everything your organization runs on one map: VMs, volumes, databases,
Kubernetes clusters, load balancers, functions, buckets, public IPs, networks
and subnets, grouped by kind, with what each has cost this calendar month so
far (before VAT), and the connections between them.

A connection is "configured" when it comes from the resources' own settings (a
volume attached to a VM, a VM in a subnet, a public IP on a load balancer), or
"measured" for traffic between two of your own VMs over the last 24 hours,
with the bytes sent each way. Traffic to or from anything else is never shown.

Each kind is on the map only where you may read it, and costs need billing
access. A kind that could not be read in time is left out and named in a
warning: run the command again for the rest. It only reads.`,
		Example: `  pantech map
  pantech map --kind instance
  pantech map --json           # the API's answer, with every edge
  pantech map -q               # every resource's id`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if kind != "" && mapHeading(kind) == "" {
				return fmt.Errorf("--kind %q is not a kind on the map: use one of %s", kind, strings.Join(mapKindNames(), ", "))
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			var m api.ResourceMap
			show, err := getOne(a, cmd, c, "/resource-map", &m)
			if err != nil || !show {
				return err
			}
			if a.out.Quiet {
				for _, n := range m.Nodes {
					if kind == "" || n.Kind == kind {
						a.out.Line("%s", output.Clean(n.ID))
					}
				}
				return nil
			}
			a.printMap(&m, kind)
			return nil
		},
	}
	cmd.Flags().StringVar(&kind, "kind", "", "show only this kind and its connections: "+strings.Join(mapKindNames(), ", "))
	return cmd
}

func mapKindNames() []string {
	names := make([]string, len(mapKinds))
	for i, k := range mapKinds {
		names[i] = k.kind
	}
	return names
}

func mapHeading(kind string) string {
	for _, k := range mapKinds {
		if k.kind == kind {
			return k.heading
		}
	}
	return ""
}

func (a *app) printMap(m *api.ResourceMap, only string) {
	byKind := map[string][]api.ResourceMapNode{}
	names := map[string]string{}
	for _, n := range m.Nodes {
		byKind[n.Kind] = append(byKind[n.Kind], n)
		names[n.ID] = n.Name
	}
	headings := mapKinds
	for k := range byKind {
		if mapHeading(k) == "" { // a kind this version does not know
			headings = append(headings, struct{ kind, heading string }{k, k})
		}
	}

	shown := map[string]bool{}
	totals := map[string]int64{}
	printed := 0
	for _, h := range headings {
		nodes := byKind[h.kind]
		if len(nodes) == 0 || (only != "" && h.kind != only) {
			continue
		}
		groupTotals := map[string]int64{}
		rows := make([][]string, len(nodes))
		for i, n := range nodes {
			shown[n.ID] = true
			cost := "—"
			if mc := n.MonthlyCost; mc != nil {
				cost = money(mc.AmountMinor, mc.Currency)
				groupTotals[mc.Currency] += mc.AmountMinor
				totals[mc.Currency] += mc.AmountMinor
			}
			rows[i] = []string{n.Name, a.out.Dim(n.ID), a.out.State(n.Status), output.Or(n.Zone), cost}
		}
		if printed > 0 {
			a.out.Line("")
		}
		heading := fmt.Sprintf("%s (%d)", h.heading, len(nodes))
		if t := totalsText(groupTotals); t != "" {
			heading += a.out.Dim("  " + t + " this month")
		}
		a.out.Line("%s", a.out.Bold(heading))
		a.out.Table([]string{"name", "id", "status", "zone", "this month"}, rows)
		printed++
	}
	if printed == 0 {
		if only != "" {
			a.out.Note("No %s on the map.", only)
		} else {
			a.out.Note("Nothing on the map yet.")
		}
	}

	var rows [][]string
	for _, e := range m.Edges {
		if only != "" && !shown[e.From] && !shown[e.To] {
			continue
		}
		rows = append(rows, []string{mapName(names, e.From), edgeText(e.Kind), mapName(names, e.To), e.HowKnown, trafficText(e)})
	}
	if len(rows) > 0 {
		sort.SliceStable(rows, func(i, j int) bool { return rows[i][1] < rows[j][1] })
		a.out.Line("")
		a.out.Line("%s", a.out.Bold(fmt.Sprintf("Connections (%d)", len(rows))))
		a.out.Table([]string{"from", "link", "to", "known", "last 24h"}, rows)
	}

	total := ""
	if t := totalsText(totals); t != "" {
		total = t + " this month so far, before VAT"
	}
	a.out.Summary(count(len(shown), "resource"), count(len(rows), "connection"), total)
	if len(m.Partial) > 0 {
		a.out.Warn("Not read in time, so missing from the map: %s. Run it again for the rest.", strings.Join(partialText(m.Partial), ", "))
	}
}

// mapName is a node's name, falling back to its id.
func mapName(names map[string]string, id string) string {
	if n := names[id]; n != "" {
		return n
	}
	return id
}

func edgeText(kind string) string {
	switch kind {
	case "attached_to":
		return "attached to"
	case "in_subnet":
		return "in subnet"
	case "in_network":
		return "in network"
	case "ip_of":
		return "IP of"
	case "targets":
		return "sends to"
	case "database_network":
		return "database in"
	case "traffic":
		return "traffic with"
	}
	return kind
}

// trafficText is the bytes each way on a measured edge: "1.0 MiB → · 2.0 KiB ←".
func trafficText(e api.ResourceMapEdge) string {
	if e.BytesFromTo == nil && e.BytesToFrom == nil {
		return "—"
	}
	var parts []string
	if e.BytesFromTo != nil {
		parts = append(parts, bytesText(*e.BytesFromTo)+" →")
	}
	if e.BytesToFrom != nil {
		parts = append(parts, bytesText(*e.BytesToFrom)+" ←")
	}
	return strings.Join(parts, " · ")
}

func partialText(kinds []string) []string {
	out := make([]string, len(kinds))
	for i, k := range kinds {
		if h := mapHeading(k); h != "" {
			out[i] = strings.ToLower(h[:1]) + h[1:]
			if k == "instance" {
				out[i] = "VMs"
			}
			continue
		}
		if k == "traffic" {
			out[i] = "traffic between VMs"
			continue
		}
		out[i] = k
	}
	return out
}

// totalsText is the sum of costs per currency: "NGN 12,000.00", or
// "NGN 12,000.00 + USD 3.00" when there is more than one.
func totalsText(totals map[string]int64) string {
	cur := make([]string, 0, len(totals))
	for c := range totals {
		cur = append(cur, c)
	}
	sort.Strings(cur)
	parts := make([]string, len(cur))
	for i, c := range cur {
		parts[i] = money(totals[c], c)
	}
	return strings.Join(parts, " + ")
}
