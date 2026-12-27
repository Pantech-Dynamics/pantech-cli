package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
	"github.com/Pantech-Dynamics/pantech-cli/internal/output"
)

// Prices: the published rate card, and an estimate of a month's bill.

const maxEstimateFile = 256 << 10

func newPricingCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "pricing",
		Aliases: []string{"prices"},
		Short:   "See Pantech's prices and estimate a month's bill",
		Long: `See every published price ("pantech pricing rate-card") and estimate what a set
of resources costs for a month ("pantech pricing estimate"). Prices are before
VAT, which is added to monthly bills; --include-vat on an estimate adds it.
An estimate is a guide: your bill is worked out from what you actually use.`,
	}
	cmd.AddCommand(newPricingRateCardCmd(a), newPricingEstimateCmd(a))
	return cmd
}

func newPricingRateCardCmd(a *app) *cobra.Command {
	var currency, product string
	cmd := &cobra.Command{
		Use:   "rate-card [--currency NGN|USD] [--product PRODUCT]",
		Short: "List every published price, before VAT",
		Long: `List every published price, before VAT: each meter's price for a reference
quantity (per GB-month, per 1,000 requests, …) and each plan's monthly price.
--currency shows one currency (default: every currency); --product one
product: compute, block_storage, networking, dns, object_storage, databases,
functions or container_registry. --json prints the whole rate card.`,
		Example: "  pantech pricing rate-card --currency NGN\n  pantech pricing rate-card --product object_storage",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			currency = strings.ToUpper(currency)
			if currency != "" && currency != "NGN" && currency != "USD" {
				return &usageError{fmt.Errorf("--currency %q: use NGN or USD", currency), cmd}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			var rc api.RateCard
			if ok, err := getOne(a, cmd, c, "/pricing/rate-card", &rc); !ok {
				return err
			}
			want := func(cur string) bool { return currency == "" || cur == currency }
			var rows [][]string
			for _, m := range rc.Meters {
				if product != "" && m.Product != product {
					continue
				}
				var prices []string
				for _, p := range m.Prices {
					if !want(p.Currency) {
						continue
					}
					switch {
					case !p.Priced:
						prices = append(prices, a.out.Dim(p.Currency+" not priced"))
					case p.ReferenceAmountMinor != nil:
						prices = append(prices, money(*p.ReferenceAmountMinor, p.Currency))
					}
				}
				unit := m.ReferenceUnit
				if m.ReferenceQuantity > 1 && !strings.Contains(unit, ",") && !strings.ContainsAny(unit, "0123456789") {
					unit = fmt.Sprintf("%d %s", m.ReferenceQuantity, unit)
				}
				name := m.Name
				if m.Kind == "credit" {
					name += a.out.Dim(" (discount)")
				}
				rows = append(rows, []string{m.Product, name, unit, strings.Join(prices, "  ")})
			}
			if a.out.Quiet {
				for _, m := range rc.Meters {
					if product == "" || m.Product == product {
						a.out.Line("%s", m.Meter)
					}
				}
				return nil
			}
			a.out.Table([]string{"product", "meter", "per", "price"}, rows)
			if product == "" || product == "compute" {
				var plans [][]string
				for _, p := range rc.Plans {
					var prices []string
					for _, pr := range p.Prices {
						if want(pr.Currency) && pr.Server.Priced && pr.Server.AmountMinor != nil {
							prices = append(prices, money(*pr.Server.AmountMinor, pr.Currency))
						}
					}
					plans = append(plans, []string{p.Slug, fmt.Sprint(p.VCPU), memory(p.MemoryMB), fmt.Sprintf("%d GB", p.DiskGB), joinOr(prices, "—")})
				}
				if len(plans) > 0 {
					a.out.Line("")
					a.out.Table([]string{"plan", "vcpu", "memory", "disk", "a month"}, plans)
				}
			}
			a.out.Summary(fmt.Sprintf("prices before VAT (%s), a month is %d hours", vatRate(rc.VATRateBasisPoints), rc.NominalMonthHours))
			return nil
		},
	}
	cmd.Flags().StringVar(&currency, "currency", "", "NGN or USD (default: both)")
	cmd.Flags().StringVar(&product, "product", "", "only this product, e.g. compute or object_storage")
	completeFlag(cmd, "currency", "NGN", "USD")
	completeFlag(cmd, "product", "compute", "block_storage", "networking", "dns", "object_storage", "databases", "functions", "container_registry")
	return cmd
}

func vatRate(basisPoints int) string {
	s := strconv.FormatFloat(float64(basisPoints)/100, 'f', -1, 64)
	return s + "% VAT"
}

// estimateFlags are pricing estimate's line flags.
type estimateFlags struct {
	currency, file                                          string
	machines, databases, clusters, lbs                      []string
	objectStorage, functions                                string
	publicIPs, dnsZones, extraStorage, snapshotGB, networks int
	includeVAT                                              bool
}

func newPricingEstimateCmd(a *app) *cobra.Command {
	var f estimateFlags
	cmd := &cobra.Command{
		Use:   "estimate [lines…] [--file estimate.json]",
		Short: "Estimate a month's bill for a set of resources",
		Long: `Estimate a month's bill, before VAT unless --include-vat. Give each line with a
flag (repeat the flag for several lines), or put the whole request in a JSON
file with --file (- for stdin); flags then add to the file's lines.

  --machine         plan=starter[,count=2][,hours=730][,placement=standard|vpc]
  --database        plan=standard[,count=1][,hours=730][,storage-gb=50][,standby][,pooler][,public]
  --kubernetes      node-plan=standard,nodes=3[,hours=730][,public]
  --load-balancer   kind=appliance|vpc[,count=1]
  --object-storage  storage-gb=100[,egress-gb=20][,writes=100000][,reads=1000000]
  --functions       requests=1000000[,gb-seconds=400000]
  --public-ips N, --dns-zones N (the first 5 are free), --extra-storage-gb N,
  --snapshot-gb N, --networks N

count defaults to 1 and hours to a full month (730). A line that cannot be
priced (an unknown plan, a price not set yet) is listed and left out of the
total, never guessed.`,
		Example: `  pantech pricing estimate --machine plan=starter,count=2 --database plan=standard,storage-gb=50 --include-vat
  pantech pricing estimate --currency USD --object-storage storage-gb=500,egress-gb=100 --dns-zones 8
  pantech pricing estimate --file estimate.json --json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			req, err := f.request(cmd)
			if err != nil {
				return &usageError{err, cmd}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			var est api.PricingEstimate
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPost, Path: "/pricing/estimate", Body: req}, &est)
			if err != nil {
				return err
			}
			if a.out.JSON {
				a.out.RawJSON(res.Body)
				return nil
			}
			total := est.PricedSubtotalMinor
			if est.TotalMinor != nil {
				total = *est.TotalMinor
			}
			if a.out.Quiet {
				a.out.Line("%d", total)
				return nil
			}
			a.printEstimate(&est)
			return nil
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&f.currency, "currency", "", "NGN (default) or USD")
	fl.StringArrayVar(&f.machines, "machine", nil, "a VM line: plan=SLUG[,count=N][,hours=H][,placement=standard|vpc] (repeatable)")
	fl.StringArrayVar(&f.databases, "database", nil, "a database line: plan=SLUG[,count=N][,hours=H][,storage-gb=N][,standby][,pooler][,public] (repeatable)")
	fl.StringArrayVar(&f.clusters, "kubernetes", nil, "a Kubernetes line: node-plan=SLUG,nodes=N[,hours=H][,public] (repeatable)")
	fl.StringArrayVar(&f.lbs, "load-balancer", nil, "a load balancer line: kind=appliance|vpc[,count=N] (repeatable)")
	fl.StringVar(&f.objectStorage, "object-storage", "", "storage-gb=N[,egress-gb=N][,writes=N][,reads=N] for a month")
	fl.StringVar(&f.functions, "functions", "", "requests=N[,gb-seconds=N] for a month")
	fl.IntVar(&f.publicIPs, "public-ips", 0, "static public IPs held all month")
	fl.IntVar(&f.dnsZones, "dns-zones", 0, "hosted DNS zones, at most 25 (the first 5 are free)")
	fl.IntVar(&f.extraStorage, "extra-storage-gb", 0, "extra volume storage in GB")
	fl.IntVar(&f.snapshotGB, "snapshot-gb", 0, "snapshot storage in GB")
	fl.IntVar(&f.networks, "networks", 0, "VPC networks")
	fl.BoolVar(&f.includeVAT, "include-vat", false, "also show VAT and the total with VAT")
	fl.StringVar(&f.file, "file", "", "the request as JSON (- for stdin); flags add to it")
	completeFlag(cmd, "currency", "NGN", "USD")
	return cmd
}

// kv reads a line's key=value pairs; a bare key (standby) is "true".
func kv(flag, spec string, allowed ...string) (map[string]string, error) {
	out := map[string]string{}
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			v = "true"
		}
		k = strings.ToLower(strings.TrimSpace(k))
		if !slices.Contains(allowed, k) {
			return nil, fmt.Errorf("--%s %q: unknown key %q (keys: %s)", flag, spec, k, strings.Join(allowed, ", "))
		}
		if _, dup := out[k]; dup {
			return nil, fmt.Errorf("--%s %q: %s is given twice", flag, spec, k)
		}
		out[k] = strings.TrimSpace(v)
	}
	return out, nil
}

func kvInt(flag string, m map[string]string, key string, def, lo, hi int64) (int64, error) {
	v, ok := m[key]
	if !ok {
		return def, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < lo || n > hi {
		return 0, fmt.Errorf("--%s: %s is a whole number from %d to %d", flag, key, lo, hi)
	}
	return n, nil
}

func kvBool(flag string, m map[string]string, key string) (bool, error) {
	v, ok := m[key]
	if !ok {
		return false, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("--%s: %s is true or false", flag, key)
	}
	return b, nil
}

func (f *estimateFlags) request(cmd *cobra.Command) (*api.PricingEstimateRequest, error) {
	req := &api.PricingEstimateRequest{}
	if f.file != "" {
		r, err := readEstimateFile(f.file)
		if err != nil {
			return nil, err
		}
		req = r
	}
	fl := cmd.Flags()
	if fl.Changed("currency") || req.Currency == "" {
		cur := strings.ToUpper(f.currency)
		if cur == "" {
			cur = "NGN"
		}
		req.Currency = cur
	}
	if req.Currency != "NGN" && req.Currency != "USD" {
		return nil, fmt.Errorf("--currency %q: use NGN or USD", req.Currency)
	}
	if f.includeVAT {
		req.IncludeVAT = true
	}
	for _, spec := range f.machines {
		m, err := kv("machine", spec, "plan", "count", "hours", "placement")
		if err != nil {
			return nil, err
		}
		line := api.EstimateMachine{PlanSlug: m["plan"], Placement: m["placement"]}
		if line.PlanSlug == "" {
			return nil, fmt.Errorf("--machine %q: plan= is required, a slug from pantech plans", spec)
		}
		if p := line.Placement; p != "" && p != "standard" && p != "vpc" {
			return nil, fmt.Errorf("--machine %q: placement is standard or vpc", spec)
		}
		n, err := kvInt("machine", m, "count", 1, 1, 10000)
		if err != nil {
			return nil, err
		}
		h, err := kvInt("machine", m, "hours", 730, 0, 730)
		if err != nil {
			return nil, err
		}
		line.Quantity, line.RunningHours = int(n), int(h)
		req.Machines = append(req.Machines, line)
	}
	for _, spec := range f.databases {
		m, err := kv("database", spec, "plan", "count", "hours", "storage-gb", "standby", "pooler", "public")
		if err != nil {
			return nil, err
		}
		line := api.EstimateDatabase{PlanSlug: m["plan"]}
		if line.PlanSlug == "" {
			return nil, fmt.Errorf("--database %q: plan= is required, a slug from pantech plans", spec)
		}
		n, err := kvInt("database", m, "count", 1, 1, 10000)
		if err != nil {
			return nil, err
		}
		h, err := kvInt("database", m, "hours", 730, 0, 730)
		if err != nil {
			return nil, err
		}
		gb, err := kvInt("database", m, "storage-gb", 0, 0, 65536)
		if err != nil {
			return nil, err
		}
		line.Quantity, line.RunningHours, line.StorageGB = int(n), int(h), int(gb)
		if line.Standby, err = kvBool("database", m, "standby"); err != nil {
			return nil, err
		}
		if line.ConnectionPooler, err = kvBool("database", m, "pooler"); err != nil {
			return nil, err
		}
		if line.PublicEndpoint, err = kvBool("database", m, "public"); err != nil {
			return nil, err
		}
		req.Databases = append(req.Databases, line)
	}
	for _, spec := range f.clusters {
		m, err := kv("kubernetes", spec, "node-plan", "nodes", "hours", "public")
		if err != nil {
			return nil, err
		}
		line := api.EstimateCluster{NodePlanSlug: m["node-plan"]}
		if line.NodePlanSlug == "" {
			return nil, fmt.Errorf("--kubernetes %q: node-plan= is required, a slug from pantech plans", spec)
		}
		n, err := kvInt("kubernetes", m, "nodes", 1, 1, 100)
		if err != nil {
			return nil, err
		}
		h, err := kvInt("kubernetes", m, "hours", 730, 0, 730)
		if err != nil {
			return nil, err
		}
		line.NodeCount, line.RunningHours = int(n), int(h)
		if line.PublicEndpoint, err = kvBool("kubernetes", m, "public"); err != nil {
			return nil, err
		}
		req.KubernetesClusters = append(req.KubernetesClusters, line)
	}
	for _, spec := range f.lbs {
		m, err := kv("load-balancer", spec, "kind", "count")
		if err != nil {
			return nil, err
		}
		if k := m["kind"]; k != "appliance" && k != "vpc" {
			return nil, fmt.Errorf("--load-balancer %q: kind is appliance or vpc", spec)
		}
		n, err := kvInt("load-balancer", m, "count", 1, 1, 10000)
		if err != nil {
			return nil, err
		}
		req.LoadBalancers = append(req.LoadBalancers, api.EstimateLoadBalancer{Kind: m["kind"], Count: int(n)})
	}
	if f.objectStorage != "" {
		m, err := kv("object-storage", f.objectStorage, "storage-gb", "egress-gb", "writes", "reads")
		if err != nil {
			return nil, err
		}
		var o api.EstimateObjectStorage
		for key, dst := range map[string]*int64{"storage-gb": &o.StorageGB, "egress-gb": &o.EgressGB, "writes": &o.WriteRequests, "reads": &o.ReadRequests} {
			if *dst, err = kvInt("object-storage", m, key, 0, 0, 1<<50); err != nil {
				return nil, err
			}
		}
		req.ObjectStorage = &o
	}
	if f.functions != "" {
		m, err := kv("functions", f.functions, "requests", "gb-seconds")
		if err != nil {
			return nil, err
		}
		var fn api.EstimateFunctions
		if fn.Requests, err = kvInt("functions", m, "requests", 0, 0, 1<<50); err != nil {
			return nil, err
		}
		if fn.GBSeconds, err = kvInt("functions", m, "gb-seconds", 0, 0, 1<<50); err != nil {
			return nil, err
		}
		req.Functions = &fn
	}
	for _, n := range []struct {
		flag string
		v    int
		max  int
		dst  **int
	}{{"public-ips", f.publicIPs, 10000, &req.PublicIPCount}, {"dns-zones", f.dnsZones, 25, &req.DNSZoneCount},
		{"extra-storage-gb", f.extraStorage, 1 << 30, &req.ExtraStorageGB}, {"snapshot-gb", f.snapshotGB, 1 << 30, &req.SnapshotGB}, {"networks", f.networks, 10000, &req.NetworkCount}} {
		if !fl.Changed(n.flag) {
			continue
		}
		if n.v < 0 || n.v > n.max {
			return nil, fmt.Errorf("--%s is 0 to %d", n.flag, n.max)
		}
		v := n.v
		*n.dst = &v
	}
	if len(req.Machines) > 50 || len(req.Databases) > 20 || len(req.KubernetesClusters) > 10 || len(req.LoadBalancers) > 10 {
		return nil, errors.New("too many lines: at most 50 machines, 20 databases, 10 Kubernetes clusters and 10 load balancer lines")
	}
	if len(req.Machines) == 0 && len(req.Databases) == 0 && len(req.KubernetesClusters) == 0 && len(req.LoadBalancers) == 0 &&
		req.ObjectStorage == nil && req.Functions == nil && req.PublicIPCount == nil && req.DNSZoneCount == nil &&
		req.ExtraStorageGB == nil && req.SnapshotGB == nil && req.NetworkCount == nil {
		return nil, errors.New("nothing to price: give at least one line, such as --machine plan=starter (see --help)")
	}
	return req, nil
}

// readEstimateFile reads a request body, refusing unknown fields so a
// mistyped line is an error rather than left out of the total.
func readEstimateFile(path string) (*api.PricingEstimateRequest, error) {
	var r io.Reader
	if path == "-" {
		r = stdin
	} else {
		file, err := os.Open(path)
		if err != nil {
			return nil, fmt.Errorf("--file: %w", err)
		}
		defer func() { _ = file.Close() }()
		r = file
	}
	data, err := io.ReadAll(io.LimitReader(r, maxEstimateFile+1))
	if err != nil {
		return nil, fmt.Errorf("--file: %w", err)
	}
	if len(data) > maxEstimateFile {
		return nil, errors.New("--file is larger than 256 KiB")
	}
	var req api.PricingEstimateRequest
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		return nil, fmt.Errorf("--file: %w", err)
	}
	if dec.More() {
		return nil, errors.New("--file: give one JSON object")
	}
	return &req, nil
}

func (a *app) printEstimate(e *api.PricingEstimate) {
	cur := e.Currency
	amount := func(p api.PricingAmount) string {
		if !p.Priced || p.AmountMinor == nil {
			return a.out.Dim("not priced: " + output.Or(p.UnpricedReason))
		}
		return money(*p.AmountMinor, cur)
	}
	flat := func(p *api.EstimateFlat) string {
		return amount(api.PricingAmount{Priced: p.Priced, AmountMinor: p.AmountMinor, UnpricedReason: p.UnpricedReason})
	}
	var rows [][]string
	for _, m := range e.Machines {
		rows = append(rows, []string{"VM " + m.PlanSlug, fmt.Sprint(m.Quantity), fmt.Sprintf("%d h", m.RunningHours),
			amount(api.PricingAmount{Priced: m.Priced, AmountMinor: m.TotalMonthlyEstimateMinor, UnpricedReason: m.UnpricedReason})})
	}
	for _, d := range e.Databases {
		rows = append(rows, []string{fmt.Sprintf("database %s, %d GB", d.PlanSlug, d.StorageGB), fmt.Sprint(d.Quantity), fmt.Sprintf("%d h", d.RunningHours), amount(d.Total)})
	}
	for _, k := range e.KubernetesClusters {
		rows = append(rows, []string{"Kubernetes nodes " + k.NodePlanSlug, fmt.Sprint(k.NodeCount), fmt.Sprintf("%d h", k.RunningHours), amount(k.Total)})
	}
	for _, l := range e.LoadBalancers {
		rows = append(rows, []string{l.Kind + " load balancer", fmt.Sprint(l.Count), "", amount(l.Total)})
	}
	for _, x := range []struct {
		name string
		p    *api.EstimateFlat
		unit string
	}{{"extra volume storage", e.ExtraStorageGB, "GB"}, {"snapshot storage", e.SnapshotGB, "GB"}, {"VPC networks", e.Networks, ""}} {
		if x.p != nil && x.p.Requested > 0 {
			rows = append(rows, []string{x.name, strings.TrimSpace(fmt.Sprintf("%d %s", x.p.Requested, x.unit)), "", flat(x.p)})
		}
	}
	if e.PublicIPs != nil && e.PublicIPs.Count > 0 {
		rows = append(rows, []string{"static public IPs", fmt.Sprint(e.PublicIPs.Count), "", amount(e.PublicIPs.Total)})
	}
	if e.DNSZones != nil && e.DNSZones.Count > 0 {
		rows = append(rows, []string{fmt.Sprintf("DNS zones (%d free)", e.DNSZones.FreeZones), fmt.Sprint(e.DNSZones.Count), "", amount(e.DNSZones.Total)})
	}
	if e.ObjectStorage != nil {
		rows = append(rows, []string{"object storage", "", "", amount(e.ObjectStorage.Total)})
	}
	if e.Functions != nil {
		rows = append(rows, []string{"functions", fmt.Sprintf("%d requests", e.Functions.Requests), "", amount(e.Functions.Total)})
	}
	a.out.Table([]string{"line", "quantity", "hours", "a month"}, rows)
	a.out.Line("")
	a.out.Line("Subtotal  %s", money(e.PricedSubtotalMinor, cur))
	if e.VAT != nil {
		a.out.Line("VAT       %s  (%s)", money(e.VAT.AmountMinor, cur), strings.TrimSuffix(vatRate(e.VAT.RateBasisPoints), " VAT"))
	}
	if e.TotalMinor != nil {
		a.out.Line("Total     %s", money(*e.TotalMinor, cur))
	}
	for _, u := range e.UnpricedLines {
		a.out.Warn("%s could not be priced (%s) and is not in the total.", u.Line, u.Reason)
	}
	a.out.Summary("an estimate before your actual use; prices before VAT unless --include-vat")
}
