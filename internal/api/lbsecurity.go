package api

// LoadBalancerSecurity is an https appliance load balancer's security
// settings. PUT replaces them whole: in a request anything left out is off,
// so a change is made by reading them, changing them and writing them back.
// Every field is omitted when empty, which the API reads as off.
type LoadBalancerSecurity struct {
	WAF            LoadBalancerWAF            `json:"waf,omitzero"`
	RateLimits     []LoadBalancerRateLimit    `json:"rate_limits,omitempty"`
	IPAllow        []string                   `json:"ip_allow,omitempty"`
	IPDeny         []string                   `json:"ip_deny,omitempty"`
	Geo            LoadBalancerGeo            `json:"geo,omitzero"`
	TrustedProxies LoadBalancerTrustedProxies `json:"trusted_proxies,omitzero"`
	CIDRPresets    []string                   `json:"cidr_presets,omitempty"`
}

type LoadBalancerWAF struct {
	Mode               string                     `json:"mode,omitempty"`
	Paranoia           int                        `json:"paranoia,omitempty"`
	FailClosed         bool                       `json:"fail_closed,omitempty"`
	BodyInspectLimitKB int                        `json:"body_inspect_limit_kb,omitempty"`
	DisabledRuleIDs    []int                      `json:"disabled_rule_ids,omitempty"`
	Exclusions         []LoadBalancerWAFExclusion `json:"exclusions,omitempty"`
}

type LoadBalancerWAFExclusion struct {
	PathPrefix string `json:"path_prefix"`
	RuleIDs    []int  `json:"rule_ids"`
}

type LoadBalancerRateLimit struct {
	PathPrefix    *string `json:"path_prefix,omitempty"`
	Requests      int     `json:"requests"`
	WindowSeconds int     `json:"window_seconds"`
	Key           string  `json:"key,omitempty"`
	Action        string  `json:"action,omitempty"`
}

type LoadBalancerGeo struct {
	BlockCountries []string `json:"block_countries,omitempty"`
	AllowCountries []string `json:"allow_countries,omitempty"`
}

type LoadBalancerTrustedProxies struct {
	Preset string   `json:"preset,omitempty"`
	CIDRs  []string `json:"cidrs,omitempty"`
	Header *string  `json:"header,omitempty"`
}

// LoadBalancerWAFStatus is what the WAF engine last looked like.
type LoadBalancerWAFStatus struct {
	State           string  `json:"state"`
	ReportedAt      *string `json:"reported_at"`
	EngineDownSince *string `json:"engine_down_since"`
}

// LoadBalancerAppliance is an appliance load balancer's VM.
type LoadBalancerAppliance struct {
	VCPU       int  `json:"vcpu"`
	MemoryMB   int  `json:"memory_mb"`
	WAFCapable bool `json:"waf_capable"`
}

// WAFEvent is one request the WAF's rules matched.
type WAFEvent struct {
	ID         string  `json:"id"`
	OccurredAt *string `json:"occurred_at"`
	RuleID     int     `json:"rule_id"`
	Severity   string  `json:"severity"`
	Message    string  `json:"message"`
	URI        string  `json:"uri"`
	ClientIP   *string `json:"client_ip"`
	Action     string  `json:"action"`
	RequestID  *string `json:"request_id"`
}

// IPPreset is a managed list of address ranges, such as Cloudflare's.
type IPPreset struct {
	Name      string   `json:"name"`
	CIDRs     []string `json:"cidrs"`
	UpdatedAt *string  `json:"updated_at"`
	Source    string   `json:"source"`
}
