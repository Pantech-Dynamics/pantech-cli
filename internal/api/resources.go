package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
)

type SSHAccessGrant struct {
	ID         string  `json:"id"`
	InstanceID string  `json:"instance_id"`
	Status     string  `json:"status"`
	Host       *string `json:"host"`
	Port       *int    `json:"port"`
	ExpiresAt  *string `json:"expires_at"`
}

type SecurityGroupRule struct {
	Direction string `json:"direction"`
	Protocol  string `json:"protocol"`
	PortRange string `json:"port_range"`
	CIDR      string `json:"cidr"`
	// SourcePreset is "cloudflare" for an ingress rule from a managed list
	// of ranges, kept current by the platform; empty for a rule you wrote.
	SourcePreset string `json:"source_preset,omitempty"`
}

type SecurityGroup struct {
	ID            string              `json:"id"`
	Name          string              `json:"name"`
	Rules         []SecurityGroupRule `json:"rules"`
	DesiredState  string              `json:"desired_state"`
	ObservedState string              `json:"observed_state"`
	CreatedAt     *string             `json:"created_at"`
}

type Volume struct {
	ID                   string  `json:"id"`
	Name                 string  `json:"name"`
	SizeGB               int     `json:"size_gb"`
	DiskOfferingSlug     string  `json:"disk_offering_slug"`
	StorageType          *string `json:"storage_type"`
	Region               *string `json:"region"`
	Zone                 *string `json:"zone"`
	AttachedInstanceID   *string `json:"attached_instance_id"`
	AttachedInstanceName *string `json:"attached_instance_name"`
	MountPoint           *string `json:"mount_point"`
	DesiredState         string  `json:"desired_state"`
	ObservedState        string  `json:"observed_state"`
	CreatedAt            *string `json:"created_at"`
}

type Snapshot struct {
	ID                 string  `json:"id"`
	Name               string  `json:"name"`
	InstanceID         *string `json:"instance_id"`
	SourceInstanceName *string `json:"source_instance_name"`
	VolumeID           *string `json:"volume_id"`
	VolumeName         *string `json:"volume_name"`
	DatabaseID         *string `json:"database_id"`
	Region             *string `json:"region"`
	Trigger            string  `json:"trigger"`
	SizeBytes          int64   `json:"size_bytes"`
	DesiredState       string  `json:"desired_state"`
	ObservedState      string  `json:"observed_state"`
	CreatedAt          *string `json:"created_at"`
}

type Network struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	CIDR          string  `json:"cidr"`
	Region        *string `json:"region"`
	Zone          *string `json:"zone"`
	InstanceCount *int    `json:"instance_count"`
	DesiredState  string  `json:"desired_state"`
	ObservedState string  `json:"observed_state"`
	CreatedAt     *string `json:"created_at"`
}

type Subnet struct {
	ID            string  `json:"id"`
	NetworkID     string  `json:"network_id"`
	Name          string  `json:"name"`
	CIDR          string  `json:"cidr"`
	Zone          *string `json:"zone"`
	ObservedState string  `json:"observed_state"`
}

type PublicIP struct {
	ID            string  `json:"id"`
	NetworkID     string  `json:"network_id"`
	NetworkName   *string `json:"network_name"`
	Purpose       string  `json:"purpose"`
	Address       *string `json:"address"`
	InstanceID    *string `json:"instance_id"`
	InstanceName  *string `json:"instance_name"`
	Region        *string `json:"region"`
	Zone          *string `json:"zone"`
	DesiredState  string  `json:"desired_state"`
	ObservedState string  `json:"observed_state"`
	// InSync is false while an attach or detach has not reached the address.
	InSync    *bool   `json:"in_sync"`
	CreatedAt *string `json:"created_at"`
}

// Applying reports whether a change has not reached the resource yet:
// in_sync is false. A missing in_sync is taken as in sync.
func Applying(inSync *bool) bool { return inSync != nil && !*inSync }

// Detached reports whether a static_nat address is held without a VM.
func (p *PublicIP) Detached() bool {
	return p.Purpose == "static_nat" && firstNonEmpty(p.InstanceID, p.InstanceName) == ""
}

func firstNonEmpty(ss ...*string) string {
	for _, s := range ss {
		if s != nil && *s != "" {
			return *s
		}
	}
	return ""
}

type LoadBalancerMember struct {
	InstanceID    string  `json:"instance_id"`
	InstanceName  *string `json:"instance_name"`
	DesiredState  string  `json:"desired_state"`
	ObservedState string  `json:"observed_state"`
}

type LoadBalancer struct {
	ID              string               `json:"id"`
	Name            string               `json:"name"`
	ZoneID          string               `json:"zone_id"`
	Kind            string               `json:"kind"`
	PublicIPID      string               `json:"public_ip_id"`
	PublicIPAddress *string              `json:"public_ip_address"`
	NetworkID       *string              `json:"network_id"`
	SubnetID        string               `json:"subnet_id"`
	Protocol        string               `json:"protocol"`
	Algorithm       string               `json:"algorithm"`
	PublicPort      int                  `json:"public_port"`
	PrivatePort     int                  `json:"private_port"`
	CIDRList        []string             `json:"cidr_list"`
	Members         []LoadBalancerMember `json:"members"`
	// CertificateID, TLSPolicy and RedirectHTTP are set for an https listener.
	CertificateID                *string `json:"certificate_id"`
	CertificateFingerprintSHA256 *string `json:"certificate_fingerprint_sha256"`
	TLSPolicy                    *string `json:"tls_policy"`
	RedirectHTTP                 bool    `json:"redirect_http"`
	DesiredState                 string  `json:"desired_state"`
	ObservedState                string  `json:"observed_state"`
	InSync                       *bool   `json:"in_sync"`
	CreatedAt                    *string `json:"created_at"`
	// Appliance, Security and WAFStatus: an appliance load balancer's VM,
	// its security settings (https appliances) and its WAF engine's state.
	Appliance *LoadBalancerAppliance `json:"appliance"`
	Security  *LoadBalancerSecurity  `json:"security"`
	WAFStatus *LoadBalancerWAFStatus `json:"waf_status"`
}

type KubernetesVersion struct {
	ID          string `json:"id"`
	ZoneID      string `json:"zone_id"`
	Version     string `json:"version"`
	Status      string `json:"status"`
	MinCPU      int    `json:"min_cpu"`
	MinMemoryMB int    `json:"min_memory_mb"`
}

// KubernetesVersionList is the versions list: not paged, with the zones
// that offer 3 control nodes.
type KubernetesVersionList struct {
	Data      []KubernetesVersion `json:"data"`
	HAZoneIDs []string            `json:"ha_zone_ids"`
}

type KubernetesAutoscaling struct {
	Enabled    bool `json:"enabled"`
	MinWorkers int  `json:"min_workers"`
	MaxWorkers int  `json:"max_workers"`
}

type KubernetesCluster struct {
	ID                  string  `json:"id"`
	Name                string  `json:"name"`
	ZoneID              string  `json:"zone_id"`
	KubernetesVersionID string  `json:"kubernetes_version_id"`
	KubernetesVersion   string  `json:"kubernetes_version"`
	NetworkID           *string `json:"network_id"`
	SubnetID            *string `json:"subnet_id"`
	NodePlanID          string  `json:"node_plan_id"`
	Node                struct {
		VCPU     int `json:"vcpu"`
		MemoryMB int `json:"memory_mb"`
		DiskGB   int `json:"disk_gb"`
	} `json:"node"`
	ControlNodes      int                   `json:"control_nodes"`
	Workers           int                   `json:"workers"`
	Nodes             int                   `json:"nodes"`
	DesiredState      string                `json:"desired_state"`
	ObservedState     string                `json:"observed_state"`
	InSync            *bool                 `json:"in_sync"`
	FailureCode       *string               `json:"failure_code"`
	FailureReason     *string               `json:"failure_reason"`
	AvailableUpgrades []KubernetesVersion   `json:"available_upgrades"`
	Autoscaling       KubernetesAutoscaling `json:"autoscaling"`
	APIAllowedCIDRs   []string              `json:"api_allowed_cidrs"`
	Endpoint          *string               `json:"endpoint"`
	VolumeStorageGB   int                   `json:"volume_storage_gb"`
	Kind              string                `json:"kind"`
	CNIPlugin         string                `json:"cni_plugin"`
	PodCIDR           string                `json:"pod_cidr"`
	ServiceCIDR       string                `json:"service_cidr"`
	EndpointAccess    string                `json:"endpoint_access"`
	CreatedAt         *string               `json:"created_at"`
}

type KubernetesNodePoolTaint struct {
	Key    string `json:"key"`
	Value  string `json:"value"`
	Effect string `json:"effect"`
}

type KubernetesNodePool struct {
	ID                 string                    `json:"id"`
	ClusterID          string                    `json:"cluster_id"`
	Name               string                    `json:"name"`
	NodePlanID         string                    `json:"node_plan_id"`
	Workers            int                       `json:"workers"`
	AutoscalingEnabled bool                      `json:"autoscaling_enabled"`
	MinWorkers         int                       `json:"min_workers"`
	MaxWorkers         int                       `json:"max_workers"`
	Labels             map[string]string         `json:"labels"`
	Taints             []KubernetesNodePoolTaint `json:"taints"`
	Status             string                    `json:"status"`
	ObservedWorkers    int                       `json:"observed_workers"`
	CreatedAt          *string                   `json:"created_at"`
}

type KubernetesAddon struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Status  string `json:"status"`
	Enabled bool   `json:"enabled"`
}

type DatabaseEngine struct {
	Engine      string `json:"engine"`
	DisplayName string `json:"display_name"`
	Port        int    `json:"port"`
	Versions    []struct {
		Version string   `json:"version"`
		EOLDate *string  `json:"eol_date"`
		Zones   []string `json:"zones"`
	} `json:"versions"`
	// Storage is the data disk sizes a new database may have, one entry per
	// zone where the engine can be created and storage is offered.
	Storage []DatabaseStorageOption `json:"storage"`
	// EvictionPolicies are the policies a Valkey database may use, and
	// DefaultEvictionPolicy the one it gets when none is asked for; empty
	// for the SQL engines.
	EvictionPolicies      []string `json:"eviction_policies"`
	DefaultEvictionPolicy *string  `json:"default_eviction_policy"`
}

// DatabaseStorageOption is one zone's allowed data disk sizes for an engine.
// MinGB 0 means the plan's disk_gb is the minimum; otherwise the minimum is
// the larger of the two. Above the minimum a size is a multiple of StepGB.
type DatabaseStorageOption struct {
	ZoneID               string  `json:"zone_id"`
	MinGB                int     `json:"min_gb"`
	MinIsPlanDisk        bool    `json:"min_is_plan_disk"`
	MaxGB                int     `json:"max_gb"`
	StepGB               int     `json:"step_gb"`
	PricePerGBMonthMinor *int64  `json:"price_per_gb_month_minor"`
	Currency             *string `json:"currency"`
}

type DatabaseAccessRule struct {
	CIDR     string `json:"cidr"`
	Protocol string `json:"protocol"`
	Port     int    `json:"port"`
}

type DatabaseEffectiveAccessRule struct {
	CIDR   string `json:"cidr"`
	Port   int    `json:"port"`
	Source string `json:"source"`
}

type DatabaseIgnoredSecurityGroupRule struct {
	SecurityGroupID string  `json:"security_group_id"`
	Direction       string  `json:"direction"`
	Protocol        string  `json:"protocol"`
	PortRange       *string `json:"port_range"`
	CIDR            string  `json:"cidr"`
	Reason          string  `json:"reason"`
}

type Database struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Engine string `json:"engine"`
	// EvictionPolicy and ConnectionURI are Valkey's only (null otherwise);
	// the URI carries the user name and never the password.
	EvictionPolicy                   *string                            `json:"eviction_policy"`
	ConnectionURI                    *string                            `json:"connection_uri"`
	Version                          string                             `json:"version"`
	Port                             int                                `json:"port"`
	PlanID                           string                             `json:"plan_id"`
	DataVolumeSizeGB                 int                                `json:"data_volume_size_gb"`
	PendingDataVolumeSizeGB          *int                               `json:"pending_data_volume_size_gb"`
	ZoneID                           string                             `json:"zone_id"`
	SubnetID                         *string                            `json:"subnet_id"`
	Hostname                         *string                            `json:"hostname"`
	PrivateIP                        *string                            `json:"private_ip"`
	AdminUsername                    string                             `json:"admin_username"`
	DesiredState                     string                             `json:"desired_state"`
	ObservedState                    string                             `json:"observed_state"`
	Generation                       int                                `json:"generation"`
	ObservedGeneration               int                                `json:"observed_generation"`
	AccessRules                      []DatabaseAccessRule               `json:"access_rules"`
	SecurityGroupIDs                 []string                           `json:"security_group_ids"`
	EffectiveAccessRules             []DatabaseEffectiveAccessRule      `json:"effective_access_rules"`
	IgnoredSecurityGroupRules        []DatabaseIgnoredSecurityGroupRule `json:"ignored_security_group_rules"`
	FailureCode                      *string                            `json:"failure_code"`
	CreatedAt                        *string                            `json:"created_at"`
	TLSRequired                      bool                               `json:"tls_required"`
	DeletionProtection               bool                               `json:"deletion_protection"`
	Tags                             map[string]string                  `json:"tags"`
	DiskTotalBytes                   *int64                             `json:"disk_total_bytes"`
	DiskUsedBytes                    *int64                             `json:"disk_used_bytes"`
	DiskAvailBytes                   *int64                             `json:"disk_avail_bytes"`
	DiskUsedPercent                  *int                               `json:"disk_used_percent"`
	DiskMetricsUpdatedAt             *string                            `json:"disk_metrics_updated_at"`
	PendingPlanID                    *string                            `json:"pending_plan_id"`
	TLSCertificateNotAfter           *string                            `json:"tls_certificate_not_after"`
	MaintenanceWindowDay             int                                `json:"maintenance_window_day"`
	MaintenanceWindowHourUTC         int                                `json:"maintenance_window_hour_utc"`
	AutoMinorVersionUpgrade          bool                               `json:"auto_minor_version_upgrade"`
	BackupWindowHourUTC              int                                `json:"backup_window_hour_utc"`
	BackupRetentionDays              int                                `json:"backup_retention_days"`
	PITREnabled                      bool                               `json:"pitr_enabled"`
	EarliestRestorableTime           *string                            `json:"earliest_restorable_time"`
	LatestRestorableTime             *string                            `json:"latest_restorable_time"`
	Encrypted                        bool                               `json:"encrypted"`
	KMSKeyID                         *string                            `json:"kms_key_id"`
	InitialDatabaseName              *string                            `json:"initial_database_name"`
	Charset                          *string                            `json:"charset"`
	Collation                        *string                            `json:"collation"`
	Timezone                         *string                            `json:"timezone"`
	EngineMetricsJSON                *string                            `json:"engine_metrics_json"`
	PrimaryDatabaseID                *string                            `json:"primary_database_id"`
	ReplicaRole                      string                             `json:"replica_role"`
	ReplicationLagMS                 *int64                             `json:"replication_lag_ms"`
	ReplicationDelaySeconds          int                                `json:"replication_delay_seconds"`
	HAEnabled                        bool                               `json:"ha_enabled"`
	StandbyZoneID                    *string                            `json:"standby_zone_id"`
	LastFailoverAt                   *string                            `json:"last_failover_at"`
	PoolingEnabled                   bool                               `json:"pooling_enabled"`
	PoolMode                         string                             `json:"pool_mode"`
	PoolSize                         int                                `json:"pool_size"`
	PooledPort                       *int                               `json:"pooled_port"`
	PooledHostname                   *string                            `json:"pooled_hostname"`
	StorageAutoscalingEnabled        bool                               `json:"storage_autoscaling_enabled"`
	MaxStorageGB                     *int                               `json:"max_storage_gb"`
	CustomPort                       *int                               `json:"custom_port"`
	PubliclyAccessible               bool                               `json:"publicly_accessible"`
	PublicEndpoint                   *string                            `json:"public_endpoint"`
	PrivateLinkEnabled               bool                               `json:"private_link_enabled"`
	ParameterGroupID                 *string                            `json:"parameter_group_id"`
	PendingReboot                    bool                               `json:"pending_reboot"`
	EnabledExtensions                []string                           `json:"enabled_extensions"`
	PerformanceInsightsEnabled       bool                               `json:"performance_insights_enabled"`
	PerformanceInsightsRetentionDays int                                `json:"performance_insights_retention_days"`
	AuditLoggingEnabled              bool                               `json:"audit_logging_enabled"`
	IAMAuthEnabled                   bool                               `json:"iam_auth_enabled"`
	BackupReplicationRegion          *string                            `json:"backup_replication_region"`
	AutoPauseMinutes                 int                                `json:"auto_pause_minutes"`
	PausedAt                         *string                            `json:"paused_at"`
}

type DatabaseOrderAccepted struct {
	OrderID          string  `json:"order_id"`
	DatabaseID       string  `json:"database_id"`
	Status           string  `json:"status"`
	OperationID      *string `json:"operation_id"`
	AmountMinor      int64   `json:"amount_minor"`
	Currency         string  `json:"currency"`
	AdminUsername    string  `json:"admin_username"`
	PasswordReturned bool    `json:"password_returned"`
	Password         *string `json:"password"`
}

type DatabasePasswordAccepted struct {
	Accepted
	PasswordReturned bool    `json:"password_returned"`
	Password         *string `json:"password"`
}

func ListAllRaw(ctx context.Context, c *Client, path string, query url.Values) ([]json.RawMessage, error) {
	return ListAll[json.RawMessage](ctx, c, path, query)
}

func Get(ctx context.Context, c *Client, path string, out any) ([]byte, error) {
	res, err := c.Do(ctx, Request{Method: http.MethodGet, Path: path}, out)
	if err != nil {
		return nil, err
	}
	return res.Body, nil
}

// Webhook is a URL Pantech sends the organization's events to. Its signing
// secret is never part of it: see WebhookWithSecret.
type Webhook struct {
	ID             string   `json:"id"`
	URL            string   `json:"url"`
	Description    string   `json:"description"`
	Events         []string `json:"events"`
	Enabled        bool     `json:"enabled"`
	DisabledReason *string  `json:"disabled_reason"`
	FailingSince   *string  `json:"failing_since"`
	CreatedAt      *string  `json:"created_at"`
	UpdatedAt      *string  `json:"updated_at"`
}

// WebhookWithSecret is a create or a secret rotation: Secret (whsec_…) is
// in that one response only, and null when a create is replayed.
type WebhookWithSecret struct {
	Webhook
	Secret *string `json:"secret"`
}

// WebhookDelivery is one event sent, or waiting to be sent, to one webhook.
type WebhookDelivery struct {
	ID             string  `json:"id"`
	WebhookID      string  `json:"webhook_id"`
	EventID        string  `json:"event_id"`
	EventType      string  `json:"event_type"`
	Status         string  `json:"status"`
	Attempts       int     `json:"attempts"`
	NextAttemptAt  *string `json:"next_attempt_at"`
	LastAttemptAt  *string `json:"last_attempt_at"`
	LastStatusCode *int    `json:"last_status_code"`
	LastError      *string `json:"last_error"`
	LastResponse   *string `json:"last_response"`
	LastDurationMS *int    `json:"last_duration_ms"`
	DeliveredAt    *string `json:"delivered_at"`
	CreatedAt      *string `json:"created_at"`
}

// WebhookDeliveryDetail is a delivery with the exact body sent.
type WebhookDeliveryDetail struct {
	WebhookDelivery
	Payload json.RawMessage `json:"payload"`
}

type WebhookEventType struct {
	Type        string `json:"type"`
	Resource    string `json:"resource"`
	Description string `json:"description"`
}
