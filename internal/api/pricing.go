package api

// PricingAmount is one priced figure, or why it could not be priced.
type PricingAmount struct {
	Priced         bool    `json:"priced"`
	AmountMinor    *int64  `json:"amount_minor"`
	UnpricedReason *string `json:"unpriced_reason"`
}

// RateCard is every published price, before VAT.
type RateCard struct {
	NominalMonthHours  int  `json:"nominal_month_hours"`
	VATRateBasisPoints int  `json:"vat_rate_basis_points"`
	PricesIncludeVAT   bool `json:"prices_include_vat"`
	Meters             []struct {
		Meter             string `json:"meter"`
		Product           string `json:"product"`
		Name              string `json:"name"`
		Kind              string `json:"kind"`
		ReferenceQuantity int64  `json:"reference_quantity"`
		ReferenceUnit     string `json:"reference_unit"`
		Prices            []struct {
			Currency              string `json:"currency"`
			Priced                bool   `json:"priced"`
			ReferenceAmountMinor  *int64 `json:"reference_amount_minor"`
			ReferenceAmountMicros *int64 `json:"reference_amount_micros"`
		} `json:"prices"`
	} `json:"meters"`
	Plans []struct {
		Slug     string `json:"slug"`
		Name     string `json:"name"`
		VCPU     int    `json:"vcpu"`
		MemoryMB int    `json:"memory_mb"`
		DiskGB   int    `json:"disk_gb"`
		Prices   []struct {
			Currency                   string        `json:"currency"`
			Server                     PricingAmount `json:"server"`
			ServerWithoutPublicAddress PricingAmount `json:"server_without_public_address"`
			KubernetesNode             PricingAmount `json:"kubernetes_node"`
		} `json:"prices"`
	} `json:"plans"`
	DNSFreeZones int `json:"dns_free_zones"`
}

// PricingEstimateRequest is POST /pricing/estimate's body. A --file is read
// into it with unknown fields refused, so a mistyped field is an error and
// not a line silently left out.
type PricingEstimateRequest struct {
	Currency           string                 `json:"currency"`
	Machines           []EstimateMachine      `json:"machines,omitempty"`
	ExtraStorageGB     *int                   `json:"extra_storage_gb,omitempty"`
	NetworkCount       *int                   `json:"network_count,omitempty"`
	SnapshotGB         *int                   `json:"snapshot_gb,omitempty"`
	ObjectStorage      *EstimateObjectStorage `json:"object_storage,omitempty"`
	Databases          []EstimateDatabase     `json:"databases,omitempty"`
	LoadBalancers      []EstimateLoadBalancer `json:"load_balancers,omitempty"`
	PublicIPCount      *int                   `json:"public_ip_count,omitempty"`
	DNSZoneCount       *int                   `json:"dns_zone_count,omitempty"`
	KubernetesClusters []EstimateCluster      `json:"kubernetes_clusters,omitempty"`
	Functions          *EstimateFunctions     `json:"functions,omitempty"`
	IncludeVAT         bool                   `json:"include_vat,omitempty"`
}

type EstimateMachine struct {
	PlanSlug     string `json:"plan_slug"`
	Quantity     int    `json:"quantity"`
	RunningHours int    `json:"running_hours"`
	Placement    string `json:"placement,omitempty"`
}

type EstimateObjectStorage struct {
	StorageGB     int64 `json:"storage_gb"`
	EgressGB      int64 `json:"egress_gb"`
	WriteRequests int64 `json:"write_requests"`
	ReadRequests  int64 `json:"read_requests"`
}

type EstimateDatabase struct {
	PlanSlug         string `json:"plan_slug"`
	Quantity         int    `json:"quantity"`
	RunningHours     int    `json:"running_hours"`
	StorageGB        int    `json:"storage_gb,omitempty"`
	Standby          bool   `json:"standby,omitempty"`
	ConnectionPooler bool   `json:"connection_pooler,omitempty"`
	PublicEndpoint   bool   `json:"public_endpoint,omitempty"`
}

type EstimateLoadBalancer struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}

type EstimateCluster struct {
	NodePlanSlug   string `json:"node_plan_slug"`
	NodeCount      int    `json:"node_count"`
	RunningHours   int    `json:"running_hours"`
	PublicEndpoint bool   `json:"public_endpoint,omitempty"`
}

type EstimateFunctions struct {
	Requests  int64 `json:"requests"`
	GBSeconds int64 `json:"gb_seconds"`
}

// EstimateFlat is a line priced as one figure (extra storage, networks,
// snapshot storage).
type EstimateFlat struct {
	Requested      int     `json:"requested"`
	Priced         bool    `json:"priced"`
	UnpricedReason *string `json:"unpriced_reason"`
	AmountMinor    *int64  `json:"amount_minor"`
}

// PricingEstimate is a month's estimate for the request's lines.
type PricingEstimate struct {
	Currency string `json:"currency"`
	Machines []struct {
		PlanSlug                  string  `json:"plan_slug"`
		Quantity                  int     `json:"quantity"`
		RunningHours              int     `json:"running_hours"`
		Priced                    bool    `json:"priced"`
		UnpricedReason            *string `json:"unpriced_reason"`
		TotalMonthlyEstimateMinor *int64  `json:"total_monthly_estimate_minor"`
	} `json:"machines"`
	ExtraStorageGB *EstimateFlat `json:"extra_storage_gb"`
	Networks       *EstimateFlat `json:"networks"`
	SnapshotGB     *EstimateFlat `json:"snapshot_gb"`
	ObjectStorage  *struct {
		Total PricingAmount `json:"total"`
	} `json:"object_storage"`
	Databases []struct {
		PlanSlug     string        `json:"plan_slug"`
		Quantity     int           `json:"quantity"`
		RunningHours int           `json:"running_hours"`
		StorageGB    int           `json:"storage_gb"`
		Total        PricingAmount `json:"total"`
	} `json:"databases"`
	LoadBalancers []struct {
		Kind  string        `json:"kind"`
		Count int           `json:"count"`
		Total PricingAmount `json:"total"`
	} `json:"load_balancers"`
	PublicIPs *struct {
		Count int           `json:"count"`
		Total PricingAmount `json:"total"`
	} `json:"public_ips"`
	DNSZones *struct {
		Count         int           `json:"count"`
		FreeZones     int           `json:"free_zones"`
		BillableZones int           `json:"billable_zones"`
		Total         PricingAmount `json:"total"`
	} `json:"dns_zones"`
	KubernetesClusters []struct {
		NodePlanSlug string        `json:"node_plan_slug"`
		NodeCount    int           `json:"node_count"`
		RunningHours int           `json:"running_hours"`
		Total        PricingAmount `json:"total"`
	} `json:"kubernetes_clusters"`
	Functions *struct {
		Requests  int64         `json:"requests"`
		GBSeconds int64         `json:"gb_seconds"`
		Total     PricingAmount `json:"total"`
	} `json:"functions"`
	PricingComplete     bool  `json:"pricing_complete"`
	PricedSubtotalMinor int64 `json:"priced_subtotal_minor"`
	UnpricedLines       []struct {
		Line   string `json:"line"`
		Reason string `json:"reason"`
	} `json:"unpriced_lines"`
	VAT *struct {
		RateBasisPoints int   `json:"rate_basis_points"`
		AmountMinor     int64 `json:"amount_minor"`
	} `json:"vat"`
	TotalMinor *int64 `json:"total_minor"`
}
