package cli

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
	"github.com/Pantech-Dynamics/pantech-cli/internal/output"
)

func newVMAccessCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "access <vm>",
		Short: "Show who connected to a VM's SSH and RDP ports in the last 7 days",
		Long: `Show the addresses that connected to a VM's SSH (port 22) and RDP (port 3389)
ports over the last seven days: one row per address and port, the most
frequent first (at most 200), with the country and network of each address
when they are known. Recorded from connection metadata on the host (addresses,
ports and counts), never what a connection carried.

An address you do not recognise is worth a look: restrict the port to your own
addresses with a security group or firewall rule.`,
		Example: `  pantech vm access web-1
  pantech instances access vm_123 --json`,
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
			var acc api.InstanceAccess
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodGet, Path: "/instances/" + url.PathEscape(id) + "/access"}, &acc)
			if err != nil {
				return err
			}
			switch {
			case a.out.JSON:
				a.out.RawJSON(res.Body)
				return nil
			case a.out.Quiet:
				for _, s := range acc.Sources {
					a.out.Line("%s", output.Clean(s.IP))
				}
				return nil
			case !acc.Available:
				a.out.Note("Access records are not collected for %s's host yet.", id)
				return nil
			case len(acc.Sources) == 0:
				a.out.Note("No SSH or RDP connections to %s recorded in the last %s.", id, count(acc.WindowDays, "day"))
				return nil
			}
			rows := make([][]string, len(acc.Sources))
			addresses := map[string]bool{}
			for i, s := range acc.Sources {
				rows[i] = []string{s.IP, s.Service, strconv.Itoa(s.Port), strconv.Itoa(s.Count), output.Or(s.Country), output.Or(s.Network), output.Ago(&s.FirstSeen), output.Ago(&s.LastSeen)}
				addresses[s.IP] = true
			}
			a.out.Table([]string{"address", "service", "port", "connections", "country", "network", "first seen", "last seen"}, rows)
			n := strconv.Itoa(len(addresses)) + " addresses"
			if len(addresses) == 1 {
				n = "1 address"
			}
			a.out.Summary(n, "last "+count(acc.WindowDays, "day"))
			return nil
		},
	}
}
