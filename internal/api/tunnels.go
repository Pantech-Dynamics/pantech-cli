package api

// Tunnel is a public HTTPS address, <name>.<tunnel domain>, served from a
// port on the customer's own machine by the pantech-tunnel client.
type Tunnel struct {
	ID               string             `json:"id"`
	Name             string             `json:"name"`
	Hostname         string             `json:"hostname"`
	URL              string             `json:"url"`
	Description      string             `json:"description"`
	Status           string             `json:"status"`
	TakedownReason   *string            `json:"takedown_reason"`
	Connections      []TunnelConnection `json:"connections"`
	LastSeenAt       *string            `json:"last_seen_at"`
	TrafficThisMonth TunnelTraffic      `json:"traffic_this_month"`
	CustomDomains    []struct {
		ID       string `json:"id"`
		Hostname string `json:"hostname"`
		Status   string `json:"status"`
		Serving  bool   `json:"serving"`
	} `json:"custom_domains"`
	RunCommand string  `json:"run_command"`
	CreatedAt  *string `json:"created_at"`
}

type TunnelConnection struct {
	Edge          string  `json:"edge"`
	ClientVersion *string `json:"client_version"`
	OS            *string `json:"os"`
	Arch          *string `json:"arch"`
	ClientAddress *string `json:"client_address"`
	ConnectedAt   *string `json:"connected_at"`
}

type TunnelTraffic struct {
	BytesIn  int64 `json:"bytes_in"`
	BytesOut int64 `json:"bytes_out"`
	Requests int64 `json:"requests"`
}

// TunnelDomain is a host name of the customer's own that a tunnel serves,
// once its two DNS records are found and a certificate is attached.
type TunnelDomain struct {
	ID       string `json:"id"`
	TunnelID string `json:"tunnel_id"`
	Hostname string `json:"hostname"`
	Status   string `json:"status"`
	Serving  bool   `json:"serving"`
	Records  []struct {
		Type  string `json:"type"`
		Name  string `json:"name"`
		Value string `json:"value"`
		Found bool   `json:"found"`
	} `json:"records"`
	CertificateID          *string `json:"certificate_id"`
	VerifiedAt             *string `json:"verified_at"`
	VerificationDeadlineAt *string `json:"verification_deadline_at"`
	CreatedAt              *string `json:"created_at"`
}

// TunnelCredential is what the pantech-tunnel client signs in with. Its
// secret is never part of it: see CreatedTunnelCredential.
type TunnelCredential struct {
	ID                  string  `json:"id"`
	Name                string  `json:"name"`
	Status              string  `json:"status"`
	EnrollmentExpiresAt *string `json:"enrollment_expires_at"`
	LastUsedAt          *string `json:"last_used_at"`
	CreatedAt           *string `json:"created_at"`
	RevokedAt           *string `json:"revoked_at"`
}

// CreatedTunnelCredential is the one answer that carries a credential's
// secret (ptc_…) or, with enrollment, a one-time login code.
type CreatedTunnelCredential struct {
	TunnelCredential
	Secret         *string `json:"secret"`
	EnrollmentCode *string `json:"enrollment_code"`
	LoginCommand   string  `json:"login_command"`
}

// TunnelSummary is the organization's tunnel usage this month against the
// free tier, and where to download the client.
type TunnelSummary struct {
	Domain            string  `json:"domain"`
	ClientDownloadURL *string `json:"client_download_url"`
	PeriodStart       *string `json:"period_start"`
	PeriodEnd         *string `json:"period_end"`
	Tunnels           int     `json:"tunnels"`
	FreeTunnels       int     `json:"free_tunnels"`
	BillableTunnels   int     `json:"billable_tunnels"`
	MaxTunnels        int     `json:"max_tunnels"`
	DataBytes         int64   `json:"data_bytes"`
	FreeDataBytes     int64   `json:"free_data_bytes"`
	BillableDataBytes int64   `json:"billable_data_bytes"`
	DataCapped        bool    `json:"data_capped"`
	Interstitial      bool    `json:"interstitial"`
	Prices            *struct {
		Currency                string `json:"currency"`
		ExtraTunnelMonthlyMinor int64  `json:"extra_tunnel_monthly_minor"`
		DataPerGBMicros         int64  `json:"data_per_gb_micros"`
	} `json:"prices"`
}
