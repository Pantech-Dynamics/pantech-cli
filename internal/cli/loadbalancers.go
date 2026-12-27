package cli

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
	"github.com/Pantech-Dynamics/pantech-cli/internal/output"
)

var loadBalancerKind = kind{prefix: "lb_", path: "/load-balancers", noun: "load balancer", listCmd: "pantech load-balancers list", noSearch: true}

func resolveLoadBalancer(cmd *cobra.Command, c *api.Client, ref string) (string, error) {
	return resolve(cmd, c, loadBalancerKind, ref, func(l api.LoadBalancer) (string, string) { return l.ID, l.Name })
}

// resolveVMs resolves VMs given by id or name, in order.
func resolveVMs(cmd *cobra.Command, c *api.Client, refs []string) ([]string, error) {
	ids := make([]string, 0, len(refs))
	for _, ref := range refs {
		id, err := resolveVM(cmd, c, ref)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func checkLBKind(kind string) error {
	switch kind {
	case "", "vpc_native", "appliance":
		return nil
	}
	return fmt.Errorf("--kind %q: use vpc_native or appliance", kind)
}

func checkAlgorithm(algorithm string) error {
	switch algorithm {
	case "", "roundrobin", "leastconn", "source":
		return nil
	}
	return fmt.Errorf("--algorithm %q: use roundrobin, leastconn or source", algorithm)
}

func checkTLSPolicy(policy string) error {
	switch policy {
	case "", "modern", "tls13":
		return nil
	}
	return fmt.Errorf("--tls-policy %q: use modern or tls13", policy)
}

// tlsFlags are the HTTPS settings create and update share.
type tlsFlags struct {
	certificate, policy string
	redirect            bool
}

func addTLSFlags(cmd *cobra.Command, t *tlsFlags) {
	f := cmd.Flags()
	f.StringVar(&t.certificate, "certificate", "", "https: the issued certificate to serve (cert_…, from pantech certificates)")
	f.StringVar(&t.policy, "tls-policy", "", "https: modern (TLS 1.2 and 1.3, the default) or tls13 (TLS 1.3 only)")
	f.BoolVar(&t.redirect, "redirect-http", false, "https: also answer port 80, redirecting to HTTPS (--redirect-http=false to stop)")
}

// apply adds the TLS flags that were given to body.
func (t *tlsFlags) apply(cmd *cobra.Command, body map[string]any) bool {
	fl, set := cmd.Flags(), false
	if fl.Changed("certificate") {
		body["certificate_id"], set = t.certificate, true
	}
	if fl.Changed("tls-policy") {
		body["tls_policy"], set = t.policy, true
	}
	if fl.Changed("redirect-http") {
		body["redirect_http"], set = t.redirect, true
	}
	return set
}

// lbError adds what to do to the API's HTTPS load balancer errors.
func lbError(err error) error {
	switch {
	case api.HasFieldCode(err, "protocol", "LOAD_BALANCER_TLS_NOT_SUPPORTED"):
		return fmt.Errorf("%w\nhttps is offered on appliance load balancers (a standard zone, --zone); a vpc_native one passes TLS through as tcp", err)
	case api.HasFieldCode(err, "certificate_id", "CERTIFICATE_NOT_USABLE"):
		return fmt.Errorf("%w\nWait until it is issued: pantech certificates get <certificate>", err)
	}
	return err
}

func newLoadBalancersCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "load-balancers",
		Aliases: []string{"load-balancer", "lb"},
		Short:   "Spread a TCP port across several VMs",
		Long: `Spread one TCP port across several VMs. There are two kinds:

  vpc_native  In a VPC zone: one port of a load_balancer public IP, spread
              across VMs in one subnet of that address's network. One public
              IP can carry several load balancers, one per public port.
              Reserve the address first with "pantech public-ips create
              --network <network> --purpose load_balancer". No extra fee.
  appliance   In a standard zone: a managed load balancer VM with its own
              public address, spread across your VMs in that zone. It is
              billed as the VM it runs on.

"pantech load-balancers create" picks the kind from the flags: --subnet means
vpc_native, --zone without --subnet means appliance.

An appliance load balancer can also end HTTPS: --protocol https with
--certificate, an issued certificate from "pantech certificates", which is
renewed on it by itself. It then speaks plain HTTP to your VMs.

An https appliance load balancer can also protect your VMs: a web application
firewall, rate limits, IP lists, country rules and trusted proxies. See
"pantech load-balancers security --help".`,
	}
	cmd.AddCommand(
		newLoadBalancersListCmd(a),
		newLoadBalancersGetCmd(a),
		newLoadBalancersCreateCmd(a),
		newLoadBalancersUpdateCmd(a),
		newLBSecurityCmd(a),
		newLBWAFEventsCmd(a),
		deleteCmd(a, loadBalancerKind, "Traffic to its port stops; the public IP stays yours.", resolveLoadBalancer),
	)
	return cmd
}

// lbState is the load balancer's state, with "applying" while a change has
// not reached it yet.
func lbState(a *app, l api.LoadBalancer) string {
	s := state(a.out, l.ObservedState, l.DesiredState)
	if api.Applying(l.InSync) {
		s += a.out.Dim(" (applying)")
	}
	return s
}

// lbKind is the load balancer's kind; one created before kinds existed is
// vpc_native.
func lbKind(l api.LoadBalancer) string {
	if l.Kind == "" {
		return "vpc_native"
	}
	return l.Kind
}

func lbListen(l api.LoadBalancer) string {
	return fmt.Sprintf("%s:%d → %d", output.Or(l.PublicIPAddress), l.PublicPort, l.PrivatePort)
}

func lbListenPairs(l api.LoadBalancer, allowed string) []output.Pair {
	pairs := []output.Pair{{"Listens", lbListen(l)}, {"Protocol", l.Protocol}, {"Algorithm", l.Algorithm}, {"Allowed from", allowed}}
	if l.Protocol == "https" {
		redirect := "no"
		if l.RedirectHTTP {
			redirect = "port 80 → HTTPS"
		}
		pairs = append(pairs, output.Pair{"Certificate", output.Or(l.CertificateID)}, output.Pair{"Serving", output.Or(l.CertificateFingerprintSHA256)},
			output.Pair{"TLS policy", output.Or(l.TLSPolicy)}, output.Pair{"HTTP redirect", redirect})
	}
	return pairs
}

func newLoadBalancersListCmd(a *app) *cobra.Command {
	var network, publicIP string
	cmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List load balancers",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			q := url.Values{}
			if network != "" {
				id, err := resolveNetwork(cmd, c, network)
				if err != nil {
					return err
				}
				q.Set("network_id", id)
			}
			if publicIP != "" {
				id, err := resolvePublicIP(cmd, c, publicIP)
				if err != nil {
					return err
				}
				q.Set("public_ip_id", id)
			}
			lbs, raw, err := listItems[api.LoadBalancer](cmd, c, "/load-balancers", q)
			if err != nil {
				return err
			}
			if printList(a, lbs, raw, func(l api.LoadBalancer) string { return l.ID }, "No load balancers yet.", "pantech load-balancers create --name web --public-ip <ip> --subnet <subnet> --port 443 --target web-1") {
				return nil
			}
			rows := make([][]string, len(lbs))
			for i, l := range lbs {
				rows[i] = []string{l.Name, lbState(a, l), lbListen(l), l.Algorithm, strconv.Itoa(len(l.Members)), lbKind(l), a.out.Dim(l.ID)}
			}
			a.out.Table([]string{"name", "state", "listens", "algorithm", "targets", "kind", "id"}, rows)
			a.out.Summary(count(len(lbs), "load balancer"))
			return nil
		},
	}
	cmd.Flags().StringVar(&network, "network", "", "only this network's, by id or name")
	cmd.Flags().StringVar(&publicIP, "public-ip", "", "only this public IP's, by id or address")
	return cmd
}

func newLoadBalancersGetCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:     "get <load balancer>",
		Aliases: []string{"show"},
		Short:   "Show a load balancer and its targets, by id or name",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveLoadBalancer(cmd, c, args[0])
			if err != nil {
				return err
			}
			var l api.LoadBalancer
			if ok, err := getOne(a, cmd, c, "/load-balancers/"+url.PathEscape(id), &l); !ok {
				return err
			}
			allowed := "anywhere"
			if len(l.CIDRList) > 0 {
				allowed = strings.Join(l.CIDRList, ", ")
			}
			targets := []output.Pair{}
			for _, m := range l.Members {
				st := a.out.State(m.ObservedState)
				if m.DesiredState == "deleted" {
					st += a.out.Dim(" (being removed)")
				}
				targets = append(targets, output.Pair{output.Or(firstSet(m.InstanceName, &m.InstanceID)), st})
			}
			if len(targets) == 0 {
				targets = append(targets, output.Pair{"Targets", "none yet"})
			}
			listen := lbListenPairs(l, allowed)
			if l.Security != nil && l.Protocol == "https" {
				waf := orOff(l.Security.WAF.Mode)
				if l.WAFStatus != nil && l.WAFStatus.State != "" && l.WAFStatus.State != "off" {
					waf += a.out.Dim(" (" + l.WAFStatus.State + ")")
				}
				listen = append(listen, output.Pair{"WAF", waf + a.out.Dim("  pantech lb security show "+l.Name)})
			}
			a.out.Print(output.Detail{
				Title:    l.Name,
				State:    lbState(a, l),
				Subtitle: l.ID,
				Sections: [][]output.Pair{
					listen,
					{{"Kind", lbKind(l)}, {"Zone", output.Or(&l.ZoneID)}, {"Public IP", output.Or(&l.PublicIPID)}, {"Subnet", output.Or(&l.SubnetID)}, {"Network", output.Or(l.NetworkID)}},
					targets,
					{{"Created", output.When(l.CreatedAt)}},
				},
			})
			return nil
		},
	}
}

func newLoadBalancersCreateCmd(a *app) *cobra.Command {
	var name, zone, lbKindFlag, publicIP, subnet, algorithm, protocol, waf string
	var port, privatePort int
	var allow, targets []string
	var noWait bool
	var tls tlsFlags
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a load balancer",
		Long: `Create a load balancer: one TCP port spread across several VMs.

In a VPC zone (vpc_native) give --public-ip, an active load_balancer public
IP, and --subnet, a subnet of its network that every target is in. The
subnet's firewall rules must allow the port.

In a standard zone (appliance) give --zone. A load balancer VM is created
with its own public address and is billed as that VM; the targets are VMs
in the zone, and their security groups must allow the port from it.

--kind is worked out from the flags when it is left out. --private-port
defaults to --port and --algorithm to roundrobin; --allow limits which
source addresses may connect (default: anywhere). Targets can be added
later with "pantech load-balancers update --targets".

--protocol https (appliance only) ends TLS on the load balancer with
--certificate, an issued certificate; --tls-policy picks modern (default) or
tls13, and --redirect-http also answers port 80 with a redirect to HTTPS.

--waf detect (recommended to start) or block turns on the web application
firewall from the start (https appliance only): the load balancer is built for
it on a 2 vCPU appliance, billed as that VM plus the monthly WAF add-on. A load
balancer created without --waf cannot turn the WAF on later. Tune it with
"pantech load-balancers security set" and "pantech load-balancers waf-events".`,
		Example: `  # HTTPS in a standard zone
  pantech load-balancers create --name web --zone af-abj-1 --port 443 --private-port 8080 \
    --protocol https --certificate cert_01JD… --redirect-http --target web-1,web-2
  # VPC zone
  pantech load-balancers create --name web --public-ip 102.211.122.91 --subnet snet_1 \
    --port 443 --private-port 8443 --algorithm leastconn --target web-1,web-2
  # standard zone
  pantech load-balancers create --name web --zone af-abj-1 --port 80 --target web-1,web-2`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := checkAlgorithm(algorithm); err != nil {
				return &usageError{err, cmd}
			}
			if err := checkLBKind(lbKindFlag); err != nil {
				return &usageError{err, cmd}
			}
			if err := checkTLSPolicy(tls.policy); err != nil {
				return &usageError{err, cmd}
			}
			switch protocol {
			case "", "tcp":
				if cmd.Flags().Changed("certificate") || cmd.Flags().Changed("tls-policy") || cmd.Flags().Changed("redirect-http") {
					return &usageError{errors.New("--certificate, --tls-policy and --redirect-http go with --protocol https"), cmd}
				}
			case "https":
				if tls.certificate == "" {
					return &usageError{errors.New("--protocol https needs --certificate, an issued certificate (pantech certificates list)"), cmd}
				}
			default:
				return &usageError{fmt.Errorf("--protocol %q: use tcp or https", protocol), cmd}
			}
			switch waf {
			case "", "off", "detect", "block":
			default:
				return &usageError{fmt.Errorf("--waf %q: use detect or block", waf), cmd}
			}
			wafOn := waf == "detect" || waf == "block"
			if wafOn && protocol != "https" {
				return &usageError{errors.New("--waf needs --protocol https on an appliance load balancer (--zone)"), cmd}
			}
			kind := lbKindFlag
			if kind == "" {
				kind = "vpc_native"
				if subnet == "" && publicIP == "" && zone != "" {
					kind = "appliance"
				}
			}
			switch {
			case kind == "vpc_native" && (publicIP == "" || subnet == ""):
				return &usageError{errors.New("a vpc_native load balancer needs --public-ip and --subnet (in a standard zone give --zone instead)"), cmd}
			case kind == "appliance" && zone == "":
				return &usageError{errors.New("an appliance load balancer needs --zone"), cmd}
			case kind == "appliance" && (publicIP != "" || subnet != ""):
				return &usageError{errors.New("an appliance load balancer has its own address: leave out --public-ip and --subnet"), cmd}
			case kind == "vpc_native" && protocol == "https":
				return &usageError{errors.New("https is offered on appliance load balancers only (--zone in a standard zone); a vpc_native one passes TLS through as tcp"), cmd}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			body := map[string]any{"name": name, "kind": kind, "public_port": port}
			if zone != "" {
				body["zone_id"] = zone
			}
			if kind == "vpc_native" {
				pipID, err := resolvePublicIP(cmd, c, publicIP)
				if err != nil {
					return err
				}
				body["public_ip_id"], body["subnet_id"] = pipID, subnet
			}
			if algorithm != "" {
				body["algorithm"] = algorithm
			}
			if protocol != "" {
				body["protocol"] = protocol
			}
			tls.apply(cmd, body)
			if privatePort != 0 {
				body["private_port"] = privatePort
			}
			if len(allow) > 0 {
				body["cidr_list"] = allow
			}
			if len(targets) > 0 {
				ids, err := resolveVMs(cmd, c, targets)
				if err != nil {
					return err
				}
				body["instance_ids"] = ids
			}
			if wafOn {
				body["security"] = map[string]any{"waf": map[string]any{"mode": waf}}
			}
			if kind == "appliance" {
				q := fmt.Sprintf("Create load balancer %s? It runs on a VM in %s, billed as one.", name, zone)
				if wafOn {
					q = fmt.Sprintf("Create load balancer %s with the WAF in %s mode? It runs on a 2 vCPU VM in %s, billed as one, plus the monthly WAF add-on.", name, waf, zone)
				}
				if err := a.confirm(q); err != nil {
					return err
				}
			}
			return withHint(lbError(a.runCreate(cmd, c, api.Request{Method: http.MethodPost, Path: "/load-balancers", Body: body}, noWait, "load balancer "+name)), lbSecurityHints)
		},
	}
	f := cmd.Flags()
	f.StringVar(&name, "name", "", "1 to 63 characters (required)")
	f.StringVar(&lbKindFlag, "kind", "", "vpc_native (VPC zone) or appliance (standard zone); worked out from the flags when left out")
	f.StringVar(&zone, "zone", "", "the zone; required for an appliance load balancer")
	f.StringVar(&publicIP, "public-ip", "", "vpc_native: an active load_balancer public IP, by id or address")
	f.StringVar(&subnet, "subnet", "", "vpc_native: a subnet of the public IP's network, by id; every target must be in it")
	f.IntVar(&port, "port", 0, "the TCP port clients connect to, 1 to 65535 (required)")
	f.IntVar(&privatePort, "private-port", 0, "the port on each target (default: --port)")
	f.StringVar(&algorithm, "algorithm", "", "roundrobin (default), leastconn or source")
	f.StringSliceVar(&allow, "allow", nil, "a source CIDR allowed to connect; repeat or comma-separate (default: anywhere)")
	f.StringSliceVar(&targets, "target", nil, "a VM to send traffic to, by id or name; repeat or comma-separate")
	f.BoolVar(&noWait, "no-wait", false, "return the id without waiting")
	f.StringVar(&protocol, "protocol", "", "tcp (default) or https (appliance only; needs --certificate)")
	f.StringVar(&waf, "waf", "", "https appliance only: turn on the web application firewall, detect (record only) or block")
	addTLSFlags(cmd, &tls)
	completeFlag(cmd, "waf", "detect", "block")
	for _, req := range []string{"name", "port"} {
		_ = cmd.MarkFlagRequired(req)
	}
	return cmd
}

func newLoadBalancersUpdateCmd(a *app) *cobra.Command {
	var name, algorithm string
	var targets []string
	var noTargets, noWait bool
	var tls tlsFlags
	cmd := &cobra.Command{
		Use:   "update <load balancer>",
		Short: "Rename a load balancer, change its algorithm, targets or HTTPS settings",
		Long: `Rename a load balancer, change its algorithm, or replace its targets.
--targets is the whole new set (for vpc_native, each in the load balancer's
subnet; for appliance, each in its zone);
--no-targets removes them all. On an https load balancer, --certificate
serves another certificate, --tls-policy changes the policy and
--redirect-http turns the port 80 redirect on or off. Flags left out stay as
they are.`,
		Example: `  pantech load-balancers update web --algorithm source
  pantech load-balancers update web --targets web-1,web-2,web-3`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			fl := cmd.Flags()
			if err := checkAlgorithm(algorithm); err != nil {
				return &usageError{err, cmd}
			}
			if fl.Changed("targets") && noTargets {
				return &usageError{errors.New("--targets and --no-targets do not go together"), cmd}
			}
			if err := checkTLSPolicy(tls.policy); err != nil {
				return &usageError{err, cmd}
			}
			tlsChanged := fl.Changed("certificate") || fl.Changed("tls-policy") || fl.Changed("redirect-http")
			if !fl.Changed("name") && !fl.Changed("algorithm") && !fl.Changed("targets") && !noTargets && !tlsChanged {
				return &usageError{errors.New("give at least one of --name, --algorithm, --targets, --no-targets, --certificate, --tls-policy or --redirect-http"), cmd}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveLoadBalancer(cmd, c, args[0])
			if err != nil {
				return err
			}
			body := map[string]any{}
			if fl.Changed("name") {
				body["name"] = name
			}
			if fl.Changed("algorithm") {
				body["algorithm"] = algorithm
			}
			tls.apply(cmd, body)
			switch {
			case noTargets:
				if err := a.confirm(fmt.Sprintf("Remove every target from %s? It stops sending traffic anywhere.", args[0])); err != nil {
					return err
				}
				body["instance_ids"] = []string{}
			case fl.Changed("targets"):
				ids, err := resolveVMs(cmd, c, targets)
				if err != nil {
					return err
				}
				body["instance_ids"] = ids
			}
			req := api.Request{Method: http.MethodPatch, Path: "/load-balancers/" + url.PathEscape(id), Body: body}
			return lbError(a.runWrite(cmd, c, req, noWait, verb{"Updating", "Updated"}, args[0]))
		},
	}
	f := cmd.Flags()
	f.StringVar(&name, "name", "", "a new name, 1 to 63 characters")
	f.StringVar(&algorithm, "algorithm", "", "roundrobin, leastconn or source")
	f.StringSliceVar(&targets, "targets", nil, "the whole new set of target VMs, by id or name, comma-separated or repeated")
	f.BoolVar(&noTargets, "no-targets", false, "remove every target")
	f.BoolVar(&noWait, "no-wait", false, "return the operation id without waiting")
	addTLSFlags(cmd, &tls)
	return cmd
}
