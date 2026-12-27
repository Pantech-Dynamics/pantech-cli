package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
	"github.com/Pantech-Dynamics/pantech-cli/internal/output"
)

// Load balancer security: a web application firewall (WAF), rate limits,
// IP allow and deny lists, country rules and trusted proxies, on https
// appliance load balancers.

var lbSecurityHints = map[string]string{
	"LOAD_BALANCER_SECURITY_NOT_ENABLED":    notEnabled("Load balancer security"),
	"LOAD_BALANCER_SECURITY_NOT_SUPPORTED":  "Security settings are for https appliance load balancers: create one with --zone --protocol https --certificate.",
	"LOAD_BALANCER_WAF_APPLIANCE_TOO_SMALL": "This load balancer was built without the WAF. Create a new one with --waf detect (or block), move your traffic to it, then delete this one. Rate limits, IP lists and trusted proxies work without the WAF.",
	"LOAD_BALANCER_WAF_UNAVAILABLE":         "The WAF is not offered in this zone yet.",
	"GEO_NEEDS_WAF":                         "Country rules are part of the WAF: also pass --waf detect or --waf block.",
	"GEO_BOTH_LISTS":                        "Set --block-countries or --allow-countries, not both (pass --allow-countries none to clear one).",
	"LOAD_BALANCER_NOT_READY":               "Wait until the load balancer is active (pantech lb get <lb>), then try again.",
	"LOAD_BALANCER_NOT_CHANGEABLE":          "The load balancer is being changed or deleted: wait, then try again.",
	"SECURITY_DATA_UNAVAILABLE":             "Country or managed range data is being refreshed. Try again in a few minutes.",
}

// maxSecurityFile bounds --from-file: the largest valid settings are well
// under it.
const maxSecurityFile = 256 << 10

var proxyHeaders = []string{"CF-Connecting-IP", "X-Forwarded-For", "X-Real-IP", "True-Client-IP"}

func newLBSecurityCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "security",
		Short: "Protect an https load balancer: WAF, rate limits, IP lists, countries, trusted proxies",
		Long: `Protect an https appliance load balancer before traffic reaches your VMs:

  WAF             the OWASP Core Rule Set inspects each request for attacks such
                  as SQL injection and cross-site scripting. Start in detect
                  (record matches, refuse nothing), read "pantech lb waf-events",
                  switch off rules that flag your own traffic, then move to
                  block. A paid add-on billed monthly while it is on, on a
                  load balancer built for it (create it with --waf).
  rate limits     cap requests per visitor address (or address and path) over
                  a window, e.g. 10 logins a minute; answered 429 or 403.
  IP lists        --allow addresses that country rules and rate limits never
                  refuse; --deny addresses always refused.
  countries       refuse --block-countries, or every country but
                  --allow-countries (part of the WAF add-on).
  trusted proxies behind Cloudflare or your own proxy, read the visitor's real
                  address from a header, accepted only from those proxies.

Everything except the WAF and country rules is free, and works on every https
appliance load balancer.`,
	}
	cmd.AddCommand(newLBSecurityShowCmd(a), newLBSecuritySetCmd(a))
	return cmd
}

func newLBSecurityShowCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:     "show <load balancer>",
		Aliases: []string{"get"},
		Short:   "Show a load balancer's security settings and its WAF's state",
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
			body, err := api.Get(ctx(cmd), c, "/load-balancers/"+url.PathEscape(id), &l)
			if err != nil {
				return withHint(err, lbSecurityHints)
			}
			if a.out.JSON {
				var all map[string]json.RawMessage
				if err := json.Unmarshal(body, &all); err != nil {
					return fmt.Errorf("reading the API's answer: %w", err)
				}
				a.out.Value(map[string]json.RawMessage{"security": all["security"], "waf_status": all["waf_status"], "appliance": all["appliance"]})
				return nil
			}
			a.out.Print(lbSecurityDetail(a.out, &l))
			return nil
		},
	}
}

func lbSecurityDetail(out *output.Printer, l *api.LoadBalancer) output.Detail {
	s := api.LoadBalancerSecurity{}
	if l.Security != nil {
		s = *l.Security
	}
	waf := orOff(s.WAF.Mode)
	if s.WAF.Mode != "" && s.WAF.Mode != "off" {
		waf += fmt.Sprintf(", paranoia %d, body %d KiB", max(s.WAF.Paranoia, 1), max(s.WAF.BodyInspectLimitKB, 16))
		if s.WAF.FailClosed {
			waf += ", fail closed"
		}
	}
	if l.WAFStatus != nil && l.WAFStatus.State != "" && l.WAFStatus.State != "off" {
		waf += out.Dim(" (engine " + l.WAFStatus.State + ")")
	}
	rules := make([]string, len(s.WAF.DisabledRuleIDs))
	for i, r := range s.WAF.DisabledRuleIDs {
		rules[i] = strconv.Itoa(r)
	}
	excl := make([]string, len(s.WAF.Exclusions))
	for i, e := range s.WAF.Exclusions {
		excl[i] = formatExclusion(e)
	}
	limits := make([]string, len(s.RateLimits))
	for i, r := range s.RateLimits {
		limits[i] = formatRateLimit(r)
	}
	geo := "none"
	switch {
	case len(s.Geo.BlockCountries) > 0:
		geo = "block " + strings.Join(s.Geo.BlockCountries, ", ")
	case len(s.Geo.AllowCountries) > 0:
		geo = "allow only " + strings.Join(s.Geo.AllowCountries, ", ")
	}
	proxies := "none"
	if s.TrustedProxies.Preset == "cloudflare" || len(s.TrustedProxies.CIDRs) > 0 {
		var parts []string
		if s.TrustedProxies.Preset == "cloudflare" {
			parts = append(parts, "Cloudflare")
		}
		parts = append(parts, s.TrustedProxies.CIDRs...)
		proxies = strings.Join(parts, ", ")
		if s.TrustedProxies.Header != nil && *s.TrustedProxies.Header != "" {
			proxies += out.Dim(" (header " + *s.TrustedProxies.Header + ")")
		}
	}
	connect := "anyone allowed by the load balancer's --allow list"
	if slices.Contains(s.CIDRPresets, "cloudflare") {
		connect = "only Cloudflare"
	}
	d := output.Detail{
		Title:    l.Name,
		State:    out.State(l.ObservedState),
		Subtitle: l.ID,
		Sections: [][]output.Pair{
			{{"WAF", waf}, {"Rules off", joinOr(rules, "none")}, {"Exclusions", joinOr(excl, "none")}},
			{{"Rate limits", joinOr(limits, "none")}, {"Always allow", joinOr(s.IPAllow, "none")}, {"Always deny", joinOr(s.IPDeny, "none")}, {"Countries", geo}},
			{{"Trusted proxies", proxies}, {"Who may connect", connect}},
		},
	}
	if l.Appliance != nil {
		wafCapable := "no: create a new load balancer with --waf to use the WAF"
		if l.Appliance.WAFCapable {
			wafCapable = "yes"
		}
		d.Sections = append(d.Sections, []output.Pair{{"Appliance", fmt.Sprintf("%d vCPU, %s RAM", l.Appliance.VCPU, memory(l.Appliance.MemoryMB))}, {"WAF capable", wafCapable}})
	}
	return d
}

func orOff(s string) string {
	if s == "" {
		return "off"
	}
	return s
}

func formatExclusion(e api.LoadBalancerWAFExclusion) string {
	ids := make([]string, len(e.RuleIDs))
	for i, r := range e.RuleIDs {
		ids[i] = strconv.Itoa(r)
	}
	return e.PathPrefix + "=" + strings.Join(ids, ",")
}

func formatRateLimit(r api.LoadBalancerRateLimit) string {
	path := "every path"
	if r.PathPrefix != nil && *r.PathPrefix != "" {
		path = *r.PathPrefix
	}
	key, action := r.Key, r.Action
	if key == "" {
		key = "ip"
	}
	if action == "" {
		action = "429"
	}
	return fmt.Sprintf("%s: %d per %ds per %s, then %s", path, r.Requests, r.WindowSeconds, key, action)
}

// securityFlags are lb security set's flags.
type securityFlags struct {
	waf, proxyHeader, fromFile                                           string
	paranoia, bodyLimit                                                  int
	failClosed, trustCloudflare, onlyCloudflare                          bool
	disableRules, allow, deny, blockCountries, allowCountries, proxyCIDR []string
	excludes, rateLimits                                                 []string
}

func newLBSecuritySetCmd(a *app) *cobra.Command {
	var f securityFlags
	var noWait bool
	cmd := &cobra.Command{
		Use:   "set <load balancer> [flags]",
		Short: "Change a load balancer's security settings; only the flags you pass change",
		Long: `Change a load balancer's security settings. The current settings are read and
only what you pass changes. A list flag replaces that whole list; give it the
value none to clear it (--deny none). --from-file starts from a JSON file
instead of the current settings ("pantech lb security show <lb> --json | jq
.security" prints one), and flags then change that.

The recommended way in:
  1. pantech lb security set web --waf detect
  2. browse your site and run your tests, then: pantech lb waf-events web
  3. switch off rules that flag your own traffic, everywhere (--disable-rule)
     or under a path (--exclude /api/upload=942100,942200)
  4. pantech lb security set web --waf block

Rate limits: --rate-limit 'path=/login,requests=10,window=60,key=ip,action=429'
(repeatable, at most 10; path is a prefix and optional, window is seconds,
key ip or ip_path, action 429 or deny).

Behind Cloudflare: --trust-cloudflare reads the visitor's address from
CF-Connecting-IP, accepted only from Cloudflare's ranges, so rate limits, IP
lists and the WAF see the real visitor; --only-cloudflare also refuses every
connection that does not come from Cloudflare, so nobody can go around it.
Behind your own proxy: --trusted-proxy 198.51.100.10/32 --proxy-header
X-Forwarded-For.

It asks first (--yes to skip), since a wrong list can refuse real visitors,
and turning the WAF on starts its monthly charge.`,
		Example: `  pantech lb security set web --waf detect
  pantech lb security set web --waf block --paranoia 2 --disable-rule 942100 --exclude /api/upload=920420
  pantech lb security set web --rate-limit 'path=/login,requests=10,window=60' --deny 203.0.113.0/24
  pantech lb security set web --trust-cloudflare --only-cloudflare
  pantech lb security set web --allow-countries NG,GH --waf block
  pantech lb security set web --from-file security.json`,
		Args: cobra.ExactArgs(1),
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
			if _, err := api.Get(ctx(cmd), c, "/load-balancers/"+url.PathEscape(id), &l); err != nil {
				return err
			}
			if l.Kind != "" && (l.Kind != "appliance" || l.Protocol != "https") {
				return errors.New(lbSecurityHints["LOAD_BALANCER_SECURITY_NOT_SUPPORTED"])
			}
			var s api.LoadBalancerSecurity
			if l.Security != nil {
				s = *l.Security
			}
			wasOn := s.WAF.Mode == "detect" || s.WAF.Mode == "block"
			if f.fromFile != "" {
				if s, err = readSecurityFile(f.fromFile); err != nil {
					return &usageError{err, cmd}
				}
			}
			changes, err := f.apply(cmd, &s)
			if err != nil {
				return &usageError{err, cmd}
			}
			if f.fromFile != "" {
				changes = append([]string{"settings from " + f.fromFile}, changes...)
			}
			if len(changes) == 0 {
				return &usageError{errors.New("pass at least one setting to change (see --help)"), cmd}
			}
			if len(s.Geo.BlockCountries) > 0 && len(s.Geo.AllowCountries) > 0 {
				return &usageError{errors.New(lbSecurityHints["GEO_BOTH_LISTS"]), cmd}
			}
			normalizeSecurity(&s)
			nowOn := s.WAF.Mode == "detect" || s.WAF.Mode == "block"
			if nowOn && !wasOn && l.Appliance != nil && !l.Appliance.WAFCapable {
				return errors.New(lbSecurityHints["LOAD_BALANCER_WAF_APPLIANCE_TOO_SMALL"])
			}
			question := fmt.Sprintf("Change the security settings of %s (%s)?", args[0], strings.Join(changes, "; "))
			if nowOn && !wasOn {
				question += " The WAF add-on is billed monthly while it is on (pantech pricing rate-card)."
			}
			if err := a.confirm(question); err != nil {
				return err
			}
			req := api.Request{Method: http.MethodPut, Path: "/load-balancers/" + url.PathEscape(id) + "/security", Body: s}
			err = a.runWrite(cmd, c, req, noWait, verb{"Applying security settings to", "Applied security settings to"}, args[0])
			return withHint(err, lbSecurityHints)
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&f.waf, "waf", "", "off, detect (record only) or block")
	fl.IntVar(&f.paranoia, "paranoia", 0, "Core Rule Set paranoia level, 1 (default) to 4; higher catches more and flags more ordinary traffic")
	fl.BoolVar(&f.failClosed, "fail-closed", false, "in block mode, answer 503 when the WAF engine does not answer (default: let requests through uninspected)")
	fl.IntVar(&f.bodyLimit, "body-limit-kb", 0, "how much of a request body the WAF inspects, 1 to 64 KiB (default 16)")
	fl.StringSliceVar(&f.disableRules, "disable-rule", nil, "Core Rule Set rule ids to switch off everywhere, e.g. 942100 (replaces the list; none clears it)")
	fl.StringArrayVar(&f.excludes, "exclude", nil, "switch rules off under a path: PATH=ID,ID (repeatable; replaces the list; none clears it)")
	fl.StringArrayVar(&f.rateLimits, "rate-limit", nil, "'path=/login,requests=10,window=60,key=ip|ip_path,action=429|deny' (repeatable; replaces the list; none clears it)")
	fl.StringSliceVar(&f.allow, "allow", nil, "IPv4 addresses or ranges that country rules and rate limits never refuse (none clears)")
	fl.StringSliceVar(&f.deny, "deny", nil, "IPv4 addresses or ranges always refused with 403 (none clears)")
	fl.StringSliceVar(&f.blockCountries, "block-countries", nil, "two-letter ISO 3166 country codes to refuse, comma-separated (needs the WAF; none clears)")
	fl.StringSliceVar(&f.allowCountries, "allow-countries", nil, "two-letter country codes to allow; every other country is refused (needs the WAF; none clears)")
	fl.BoolVar(&f.trustCloudflare, "trust-cloudflare", false, "read the visitor's address from CF-Connecting-IP, from Cloudflare's ranges only (--trust-cloudflare=false stops)")
	fl.StringSliceVar(&f.proxyCIDR, "trusted-proxy", nil, "your own proxies' IPv4 addresses or ranges, at most 20 (none clears)")
	fl.StringVar(&f.proxyHeader, "proxy-header", "", "the header with the visitor's address: CF-Connecting-IP, X-Forwarded-For, X-Real-IP or True-Client-IP (default clears)")
	fl.BoolVar(&f.onlyCloudflare, "only-cloudflare", false, "accept connections only from Cloudflare's ranges (--only-cloudflare=false stops)")
	fl.StringVar(&f.fromFile, "from-file", "", "start from settings in a JSON file (- for stdin) instead of the current ones")
	fl.BoolVar(&noWait, "no-wait", false, "return the operation id without waiting")
	completeFlag(cmd, "waf", "off", "detect", "block")
	completeFlag(cmd, "paranoia", "1", "2", "3", "4")
	completeFlag(cmd, "proxy-header", proxyHeaders...)
	return cmd
}

// normalizeSecurity drops empty lists, which the API reads as off anyway,
// so an unchanged part is left out of the request rather than sent empty.
func normalizeSecurity(s *api.LoadBalancerSecurity) {
	for _, l := range []*[]string{&s.IPAllow, &s.IPDeny, &s.CIDRPresets, &s.Geo.BlockCountries, &s.Geo.AllowCountries, &s.TrustedProxies.CIDRs} {
		if len(*l) == 0 {
			*l = nil
		}
	}
	if len(s.WAF.DisabledRuleIDs) == 0 {
		s.WAF.DisabledRuleIDs = nil
	}
	if len(s.WAF.Exclusions) == 0 {
		s.WAF.Exclusions = nil
	}
	if len(s.RateLimits) == 0 {
		s.RateLimits = nil
	}
}

// readSecurityFile reads settings from a JSON file, refusing unknown fields
// and anything after the one object.
func readSecurityFile(path string) (api.LoadBalancerSecurity, error) {
	var r io.Reader
	if path == "-" {
		r = stdin
	} else {
		file, err := os.Open(path)
		if err != nil {
			return api.LoadBalancerSecurity{}, fmt.Errorf("--from-file: %w", err)
		}
		defer func() { _ = file.Close() }()
		r = file
	}
	data, err := io.ReadAll(io.LimitReader(r, maxSecurityFile+1))
	if err != nil {
		return api.LoadBalancerSecurity{}, fmt.Errorf("--from-file: %w", err)
	}
	if len(data) > maxSecurityFile {
		return api.LoadBalancerSecurity{}, errors.New("--from-file is larger than 256 KiB")
	}
	var s api.LoadBalancerSecurity
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return s, fmt.Errorf("--from-file: %w", err)
	}
	if dec.More() {
		return s, errors.New("--from-file: give one JSON object")
	}
	return s, nil
}

// listValue is a list flag's new value: nil with clear for "none".
func listValue(v []string) (out []string, clear bool) {
	if len(v) == 1 && strings.EqualFold(strings.TrimSpace(v[0]), "none") {
		return nil, true
	}
	for _, s := range v {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out, len(out) == 0
}

func (f *securityFlags) apply(cmd *cobra.Command, s *api.LoadBalancerSecurity) ([]string, error) {
	fl := cmd.Flags()
	var changes []string
	note := func(name string, v []string, cleared bool) {
		if cleared {
			changes = append(changes, name+" cleared")
		} else {
			changes = append(changes, fmt.Sprintf("%s %s", name, strings.Join(v, ", ")))
		}
	}
	if fl.Changed("waf") {
		switch f.waf {
		case "off", "detect", "block":
		default:
			return nil, fmt.Errorf("--waf %q: use off, detect or block", f.waf)
		}
		s.WAF.Mode = f.waf
		changes = append(changes, "WAF "+f.waf)
	}
	if fl.Changed("paranoia") {
		if f.paranoia < 1 || f.paranoia > 4 {
			return nil, errors.New("--paranoia is 1 to 4")
		}
		s.WAF.Paranoia = f.paranoia
		changes = append(changes, "paranoia "+strconv.Itoa(f.paranoia))
	}
	if fl.Changed("fail-closed") {
		s.WAF.FailClosed = f.failClosed
		changes = append(changes, "fail closed "+strconv.FormatBool(f.failClosed))
	}
	if fl.Changed("body-limit-kb") {
		if f.bodyLimit < 1 || f.bodyLimit > 64 {
			return nil, errors.New("--body-limit-kb is 1 to 64")
		}
		s.WAF.BodyInspectLimitKB = f.bodyLimit
		changes = append(changes, fmt.Sprintf("body inspected %d KiB", f.bodyLimit))
	}
	if fl.Changed("disable-rule") {
		v, cleared := listValue(f.disableRules)
		ids, err := ruleIDs(v, "--disable-rule")
		if err != nil {
			return nil, err
		}
		if len(ids) > 100 {
			return nil, errors.New("--disable-rule takes at most 100 rules")
		}
		s.WAF.DisabledRuleIDs = ids
		note("rules off", v, cleared)
	}
	if fl.Changed("exclude") {
		v, cleared := listValue(f.excludes)
		if len(v) > 50 {
			return nil, errors.New("--exclude takes at most 50 paths")
		}
		s.WAF.Exclusions = nil
		for _, e := range v {
			ex, err := parseExclusion(e)
			if err != nil {
				return nil, err
			}
			s.WAF.Exclusions = append(s.WAF.Exclusions, ex)
		}
		note("exclusions", v, cleared)
	}
	if fl.Changed("rate-limit") {
		v, cleared := listValue(f.rateLimits)
		if len(v) > 10 {
			return nil, errors.New("--rate-limit takes at most 10 limits")
		}
		s.RateLimits = nil
		for _, spec := range v {
			r, err := parseRateLimit(spec)
			if err != nil {
				return nil, err
			}
			s.RateLimits = append(s.RateLimits, r)
		}
		note("rate limits", v, cleared)
	}
	for _, l := range []struct {
		flag string
		val  []string
		dst  *[]string
		max  int
	}{{"allow", f.allow, &s.IPAllow, 500}, {"deny", f.deny, &s.IPDeny, 500}, {"trusted-proxy", f.proxyCIDR, &s.TrustedProxies.CIDRs, 20}} {
		if !fl.Changed(l.flag) {
			continue
		}
		v, cleared := listValue(l.val)
		if len(v) > l.max {
			return nil, fmt.Errorf("--%s takes at most %d addresses or ranges", l.flag, l.max)
		}
		for _, x := range v {
			if err := checkIPv4Block(x); err != nil {
				return nil, fmt.Errorf("--%s %q: %w", l.flag, x, err)
			}
		}
		*l.dst = v
		note(l.flag, v, cleared)
	}
	for _, g := range []struct {
		flag string
		val  []string
		dst  *[]string
	}{{"block-countries", f.blockCountries, &s.Geo.BlockCountries}, {"allow-countries", f.allowCountries, &s.Geo.AllowCountries}} {
		if !fl.Changed(g.flag) {
			continue
		}
		v, cleared := listValue(g.val)
		if len(v) > 60 {
			return nil, fmt.Errorf("--%s takes at most 60 countries", g.flag)
		}
		for i, cc := range v {
			cc = strings.ToUpper(cc)
			if len(cc) != 2 || cc[0] < 'A' || cc[0] > 'Z' || cc[1] < 'A' || cc[1] > 'Z' {
				return nil, fmt.Errorf("--%s %q: use two-letter ISO 3166 country codes, such as NG or GB", g.flag, v[i])
			}
			v[i] = cc
		}
		*g.dst = v
		note(g.flag, v, cleared)
	}
	if fl.Changed("trust-cloudflare") {
		s.TrustedProxies.Preset = "none"
		if f.trustCloudflare {
			s.TrustedProxies.Preset = "cloudflare"
		}
		changes = append(changes, "trust Cloudflare "+strconv.FormatBool(f.trustCloudflare))
	}
	if fl.Changed("proxy-header") {
		switch {
		case f.proxyHeader == "" || strings.EqualFold(f.proxyHeader, "default"):
			s.TrustedProxies.Header = nil
			changes = append(changes, "proxy header default")
		default:
			i := slices.IndexFunc(proxyHeaders, func(h string) bool { return strings.EqualFold(h, f.proxyHeader) })
			if i < 0 {
				return nil, fmt.Errorf("--proxy-header %q: use %s", f.proxyHeader, strings.Join(proxyHeaders, ", "))
			}
			h := proxyHeaders[i]
			s.TrustedProxies.Header = &h
			changes = append(changes, "proxy header "+h)
		}
	}
	if fl.Changed("only-cloudflare") {
		s.CIDRPresets = slices.DeleteFunc(s.CIDRPresets, func(p string) bool { return p == "cloudflare" })
		if f.onlyCloudflare {
			s.CIDRPresets = append(s.CIDRPresets, "cloudflare")
		}
		changes = append(changes, "only Cloudflare "+strconv.FormatBool(f.onlyCloudflare))
	}
	return changes, nil
}

func ruleIDs(v []string, flag string) ([]int, error) {
	var ids []int
	for _, s := range v {
		for _, part := range strings.Split(s, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			n, err := strconv.Atoi(part)
			if err != nil || n <= 0 || n > 9999999 {
				return nil, fmt.Errorf("%s %q: a rule id is a number such as 942100 (see pantech lb waf-events)", flag, part)
			}
			ids = append(ids, n)
		}
	}
	return ids, nil
}

// pathRune is a character a WAF exclusion's path may hold.
func pathRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-._~/%:@!$&()*+,;=", r)
}

// parseExclusion reads PATH=ID,ID.
func parseExclusion(spec string) (api.LoadBalancerWAFExclusion, error) {
	path, ids, ok := strings.Cut(spec, "=")
	if !ok || !strings.HasPrefix(path, "/") || len(path) > 128 || ids == "" {
		return api.LoadBalancerWAFExclusion{}, fmt.Errorf("--exclude %q: write PATH=ID,ID with a path starting with /, e.g. /api/upload=942100,942200", spec)
	}
	for _, r := range path {
		if !pathRune(r) {
			return api.LoadBalancerWAFExclusion{}, fmt.Errorf("--exclude %q: the path may hold letters, digits and -._~/%%:@!$&()*+,;= only", spec)
		}
	}
	list, err := ruleIDs([]string{ids}, "--exclude")
	if err != nil {
		return api.LoadBalancerWAFExclusion{}, err
	}
	if len(list) > 50 {
		return api.LoadBalancerWAFExclusion{}, fmt.Errorf("--exclude %q: at most 50 rules a path", spec)
	}
	return api.LoadBalancerWAFExclusion{PathPrefix: path, RuleIDs: list}, nil
}

// parseRateLimit reads path=/login,requests=10,window=60,key=ip,action=429.
func parseRateLimit(spec string) (api.LoadBalancerRateLimit, error) {
	var r api.LoadBalancerRateLimit
	bad := func(why string) (api.LoadBalancerRateLimit, error) {
		return api.LoadBalancerRateLimit{}, fmt.Errorf("--rate-limit %q: %s\nWrite it as 'path=/login,requests=10,window=60,key=ip,action=429' (path, key and action are optional)", spec, why)
	}
	seen := map[string]bool{}
	for _, part := range strings.Split(spec, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			return bad(fmt.Sprintf("%q is not key=value", part))
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		if seen[k] {
			return bad(k + " is given twice")
		}
		seen[k] = true
		switch k {
		case "path":
			if !strings.HasPrefix(v, "/") || len(v) > 128 {
				return bad("path starts with / and is at most 128 characters")
			}
			r.PathPrefix = &v
		case "requests":
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > 100000 {
				return bad("requests is 1 to 100000")
			}
			r.Requests = n
		case "window":
			n, err := strconv.Atoi(v)
			if err != nil {
				d, derr := time.ParseDuration(v)
				if derr != nil || d%time.Second != 0 {
					return bad("window is whole seconds, such as 60 or 1m")
				}
				n = int(d / time.Second)
			}
			if n < 1 || n > 3600 {
				return bad("window is 1 to 3600 seconds")
			}
			r.WindowSeconds = n
		case "key":
			if v != "ip" && v != "ip_path" {
				return bad("key is ip or ip_path")
			}
			r.Key = v
		case "action":
			if v != "429" && v != "deny" {
				return bad("action is 429 or deny")
			}
			r.Action = v
		default:
			return bad("unknown key " + k)
		}
	}
	if r.Requests == 0 || r.WindowSeconds == 0 {
		return bad("requests and window are required")
	}
	return r, nil
}

// checkIPv4Block accepts an IPv4 address or CIDR block.
func checkIPv4Block(v string) error {
	if ip := net.ParseIP(v); ip != nil {
		if ip.To4() == nil {
			return errors.New("IPv4 only")
		}
		return nil
	}
	ip, _, err := net.ParseCIDR(v)
	if err != nil || ip.To4() == nil {
		return errors.New("give an IPv4 address (203.0.113.4) or range (203.0.113.0/24)")
	}
	return nil
}

func newLBWAFEventsCmd(a *app) *cobra.Command {
	var action, ip, since, until, cursor string
	var rule, limit int
	cmd := &cobra.Command{
		Use:   "waf-events <load balancer>",
		Short: "List requests the WAF's rules matched, newest first",
		Long: `List requests the WAF's rules matched, newest first, kept for 7 days. Use it
to tune the WAF: in detect mode nothing is refused, so every match here is
something block mode would refuse. A rule that matches your own traffic can be
switched off with "pantech lb security set --disable-rule" or, under one path,
--exclude.

Events hold visitors' addresses and request URLs, so an API key needs the write
scope to read them.`,
		Example: `  pantech lb waf-events web
  pantech lb waf-events web --action blocked --since 2026-12-27T00:00:00Z
  pantech lb waf-events web --rule 942100 --ip 203.0.113.4`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			q := url.Values{}
			if action != "" {
				if action != "blocked" && action != "detected" {
					return &usageError{fmt.Errorf("--action %q: use blocked or detected", action), cmd}
				}
				q.Set("action", action)
			}
			if rule != 0 {
				if rule < 0 {
					return &usageError{errors.New("--rule is a rule id such as 942100"), cmd}
				}
				q.Set("rule_id", strconv.Itoa(rule))
			}
			if ip != "" {
				if net.ParseIP(ip) == nil {
					return &usageError{fmt.Errorf("--ip %q is not an IP address", ip), cmd}
				}
				q.Set("client_ip", ip)
			}
			for _, t := range []struct{ flag, v, key string }{{"since", since, "since"}, {"until", until, "until"}} {
				if t.v == "" {
					continue
				}
				if _, err := time.Parse(time.RFC3339, t.v); err != nil {
					return &usageError{fmt.Errorf("--%s %q is not an RFC 3339 time such as 2026-12-27T09:00:00Z", t.flag, t.v), cmd}
				}
				q.Set(t.key, t.v)
			}
			if limit < 1 || limit > 200 {
				return &usageError{errors.New("--limit is 1 to 200"), cmd}
			}
			q.Set("limit", strconv.Itoa(limit))
			if cursor != "" {
				q.Set("cursor", cursor)
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveLoadBalancer(cmd, c, args[0])
			if err != nil {
				return err
			}
			var page api.Page[api.WAFEvent]
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodGet, Path: "/load-balancers/" + url.PathEscape(id) + "/waf-events", Query: q}, &page)
			if err != nil {
				return withHint(err, lbSecurityHints)
			}
			if a.out.JSON {
				a.out.RawJSON(res.Body)
				return nil
			}
			if a.out.Quiet {
				for _, e := range page.Data {
					a.out.Line("%s", e.ID)
				}
				return nil
			}
			if len(page.Data) == 0 {
				a.out.Note("No WAF events match.")
				return nil
			}
			rows := make([][]string, len(page.Data))
			for i, e := range page.Data {
				rows[i] = []string{output.When(e.OccurredAt), a.out.State(e.Action), strconv.Itoa(e.RuleID), e.Severity, output.Or(e.ClientIP), e.URI, e.Message}
			}
			a.out.Table([]string{"time", "action", "rule", "severity", "client", "request", "message"}, rows)
			if page.NextCursor != nil && *page.NextCursor != "" {
				a.out.Next("More", "pantech lb waf-events "+args[0]+" --cursor "+*page.NextCursor)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&action, "action", "", "blocked or detected")
	f.IntVar(&rule, "rule", 0, "only this rule id, e.g. 942100")
	f.StringVar(&ip, "ip", "", "only this visitor address")
	f.StringVar(&since, "since", "", "from this time, RFC 3339")
	f.StringVar(&until, "until", "", "until this time, RFC 3339")
	f.IntVar(&limit, "limit", 50, "events to show, 1 to 200")
	f.StringVar(&cursor, "cursor", "", "the next page, from a previous run")
	completeFlag(cmd, "action", "blocked", "detected")
	return cmd
}

func newIPPresetsCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "ip-presets",
		Short: "Show managed lists of address ranges, such as Cloudflare's",
		Long: `Managed lists of address ranges that Pantech keeps current, for security group
rules (pantech security-groups rules add --source-preset cloudflare) and load
balancer security (--trust-cloudflare, --only-cloudflare).`,
	}
	get := &cobra.Command{
		Use:       "get <preset>",
		Aliases:   []string{"show"},
		Short:     "List a preset's current ranges (presets: cloudflare)",
		Example:   "  pantech ip-presets get cloudflare",
		Args:      cobra.ExactArgs(1),
		ValidArgs: []string{"cloudflare"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if args[0] != "cloudflare" {
				return &usageError{fmt.Errorf("unknown preset %q: the presets are: cloudflare", args[0]), cmd}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			var p api.IPPreset
			if ok, err := getOne(a, cmd, c, "/ip-presets/"+url.PathEscape(args[0]), &p); !ok {
				return err
			}
			if a.out.Quiet {
				for _, cidr := range p.CIDRs {
					a.out.Line("%s", cidr)
				}
				return nil
			}
			a.out.Print(output.Detail{
				Title: p.Name,
				Sections: [][]output.Pair{
					{{"Ranges", joinOr(p.CIDRs, "none")}},
					{{"Updated", output.When(p.UpdatedAt)}, {"Published at", p.Source}},
				},
			})
			return nil
		},
	}
	cmd.AddCommand(get)
	return cmd
}
