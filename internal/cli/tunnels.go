package cli

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
	"github.com/Pantech-Dynamics/pantech-cli/internal/output"
)

// Pantech Tunnel: a public HTTPS address for a service on your own machine.
// The CLI manages tunnels, their custom domains and the credentials the
// pantech-tunnel client signs in with; it does not run tunnels itself.

var tunnelKind = kind{prefix: "tun_", path: "/tunnels", noun: "tunnel", listCmd: "pantech tunnel list", noSearch: true}

var tunnelHints = map[string]string{
	"TUNNELS_NOT_ENABLED":               notEnabled("Pantech Tunnel"),
	"TUNNELS_UNAVAILABLE":               notEnabled("Pantech Tunnel"),
	"TUNNEL_LIMIT_REACHED":              "Delete a tunnel you no longer use (pantech tunnel list), or set up billing for more than the free one.",
	"TUNNEL_NAME_TAKEN":                 "That name is taken: choose another, or leave out --name for a random one.",
	"TUNNEL_NAME_BLOCKED":               "That name is reserved or looks like impersonation: choose another.",
	"TUNNEL_NAME_INVALID":               "A name is 3 to 40 lowercase letters, digits and dashes, starting with a letter and not ending with a dash.",
	"TUNNEL_DOMAIN_LIMIT_REACHED":       "Remove a custom domain you no longer use: pantech tunnel domains list <tunnel>",
	"TUNNEL_DOMAIN_TAKEN":               "That host name is verified on another tunnel, so this one cannot serve it. Remove it from the other tunnel first, or remove it here (pantech tunnel domains remove).",
	"TUNNEL_TAKEN_DOWN":                 "This tunnel was taken down: pantech tunnel get <tunnel> shows why.",
	"TUNNEL_DOMAIN_CERTIFICATE_INVALID": "Give an issued certificate that covers the host name: pantech certificates list",
	"TUNNEL_DOMAIN_INVALID":             "Give a host name of your own, such as app.example.com.",
	"TUNNEL_DOMAIN_NOT_VERIFIED":        "The DNS records were not found yet. Check them with: pantech tunnel domains list <tunnel>. DNS changes can take a while to spread.",
	"TUNNEL_CREDENTIAL_LIMIT_REACHED":   "Revoke a credential you no longer use: pantech tunnel credentials list",
	"TUNNEL_CREDENTIAL_REPLAYED":        "This request was already answered once and its secret is never sent again. Run pantech tunnel credentials list, revoke the credential that was never received, and create a new one.",
}

var tunnelNameRE = regexp.MustCompile(`^[a-z][a-z0-9-]{1,38}[a-z0-9]$`)

func tunnelPath(id string) string { return "/tunnels/" + url.PathEscape(id) }

func resolveTunnel(cmd *cobra.Command, c *api.Client, ref string) (string, error) {
	id, err := resolve(cmd, c, tunnelKind, ref, func(t api.Tunnel) (string, string) { return t.ID, t.Name })
	return id, withHint(err, tunnelHints)
}

func newTunnelCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "tunnel",
		Aliases: []string{"tunnels"},
		Short:   "Give a service on your own machine a public HTTPS address",
		Long: `Pantech Tunnel gives a service running on your own machine (a laptop, a server
behind NAT, a Raspberry Pi) a public HTTPS address, <name>.<tunnel domain>,
without opening a port on your router or firewall. The small pantech-tunnel
client on your machine connects out to Pantech's edges and serves your local
port through them; TLS certificates are handled for you.

How it works, step by step:
  1. pantech tunnel create --name my-app          reserve the address
  2. pantech tunnel credentials create laptop --code
                                                  a one-time login code for the client
  3. install pantech-tunnel and log in            pantech tunnel run my-app prints how
  4. pantech-tunnel http 3000 --name my-app       serve localhost:3000 on the address

Anyone who knows the address can reach your service, so expose only what you
mean to share and keep your service's own login on. New organizations' tunnels
show visitors a short warning page first, to protect them from phishing.
Your first tunnel is free; others need billing set up and are billed per hour
while they exist, and data beyond the free allowance is billed per GB
("pantech tunnel summary" shows this month's use). Pantech Tunnel is enabled
per organization.`,
	}
	cmd.AddCommand(
		newTunnelListCmd(a), newTunnelGetCmd(a), newTunnelCreateCmd(a), newTunnelUpdateCmd(a), newTunnelDeleteCmd(a),
		newTunnelSummaryCmd(a), newTunnelRunCmd(a), newTunnelDomainsCmd(a), newTunnelCredentialsCmd(a),
	)
	return cmd
}

func newTunnelListCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List your tunnels",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			tunnels, raw, err := listItems[api.Tunnel](cmd, c, "/tunnels", nil)
			if err != nil {
				return withHint(err, tunnelHints)
			}
			if printList(a, tunnels, raw, func(t api.Tunnel) string { return t.ID }, "No tunnels yet.", "pantech tunnel create --name my-app") {
				return nil
			}
			rows := make([][]string, len(tunnels))
			for i, t := range tunnels {
				rows[i] = []string{t.Name, t.URL, a.out.State(t.Status), fmt.Sprint(len(t.Connections)), bytesText(t.TrafficThisMonth.BytesIn + t.TrafficThisMonth.BytesOut), output.Ago(t.LastSeenAt), a.out.Dim(t.ID)}
			}
			a.out.Table([]string{"name", "url", "status", "clients", "data this month", "last seen", "id"}, rows)
			a.out.Summary(count(len(tunnels), "tunnel"))
			return nil
		},
	}
}

func tunnelDetail(out *output.Printer, t *api.Tunnel) output.Detail {
	conns := make([]output.Pair, 0, len(t.Connections))
	for _, cn := range t.Connections {
		client := strings.TrimSpace(output.Or(cn.ClientVersion) + " " + output.Or(cn.OS) + "/" + output.Or(cn.Arch))
		conns = append(conns, output.Pair{"Client", client + out.Dim(" from "+output.Or(cn.ClientAddress)+" via "+cn.Edge+", "+output.Ago(cn.ConnectedAt))})
	}
	if len(conns) == 0 {
		conns = append(conns, output.Pair{"Clients", "none connected"})
	}
	domains := make([]string, 0, len(t.CustomDomains))
	for _, d := range t.CustomDomains {
		s := d.Hostname + " (" + d.Status
		if d.Serving {
			s += ", serving"
		}
		domains = append(domains, s+")")
	}
	tr := t.TrafficThisMonth
	d := output.Detail{
		Title:    t.Name,
		State:    out.State(t.Status),
		Subtitle: t.ID,
		Sections: [][]output.Pair{
			{{"URL", t.URL}, {"Description", orDash(t.Description)}, {"Custom domains", joinOr(domains, "none")}},
			conns,
			{{"This month", fmt.Sprintf("%s in, %s out, %d requests", bytesText(tr.BytesIn), bytesText(tr.BytesOut), tr.Requests)}, {"Last seen", output.Ago(t.LastSeenAt)}, {"Created", output.When(t.CreatedAt)}},
		},
	}
	if t.TakedownReason != nil && *t.TakedownReason != "" {
		d.Sections = append(d.Sections, []output.Pair{{"Taken down", *t.TakedownReason}})
	}
	if t.RunCommand != "" && t.Status != "taken_down" {
		d.Next = [][2]string{{"Serve it", t.RunCommand}}
	}
	return d
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

func newTunnelGetCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:     "get <tunnel>",
		Aliases: []string{"show"},
		Short:   "Show a tunnel, its connected clients and this month's traffic, by id or name",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveTunnel(cmd, c, args[0])
			if err != nil {
				return err
			}
			var t api.Tunnel
			if ok, err := getOne(a, cmd, c, tunnelPath(id), &t); !ok {
				return withHint(err, tunnelHints)
			}
			a.out.Print(tunnelDetail(a.out, &t))
			return nil
		},
	}
}

func newTunnelCreateCmd(a *app) *cobra.Command {
	var name, description string
	cmd := &cobra.Command{
		Use:   "create [--name NAME] [--description TEXT]",
		Short: "Reserve a tunnel address, <name>.<tunnel domain>",
		Long: `Reserve a tunnel address, <name>.<tunnel domain>, unique across Pantech.
--name is 3 to 40 lowercase letters, digits and dashes, starting with a letter
and not ending with a dash; left out, a random name is picked. Names that look
like impersonation or phishing are refused, and a deleted name stays reserved
to your organization for 7 days.

Your first tunnel is free. Another one needs billing set up and is billed per
hour while it exists, so this asks first when it would be billed (--yes to
skip). Then serve it from your machine: "pantech tunnel run <name>" prints how.`,
		Example: `  pantech tunnel create --name my-app --description "demo for the client"
  pantech tunnel create`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if name != "" && !tunnelNameRE.MatchString(name) {
				return &usageError{errors.New(tunnelHints["TUNNEL_NAME_INVALID"]), cmd}
			}
			if len(description) > 255 {
				return &usageError{errors.New("--description is at most 255 characters"), cmd}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			var s api.TunnelSummary
			if _, err := api.Get(ctx(cmd), c, "/tunnel-summary", &s); err == nil && s.Tunnels >= s.FreeTunnels {
				q := "Create another tunnel? It is billed per hour while it exists"
				if s.Prices != nil {
					q += fmt.Sprintf(" (about %s a month)", money(s.Prices.ExtraTunnelMonthlyMinor, s.Prices.Currency))
				}
				if err := a.confirm(q + "."); err != nil {
					return err
				}
			}
			body := map[string]any{}
			if name != "" {
				body["name"] = name
			}
			if description != "" {
				body["description"] = description
			}
			var t api.Tunnel
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPost, Path: "/tunnels", Body: body}, &t)
			if err != nil {
				return withHint(api.AsFlags(err, map[string]string{"name": "--name", "description": "--description"}), tunnelHints)
			}
			switch {
			case a.out.JSON:
				a.out.RawJSON(res.Body)
			case a.out.Quiet:
				a.out.Line("%s", t.ID)
			default:
				a.out.Success("Reserved %s", t.URL)
				a.out.Next("Serve it", "pantech tunnel run "+t.Name)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "3 to 40 lowercase letters, digits and dashes (default: a random name)")
	cmd.Flags().StringVar(&description, "description", "", "what it is for, at most 255 characters")
	return cmd
}

func newTunnelUpdateCmd(a *app) *cobra.Command {
	var description string
	cmd := &cobra.Command{
		Use:   "update <tunnel> --description TEXT",
		Short: "Change a tunnel's description",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !cmd.Flags().Changed("description") {
				return &usageError{errors.New("pass --description (\"\" clears it)"), cmd}
			}
			if len(description) > 255 {
				return &usageError{errors.New("--description is at most 255 characters"), cmd}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveTunnel(cmd, c, args[0])
			if err != nil {
				return err
			}
			var t api.Tunnel
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPatch, Path: tunnelPath(id), Body: map[string]any{"description": description}}, &t)
			if err != nil {
				return withHint(err, tunnelHints)
			}
			switch {
			case a.out.JSON:
				a.out.RawJSON(res.Body)
			case a.out.Quiet:
				a.out.Line("%s", t.ID)
			default:
				a.out.Success("Updated %s.", a.out.Bold(t.Name))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&description, "description", "", "the new description, at most 255 characters")
	return cmd
}

func newTunnelDeleteCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:     "delete <tunnel>",
		Aliases: []string{"rm"},
		Short:   "Delete a tunnel, by id or name",
		Long: `Delete a tunnel. Its address stops answering at once and connected clients
are disconnected; its custom domains are removed. The name stays reserved to
your organization for 7 days. It asks first (--yes to skip).`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveTunnel(cmd, c, args[0])
			if err != nil {
				return err
			}
			if err := a.confirm(fmt.Sprintf("Delete tunnel %s (%s)? Its address stops answering at once.", args[0], id)); err != nil {
				return err
			}
			if _, err := c.Do(ctx(cmd), api.Request{Method: http.MethodDelete, Path: tunnelPath(id)}, nil); err != nil {
				return withHint(err, tunnelHints)
			}
			a.out.Success("Deleted tunnel %s.", args[0])
			return nil
		},
	}
}

func newTunnelSummaryCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "summary",
		Short: "Show this month's tunnel use against the free allowance, and where to get the client",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			var s api.TunnelSummary
			if ok, err := getOne(a, cmd, c, "/tunnel-summary", &s); !ok {
				return withHint(err, tunnelHints)
			}
			prices := "not priced yet"
			if s.Prices != nil {
				prices = fmt.Sprintf("%s a month per extra tunnel, %s per GB beyond the free data", money(s.Prices.ExtraTunnelMonthlyMinor, s.Prices.Currency), microsMoney(s.Prices.DataPerGBMicros, s.Prices.Currency))
			}
			d := output.Detail{
				Title: "Pantech Tunnel",
				Sections: [][]output.Pair{
					{{"Domain", s.Domain}, {"Client download", output.Or(s.ClientDownloadURL)}},
					{{"Tunnels", fmt.Sprintf("%d of %d (%d free, %d billed)", s.Tunnels, s.MaxTunnels, s.FreeTunnels, s.BillableTunnels)},
						{"Data this month", fmt.Sprintf("%s (%s free, %s billed)", bytesText(s.DataBytes), bytesText(s.FreeDataBytes), bytesText(s.BillableDataBytes))},
						{"Period", output.When(s.PeriodStart) + " to " + output.When(s.PeriodEnd)}},
					{{"Prices", prices}},
				},
			}
			if s.DataCapped {
				d.Sections = append(d.Sections, []output.Pair{{"Data cap", "billing is not set up, so tunnels stop at the free data"}})
			}
			if s.Interstitial {
				d.Sections = append(d.Sections, []output.Pair{{"Warning page", "browsers see a short warning page before your tunnels' sites"}})
			}
			a.out.Print(d)
			return nil
		},
	}
}

// microsMoney is an amount in millionths of the minor unit.
func microsMoney(micros int64, currency string) string {
	return money((micros+500_000)/1_000_000, currency)
}

func newTunnelRunCmd(a *app) *cobra.Command {
	var port int
	cmd := &cobra.Command{
		Use:   "run [<tunnel>] [--port PORT]",
		Short: "Print how to install the pantech-tunnel client and serve a tunnel from this machine",
		Long: `Print the commands that serve a tunnel from this machine. Tunnels are run by
the separate pantech-tunnel client, a single program you install once; this
command does not run it for you, it tells you exactly what to run:

  1. download and install pantech-tunnel (the link is printed)
  2. log the client in once, with a credential from
     "pantech tunnel credentials create <name> --code"
  3. serve your local port on the tunnel's address

Keep the client running for as long as the address should answer.`,
		Example: `  pantech tunnel run my-app --port 3000`,
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if port < 0 || port > 65535 {
				return &usageError{errors.New("--port is 1 to 65535"), cmd}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			var s api.TunnelSummary
			if _, err := api.Get(ctx(cmd), c, "/tunnel-summary", &s); err != nil {
				return withHint(err, tunnelHints)
			}
			run := "pantech-tunnel http <port> --name <tunnel>"
			if len(args) == 1 {
				id, err := resolveTunnel(cmd, c, args[0])
				if err != nil {
					return err
				}
				var t api.Tunnel
				if _, err := api.Get(ctx(cmd), c, tunnelPath(id), &t); err != nil {
					return withHint(err, tunnelHints)
				}
				if t.Status == "taken_down" {
					return fmt.Errorf("tunnel %s was taken down: %s", t.Name, output.Or(t.TakedownReason))
				}
				run = t.RunCommand
				if run == "" {
					run = "pantech-tunnel http <port> --name " + t.Name
				}
			}
			if port > 0 {
				run = strings.Replace(run, "<port>", fmt.Sprint(port), 1)
			}
			if a.out.JSON {
				a.out.Value(map[string]any{"client_download_url": s.ClientDownloadURL, "login_command": "pantech-tunnel login --code <code>", "run_command": run})
				return nil
			}
			a.out.Line("1. Install the client: %s", output.Or(s.ClientDownloadURL))
			a.out.Line("2. Log it in once:     pantech-tunnel login --code <code>")
			a.out.Line("   (get a code with:   pantech tunnel credentials create <this machine> --code)")
			a.out.Line("3. Serve the tunnel:   %s", run)
			return nil
		},
	}
	cmd.Flags().IntVar(&port, "port", 0, "the local port to serve, put into the printed command")
	return cmd
}

// --- custom domains ---

func tunnelDomainsPath(tunnelID string) string { return tunnelPath(tunnelID) + "/domains" }

func resolveTunnelDomain(cmd *cobra.Command, c *api.Client, tunnelID, ref string) (string, error) {
	if strings.HasPrefix(ref, "tud_") {
		return ref, nil
	}
	domains, err := api.ListAll[api.TunnelDomain](ctx(cmd), c, tunnelDomainsPath(tunnelID), nil)
	if err != nil {
		return "", withHint(err, tunnelHints)
	}
	for _, d := range domains {
		if strings.EqualFold(d.Hostname, ref) {
			return d.ID, nil
		}
	}
	return "", fmt.Errorf("the tunnel has no custom domain %q\nSee: pantech tunnel domains list <tunnel>", ref)
}

func (a *app) printTunnelDomain(d *api.TunnelDomain, raw []byte) {
	switch {
	case a.out.JSON:
		a.out.RawJSON(raw)
	case a.out.Quiet:
		a.out.Line("%s", d.ID)
	default:
		a.out.Print(tunnelDomainDetail(a.out, d))
	}
}

func tunnelDomainDetail(out *output.Printer, d *api.TunnelDomain) output.Detail {
	records := make([]output.Pair, 0, len(d.Records))
	for _, r := range d.Records {
		found := out.Dim(" (not found yet)")
		if r.Found {
			found = out.Dim(" (found)")
		}
		records = append(records, output.Pair{r.Type, r.Name + " → " + r.Value + found})
	}
	serving := "no"
	switch {
	case d.Serving:
		serving = "yes"
	case d.Status == "verified" && (d.CertificateID == nil || *d.CertificateID == ""):
		serving = "no: attach a certificate (pantech tunnel domains attach-certificate)"
	case d.Status != "verified":
		serving = "no: add the DNS records below, then pantech tunnel domains verify"
	}
	det := output.Detail{
		Title:    d.Hostname,
		State:    out.State(d.Status),
		Subtitle: d.ID,
		Sections: [][]output.Pair{
			{{"Serving", serving}, {"Certificate", output.Or(d.CertificateID)}, {"Verified", output.When(d.VerifiedAt)}},
			records,
		},
	}
	if d.Status == "pending_verification" {
		det.Sections[0] = append(det.Sections[0], output.Pair{"Verify by", output.When(d.VerificationDeadlineAt)})
	}
	return det
}

func newTunnelDomainsCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "domains",
		Short: "Serve a tunnel on host names of your own",
		Long: `Serve a tunnel on a host name of your own, such as app.example.com.

  1. pantech tunnel domains add my-app app.example.com
     prints two DNS records: a CNAME that sends visitors to the tunnel, and a
     TXT record that proves the domain is yours. Add both at your DNS host.
  2. pantech tunnel domains verify my-app app.example.com
     checks now (Pantech also checks every 5 minutes, for up to 72 hours).
  3. pantech tunnel domains attach-certificate my-app app.example.com --certificate cert_…
     an issued certificate covering the host name (pantech certificates
     request). The domain is served once it is verified and has a certificate.`,
	}
	list := &cobra.Command{
		Use:     "list <tunnel>",
		Aliases: []string{"ls"},
		Short:   "List a tunnel's custom domains and their DNS records",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveTunnel(cmd, c, args[0])
			if err != nil {
				return err
			}
			domains, raw, err := listItems[api.TunnelDomain](cmd, c, tunnelDomainsPath(id), nil)
			if err != nil {
				return withHint(err, tunnelHints)
			}
			if printList(a, domains, raw, func(d api.TunnelDomain) string { return d.ID }, "No custom domains.", "pantech tunnel domains add "+args[0]+" app.example.com") {
				return nil
			}
			for i := range domains {
				if i > 0 {
					a.out.Line("")
				}
				a.out.Print(tunnelDomainDetail(a.out, &domains[i]))
			}
			return nil
		},
	}
	var certificate string
	add := &cobra.Command{
		Use:     "add <tunnel> <hostname> [--certificate CERT]",
		Short:   "Add a custom domain to a tunnel and print the DNS records to create",
		Example: "  pantech tunnel domains add my-app app.example.com --certificate cert_01JD…",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args[1]) > 253 || !strings.Contains(args[1], ".") {
				return &usageError{errors.New("give a host name of your own, such as app.example.com"), cmd}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveTunnel(cmd, c, args[0])
			if err != nil {
				return err
			}
			body := map[string]any{"hostname": strings.ToLower(args[1])}
			if certificate != "" {
				body["certificate_id"] = certificate
			}
			var d api.TunnelDomain
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPost, Path: tunnelDomainsPath(id), Body: body}, &d)
			if err != nil {
				return withHint(api.AsFlags(err, map[string]string{"hostname": "<hostname>", "certificate_id": "--certificate"}), tunnelHints)
			}
			if !a.out.JSON && !a.out.Quiet {
				a.out.Note("Create these DNS records at your DNS host, then run: pantech tunnel domains verify %s %s", args[0], d.Hostname)
			}
			a.printTunnelDomain(&d, res.Body)
			return nil
		},
	}
	add.Flags().StringVar(&certificate, "certificate", "", "an issued certificate covering the host name, cert_…")

	setCert := func(use, short string, detach bool) *cobra.Command {
		var cert string
		c := &cobra.Command{
			Use:   use,
			Short: short,
			Args:  cobra.ExactArgs(2),
			RunE: func(cmd *cobra.Command, args []string) error {
				if !detach && cert == "" {
					return &usageError{errors.New("--certificate is required: an issued certificate covering the host name (pantech certificates list)"), cmd}
				}
				client, err := a.client()
				if err != nil {
					return err
				}
				id, err := resolveTunnel(cmd, client, args[0])
				if err != nil {
					return err
				}
				did, err := resolveTunnelDomain(cmd, client, id, args[1])
				if err != nil {
					return err
				}
				var value any = cert
				if detach {
					if err := a.confirm(fmt.Sprintf("Detach the certificate from %s? The domain stops being served until another is attached.", args[1])); err != nil {
						return err
					}
					value = nil
				}
				var d api.TunnelDomain
				res, err := client.Do(ctx(cmd), api.Request{Method: http.MethodPatch, Path: tunnelDomainsPath(id) + "/" + url.PathEscape(did), Body: map[string]any{"certificate_id": value}}, &d)
				if err != nil {
					return withHint(api.AsFlags(err, map[string]string{"certificate_id": "--certificate"}), tunnelHints)
				}
				a.printTunnelDomain(&d, res.Body)
				return nil
			},
		}
		if !detach {
			c.Flags().StringVar(&cert, "certificate", "", "an issued certificate covering the host name, cert_… (required)")
		}
		return c
	}
	verify := &cobra.Command{
		Use:   "verify <tunnel> <domain>",
		Short: "Look a custom domain's DNS records up now",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveTunnel(cmd, c, args[0])
			if err != nil {
				return err
			}
			did, err := resolveTunnelDomain(cmd, c, id, args[1])
			if err != nil {
				return err
			}
			var d api.TunnelDomain
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPost, Path: tunnelDomainsPath(id) + "/" + url.PathEscape(did) + "/verify"}, &d)
			if err != nil {
				return withHint(err, tunnelHints)
			}
			a.printTunnelDomain(&d, res.Body)
			return nil
		},
	}
	remove := &cobra.Command{
		Use:     "remove <tunnel> <domain>",
		Aliases: []string{"rm"},
		Short:   "Stop serving a tunnel on a custom domain",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveTunnel(cmd, c, args[0])
			if err != nil {
				return err
			}
			did, err := resolveTunnelDomain(cmd, c, id, args[1])
			if err != nil {
				return err
			}
			if err := a.confirm(fmt.Sprintf("Remove %s from tunnel %s? It stops being served at once.", args[1], args[0])); err != nil {
				return err
			}
			if _, err := c.Do(ctx(cmd), api.Request{Method: http.MethodDelete, Path: tunnelDomainsPath(id) + "/" + url.PathEscape(did)}, nil); err != nil {
				return withHint(err, tunnelHints)
			}
			a.out.Success("Removed %s.", args[1])
			return nil
		},
	}
	cmd.AddCommand(list, add,
		setCert("attach-certificate <tunnel> <domain> --certificate CERT", "Serve a custom domain with an issued certificate", false),
		setCert("detach-certificate <tunnel> <domain>", "Take a custom domain's certificate off (it stops being served)", true),
		verify, remove)
	return cmd
}

// --- credentials ---

func resolveTunnelCredential(cmd *cobra.Command, c *api.Client, ref string) (string, error) {
	id, err := resolve(cmd, c, kind{prefix: "tuc_", path: "/tunnel-credentials", noun: "tunnel credential", listCmd: "pantech tunnel credentials list", noSearch: true},
		ref, func(t api.TunnelCredential) (string, string) { return t.ID, t.Name })
	return id, withHint(err, tunnelHints)
}

func newTunnelCredentialsCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "credentials",
		Aliases: []string{"credential", "creds"},
		Short:   "Manage what the pantech-tunnel client signs in with",
		Long: `A tunnel credential is what the pantech-tunnel client signs in with. It
reaches every tunnel of your organization and nothing else in your account.
Make one per machine, so you can revoke a lost laptop without touching the
others.

--code (recommended) gives a one-time login code, valid 15 minutes, that you
type on the machine: "pantech-tunnel login --code <code>". The long-lived
secret then never passes through your clipboard or chat. Without --code you get
the secret itself (ptc_…), for CI and servers. Either is shown once, alone on
stdout, and never again.`,
	}
	list := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List tunnel credentials",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			creds, raw, err := listItems[api.TunnelCredential](cmd, c, "/tunnel-credentials", nil)
			if err != nil {
				return withHint(err, tunnelHints)
			}
			if printList(a, creds, raw, func(t api.TunnelCredential) string { return t.ID }, "No tunnel credentials yet.", "pantech tunnel credentials create laptop --code") {
				return nil
			}
			rows := make([][]string, len(creds))
			for i, t := range creds {
				rows[i] = []string{t.Name, a.out.State(t.Status), output.Ago(t.LastUsedAt), output.Ago(t.CreatedAt), a.out.Dim(t.ID)}
			}
			a.out.Table([]string{"name", "status", "last used", "created", "id"}, rows)
			return nil
		},
	}
	var code bool
	create := &cobra.Command{
		Use:   "create <name> [--code]",
		Short: "Make a credential for one machine: a one-time login code (--code) or a secret",
		Example: `  pantech tunnel credentials create laptop --code
  (umask 077; pantech tunnel credentials create ci-runner > ptc.txt)   # a file only you can read
  pantech-tunnel login --credential - < ptc.txt && rm ptc.txt`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args[0]) == 0 || len(args[0]) > 64 {
				return &usageError{errors.New("the name is 1 to 64 characters"), cmd}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			// Sent once: the API never answers a retry with the secret.
			var created api.CreatedTunnelCredential
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPost, Path: "/tunnel-credentials", Body: map[string]any{"name": args[0], "enrollment": code}, NoRetry: true}, &created)
			if err != nil {
				return withHint(api.AsFlags(err, map[string]string{"name": "<name>"}), tunnelHints)
			}
			if a.out.JSON {
				a.out.RawJSON(res.Body)
				return nil
			}
			switch {
			case created.EnrollmentCode != nil && *created.EnrollmentCode != "":
				a.out.Note("One-time login code for %s, valid 15 minutes, shown once:", created.Name)
				a.out.Line("%s", *created.EnrollmentCode)
				login := created.LoginCommand
				if login == "" {
					login = "pantech-tunnel login --code <code>"
				}
				a.out.Next("On that machine", login)
			case created.Secret != nil && *created.Secret != "":
				a.out.Note("Tunnel credential secret for %s, shown once and never again. Store it as a secret now:", created.Name)
				a.out.Line("%s", *created.Secret)
				a.out.Next("On that machine, with it in PANTECH_TUNNEL_CREDENTIAL", secretLoginCommand(created))
			default:
				return fmt.Errorf("the credential %s was created but its secret was not returned: revoke it (pantech tunnel credentials revoke %s) and create another", created.ID, created.ID)
			}
			return nil
		},
	}
	create.Flags().BoolVar(&code, "code", false, "a one-time login code, valid 15 minutes, instead of the secret (recommended for your own machines)")
	revoke := &cobra.Command{
		Use:   "revoke <credential>",
		Short: "Revoke a tunnel credential: clients using it are disconnected",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveTunnelCredential(cmd, c, args[0])
			if err != nil {
				return err
			}
			if err := a.confirm(fmt.Sprintf("Revoke tunnel credential %s (%s)? Clients signed in with it are disconnected.", args[0], id)); err != nil {
				return err
			}
			if _, err := c.Do(ctx(cmd), api.Request{Method: http.MethodDelete, Path: "/tunnel-credentials/" + url.PathEscape(id)}, nil); err != nil {
				return withHint(err, tunnelHints)
			}
			a.out.Success("Revoked %s.", args[0])
			return nil
		},
	}
	cmd.AddCommand(list, create, revoke)
	return cmd
}

// tunnelSecretLoginCommand logs in with a credential read from
// PANTECH_TUNNEL_CREDENTIAL through a pipe: printf is a shell builtin, so the
// secret never appears in argv (shell history, the process list).
const tunnelSecretLoginCommand = `printf '%s' "$PANTECH_TUNNEL_CREDENTIAL" | pantech-tunnel login --credential -`

// secretLoginCommand is the API's login command for a secret credential,
// unless it carries the secret itself (an older API did): a secret is never
// printed inside a command.
func secretLoginCommand(created api.CreatedTunnelCredential) string {
	login := created.LoginCommand
	if login == "" || strings.Contains(login, "ptc_") || (created.Secret != nil && strings.Contains(login, *created.Secret)) {
		return tunnelSecretLoginCommand
	}
	return login
}
