package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// Pantech Migrate: connect another cloud account read-only, scan it, and plan
// its move to Pantech. Only what the CLI shows is here; --json prints the
// API's own body.

// CloudFailure is why a connection's check or a scan failed. Message says
// what to do about it.
type CloudFailure struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// CloudConnectionSetup is what the user runs in their own cloud to connect
// it: Access is federated (AWS, Google Cloud, Azure, Huawei Cloud) or agent.
// Template is the main setup file, in TemplateFormat (cloudformation,
// shell, markdown or agent); Files are further ones.
type CloudConnectionSetup struct {
	Access         string                   `json:"access"`
	IssuerURL      *string                  `json:"issuer_url"`
	Audience       *string                  `json:"audience"`
	Subject        string                   `json:"subject"`
	QuickCreateURL *string                  `json:"quick_create_url"`
	Template       string                   `json:"template"`
	TemplateFormat string                   `json:"template_format"`
	Files          []MigrationTerraformFile `json:"files"`
	Permissions    []string                 `json:"permissions"`
	Agent          *CloudAgentSetup         `json:"agent"`
}

// CloudAgentSetup is how to run the Pantech Migrate agent, for agent
// providers. EnrollCommand holds <ENROLLMENT_CODE> where the code goes.
type CloudAgentSetup struct {
	Image            string   `json:"image"`
	DownloadURL      *string  `json:"download_url"`
	TokenVariables   []string `json:"token_variables"`
	TokenHowTo       string   `json:"token_how_to"`
	EnrollCommand    string   `json:"enroll_command"`
	RunCommand       string   `json:"run_command"`
	ContainerCommand string   `json:"container_command"`
}

// CloudAgentStatus is a connection's enrolled agent.
type CloudAgentStatus struct {
	ID                  string  `json:"id"`
	Online              bool    `json:"online"`
	AgentVersion        string  `json:"agent_version"`
	Platform            string  `json:"platform"`
	LastSeenAt          *string `json:"last_seen_at"`
	CredentialExpiresAt *string `json:"credential_expires_at"`
}

// CloudConnection is a read-only link to another cloud account. Status is
// awaiting_role (federated: waiting for what the setup printed),
// awaiting_agent (agent providers), verifying, connected or failed.
type CloudConnection struct {
	ID                string               `json:"id"`
	Provider          string               `json:"provider"`
	Name              string               `json:"name"`
	Status            string               `json:"status"`
	Failure           *CloudFailure        `json:"failure"`
	RoleARN           *string              `json:"role_arn"`
	AWSAccountID      *string              `json:"aws_account_id"`
	ExternalAccountID *string              `json:"external_account_id"`
	Agent             *CloudAgentStatus    `json:"agent"`
	VerifiedAt        *string              `json:"verified_at"`
	CreatedAt         *string              `json:"created_at"`
	UpdatedAt         *string              `json:"updated_at"`
	Setup             CloudConnectionSetup `json:"setup"`
}

// Account is the source account: the AWS account, or what else the
// connection reached.
func (c *CloudConnection) Account() *string {
	if c.ExternalAccountID != nil && *c.ExternalAccountID != "" {
		return c.ExternalAccountID
	}
	return c.AWSAccountID
}

// CloudProvider is a cloud Pantech Migrate can connect.
type CloudProvider struct {
	Slug           string `json:"slug"`
	Name           string `json:"name"`
	Access         string `json:"access"`
	CostReadable   bool   `json:"cost_readable"`
	PeopleReadable bool   `json:"people_readable"`
	Available      bool   `json:"available"`
}

// CloudAgentEnrollment is a one-time enrollment code, shown once.
type CloudAgentEnrollment struct {
	Code          string `json:"code"`
	ExpiresAt     string `json:"expires_at"`
	EnrollCommand string `json:"enroll_command"`
}

// MigrationInviteResult is what happened to one person of a plan.
type MigrationInviteResult struct {
	Key      string  `json:"key"`
	Email    *string `json:"email"`
	Role     *string `json:"role"`
	Outcome  string  `json:"outcome"`
	Reason   *string `json:"reason"`
	InviteID *string `json:"invite_id"`
}

type CloudScanCounts struct {
	Instances          int `json:"instances"`
	Volumes            int `json:"volumes"`
	Networks           int `json:"networks"`
	Subnets            int `json:"subnets"`
	SecurityGroups     int `json:"security_groups"`
	PublicIPs          int `json:"public_ips"`
	LoadBalancers      int `json:"load_balancers"`
	Databases          int `json:"databases"`
	Buckets            int `json:"buckets"`
	Users              int `json:"users"`
	SSHKeys            int `json:"ssh_keys"`
	KubernetesClusters int `json:"kubernetes_clusters"`
}

func (c *CloudScanCounts) Total() int {
	return c.Instances + c.Volumes + c.Networks + c.Subnets + c.SecurityGroups + c.PublicIPs +
		c.LoadBalancers + c.Databases + c.Buckets + c.Users + c.SSHKeys + c.KubernetesClusters
}

type CloudCostMonth struct {
	Month       string `json:"month"`
	AmountMinor int64  `json:"amount_minor"`
}

// CloudCost is the source account's whole bill, every service.
type CloudCost struct {
	Currency            string           `json:"currency"`
	AverageMonthlyMinor int64            `json:"average_monthly_minor"`
	Months              []CloudCostMonth `json:"months"`
}

// CloudScan is one read of a connected account. Status is queued, running,
// succeeded or failed. Inventory is only there with include=inventory:
// one list of objects per kind.
type CloudScan struct {
	ID           string                                  `json:"id"`
	ConnectionID string                                  `json:"connection_id"`
	Runner       string                                  `json:"runner"`
	Status       string                                  `json:"status"`
	Failure      *CloudFailure                           `json:"failure"`
	CreatedAt    *string                                 `json:"created_at"`
	StartedAt    *string                                 `json:"started_at"`
	FinishedAt   *string                                 `json:"finished_at"`
	Provider     *string                                 `json:"provider"`
	AWSAccountID *string                                 `json:"aws_account_id"`
	External     *string                                 `json:"external_account_id"`
	Regions      []string                                `json:"regions"`
	Counts       *CloudScanCounts                        `json:"counts"`
	Cost         *CloudCost                              `json:"cost"`
	Warnings     []string                                `json:"warnings"`
	Truncated    []string                                `json:"truncated"`
	Security     *CloudSecurityFindings                  `json:"security_findings"`
	Inventory    map[string][]map[string]json.RawMessage `json:"inventory"`
}

// CloudSecurityFindings is the source cloud's own security findings on the
// scanned servers: finding types and counts only. Null when not read; the
// scan's warnings then say why.
type CloudSecurityFindings struct {
	Source   string `json:"source"`
	Findings []struct {
		Type      string `json:"type"`
		Count     int    `json:"count"`
		Instances int    `json:"instances"`
	} `json:"findings"`
}

// CloudInstanceUsage is a scanned server's CPU, network and disk use over
// the last WindowDays, from the source cloud's own monitoring. A figure the
// source does not report is nil, never estimated.
type CloudInstanceUsage struct {
	WindowDays            int      `json:"window_days"`
	Samples               int      `json:"samples"`
	CPUAveragePercent     *float64 `json:"cpu_average_percent"`
	CPUP95Percent         *float64 `json:"cpu_p95_percent"`
	NetworkOutBytesPerDay *int64   `json:"network_out_bytes_per_day"`
	NetworkInBytesPerDay  *int64   `json:"network_in_bytes_per_day"`
	DiskReadBytesPerDay   *int64   `json:"disk_read_bytes_per_day"`
	DiskWriteBytesPerDay  *int64   `json:"disk_write_bytes_per_day"`
	Source                string   `json:"source"`
}

func (s *CloudScan) Done() bool { return s.Status == "succeeded" || s.Status == "failed" }

type MigrationFlag struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	Blocking bool   `json:"blocking"`
}

type MigrationRule struct {
	Direction string  `json:"direction"`
	Protocol  string  `json:"protocol"`
	PortRange *string `json:"port_range"`
	CIDR      string  `json:"cidr"`
}

type MigrationListener struct {
	Protocol string `json:"protocol"`
	Port     int    `json:"port"`
}

// MigrationItemTarget is what an item becomes on Pantech; fields that do
// not apply to its kind are null or empty.
type MigrationItemTarget struct {
	PlanSlug      *string             `json:"plan_slug"`
	DiskGB        *int                `json:"disk_gb"`
	CIDR          *string             `json:"cidr"`
	NetworkKey    *string             `json:"network_key"`
	SubnetKey     *string             `json:"subnet_key"`
	InstanceKey   *string             `json:"instance_key"`
	Rules         []MigrationRule     `json:"rules"`
	Engine        *string             `json:"engine"`
	EngineVersion *string             `json:"engine_version"`
	StorageGB     *int                `json:"storage_gb"`
	Role          *string             `json:"role"`
	Email         *string             `json:"email"`
	PublicKey     *string             `json:"public_key"`
	Listeners     []MigrationListener `json:"listeners"`
	ImageSlug     *string             `json:"image_slug"`
	InviteID      *string             `json:"invite_id"`
	Bucket        *struct {
		Name      *string `json:"name"`
		SizeBytes *int64  `json:"size_bytes"`
	} `json:"bucket"`
	Kubernetes *struct {
		Version   *string `json:"version"`
		NodePools []struct {
			PlanSlug *string `json:"plan_slug"`
			Count    int     `json:"count"`
		} `json:"node_pools"`
	} `json:"kubernetes"`
}

type MigrationItemSource struct {
	ID        string  `json:"id"`
	Name      *string `json:"name"`
	Region    *string `json:"region"`
	Summary   string  `json:"summary"`
	VCPU      *int    `json:"vcpu"`
	MemoryMiB *int    `json:"memory_mib"`
	DiskGB    *int    `json:"disk_gb"`
}

// MigrationItem is one thing in the source account and its Pantech
// equivalent. Status is planned, excluded or unsupported.
type MigrationItem struct {
	Key    string              `json:"key"`
	Kind   string              `json:"kind"`
	Source MigrationItemSource `json:"source"`
	Status string              `json:"status"`
	Flags  []MigrationFlag     `json:"flags"`
	Target MigrationItemTarget `json:"target"`
}

// MigrationEstimate is Pantech's monthly price for the plan next to the
// source account's monthly bill, computed when read.
type MigrationEstimate struct {
	Currency            string   `json:"currency"`
	PantechPriced       bool     `json:"pantech_priced"`
	PantechMonthlyMinor *int64   `json:"pantech_monthly_minor"`
	Covers              []string `json:"covers"`
	NotCovered          []string `json:"not_covered"`
	SourceKnown         bool     `json:"source_known"`
	SourceMonthlyMinor  *int64   `json:"source_monthly_minor"`
	SourceCurrency      *string  `json:"source_currency"`
	SourceMonths        int      `json:"source_months"`
	SourceScope         string   `json:"source_scope"`
	// The planned servers' source machines at their provider's public
	// on-demand list price, in USD cents a month; nil unless SourceListPriced.
	SourceListPriced       bool   `json:"source_list_priced"`
	SourceListMonthlyMinor *int64 `json:"source_list_monthly_minor"`
	SourceListServers      int    `json:"source_list_servers"`
	SourceListUnpriced     int    `json:"source_list_unpriced"`
	// SourceListHiddenReason is pantech_not_cheaper when a list price was
	// found but is not given, because Pantech's estimate for the same
	// servers is not lower; nil when nothing was hidden.
	SourceListHiddenReason *string `json:"source_list_hidden_reason"`
	// SourceBillHiddenReason is pantech_not_cheaper when the source's bill
	// was read but is not given, because Pantech's estimate in the bill's
	// currency is not lower; then SourceMonthlyMinor is nil. Nil when
	// nothing was hidden.
	SourceBillHiddenReason *string `json:"source_bill_hidden_reason"`
}

type MigrationSummary struct {
	Planned     int            `json:"planned"`
	Excluded    int            `json:"excluded"`
	Unsupported int            `json:"unsupported"`
	ByKind      map[string]int `json:"by_kind"`
}

// Migration is a plan to move a scanned account to Pantech. Items and
// Estimate are null in a list.
type Migration struct {
	ID           string             `json:"id"`
	Name         string             `json:"name"`
	Region       string             `json:"region"`
	ConnectionID string             `json:"connection_id"`
	ScanID       string             `json:"scan_id"`
	Stage        string             `json:"stage"`
	Version      int                `json:"version"`
	Summary      MigrationSummary   `json:"summary"`
	Estimate     *MigrationEstimate `json:"estimate"`
	Items        []MigrationItem    `json:"items"`
	CreatedAt    *string            `json:"created_at"`
	UpdatedAt    *string            `json:"updated_at"`
	// RiskLevel is what Pantech's automatic review of the scanned resources
	// found: safe, review or high; nil for a plan made before plans were
	// reviewed. ReviewStatus is not_required, pending, approved or rejected.
	RiskLevel    *string               `json:"risk_level"`
	RiskReasons  []MigrationRiskReason `json:"risk_reasons"`
	ReviewStatus string                `json:"review_status"`
}

// MigrationRiskReason is one thing about the scanned resources that asked
// for a review. Message is safe to show as is.
type MigrationRiskReason struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Count   int    `json:"count"`
}

// MigrationProposal is an AI planner's proposal for a migration: which items
// to move, onto which plan, in which wave, and which to leave behind. It
// changes nothing until applied. Status is running, proposed, held (the
// migration needs a review by Pantech first), failed or applied.
type MigrationProposal struct {
	ID          string                 `json:"id"`
	MigrationID string                 `json:"migration_id"`
	Status      string                 `json:"status"`
	FailureCode *string                `json:"failure_code"`
	SafetyLevel string                 `json:"safety_level"`
	Proposal    *MigrationProposalPlan `json:"proposal"`
	CreatedAt   *string                `json:"created_at"`
	CompletedAt *string                `json:"completed_at"`
	AppliedAt   *string                `json:"applied_at"`
}

func (p *MigrationProposal) Done() bool { return p.Status != "running" }

// MigrationProposalPlan is a validated proposal; nil while running or after
// a failure. Savings are in minor units of Currency (USD).
type MigrationProposalPlan struct {
	Items                   []MigrationProposalItem `json:"items"`
	SafetySummary           string                  `json:"safety_summary"`
	Risks                   []string                `json:"risks"`
	CustomerQuestions       []string                `json:"customer_questions"`
	TotalMonthlySavingMinor int64                   `json:"total_monthly_saving_minor"`
	Currency                string                  `json:"currency"`
}

// MigrationProposalItem is what the proposal does with one item: move it
// (onto PantechPlanSlug, in Wave) or leave_behind (wave 0).
type MigrationProposalItem struct {
	ItemKey            string  `json:"item_key"`
	Action             string  `json:"action"`
	PantechPlanSlug    *string `json:"pantech_plan_slug"`
	Wave               int     `json:"wave"`
	DowntimeNote       string  `json:"downtime_note"`
	MonthlySavingMinor int64   `json:"monthly_saving_minor"`
}

type MigrationTerraformFile struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

type MigrationTerraform struct {
	Files []MigrationTerraformFile `json:"files"`
}

// MigratePollInterval is how often a connection check or a scan is asked
// after. Tests shorten it.
var MigratePollInterval = 3 * time.Second

// MigrateFailed is a connection check or a scan that finished, but failed.
type MigrateFailed struct {
	What    string // "scan", "connection check"
	ID      string
	Failure *CloudFailure
}

func (e *MigrateFailed) Error() string {
	if e.Failure == nil {
		return fmt.Sprintf("the %s of %s failed", e.What, e.ID)
	}
	msg := e.Failure.Message
	if msg == "" {
		msg = e.Failure.Code
	}
	return fmt.Sprintf("the %s of %s failed: %s\n(%s)", e.What, e.ID, msg, e.Failure.Code)
}

// WaitCloudConnection polls a connection while it is being verified, and
// returns it once it is not. A failed check is a *MigrateFailed.
func WaitCloudConnection(ctx context.Context, c *Client, id string, raw *[]byte) (*CloudConnection, error) {
	for {
		var conn CloudConnection
		res, err := c.Do(ctx, Request{Method: http.MethodGet, Path: "/cloud-connections/" + url.PathEscape(id)}, &conn)
		if err != nil {
			return nil, err
		}
		if raw != nil {
			*raw = res.Body
		}
		if conn.Status != "verifying" {
			if conn.Status == "failed" {
				return &conn, &MigrateFailed{What: "connection check", ID: conn.ID, Failure: conn.Failure}
			}
			return &conn, nil
		}
		select {
		case <-ctx.Done():
			return &conn, ctx.Err()
		case <-time.After(MigratePollInterval):
		}
	}
}

// WaitCloudScan polls a scan until it has succeeded or failed. onUpdate,
// when set, sees each change of status. A failed scan is a *MigrateFailed.
func WaitCloudScan(ctx context.Context, c *Client, id string, onUpdate func(*CloudScan), raw *[]byte) (*CloudScan, error) {
	last := ""
	for {
		var s CloudScan
		res, err := c.Do(ctx, Request{Method: http.MethodGet, Path: "/cloud-scans/" + url.PathEscape(id)}, &s)
		if err != nil {
			return nil, err
		}
		if raw != nil {
			*raw = res.Body
		}
		if s.Status != last && onUpdate != nil {
			onUpdate(&s)
		}
		last = s.Status
		if s.Done() {
			if s.Status == "failed" {
				return &s, &MigrateFailed{What: "scan", ID: s.ID, Failure: s.Failure}
			}
			return &s, nil
		}
		select {
		case <-ctx.Done():
			return &s, ctx.Err()
		case <-time.After(MigratePollInterval):
		}
	}
}

// WaitMigrationProposal polls a proposal until it is no longer running.
// A failed proposal is a *MigrateFailed.
func WaitMigrationProposal(ctx context.Context, c *Client, migrationID, id string, raw *[]byte) (*MigrationProposal, error) {
	for {
		var p MigrationProposal
		res, err := c.Do(ctx, Request{Method: http.MethodGet, Path: "/migrations/" + url.PathEscape(migrationID) + "/proposals/" + url.PathEscape(id)}, &p)
		if err != nil {
			return nil, err
		}
		if raw != nil {
			*raw = res.Body
		}
		if p.Done() {
			if p.Status == "failed" {
				return &p, p.Failed()
			}
			return &p, nil
		}
		select {
		case <-ctx.Done():
			return &p, ctx.Err()
		case <-time.After(MigratePollInterval):
		}
	}
}

// proposalFailures say why a proposal failed, by failure_code.
var proposalFailures = map[string]string{
	"round_limit":       "the planner did not settle on a proposal in time",
	"time_limit":        "the planner ran out of time",
	"model_unavailable": "the planner is not answering right now",
	"invalid_proposal":  "the planner's proposal did not pass Pantech's checks",
	"interrupted":       "the proposal was interrupted",
}

// Failed is a failed proposal as a *MigrateFailed.
func (p *MigrationProposal) Failed() *MigrateFailed {
	code := "unknown"
	if p.FailureCode != nil && *p.FailureCode != "" {
		code = *p.FailureCode
	}
	msg := proposalFailures[code]
	if msg == "" {
		msg = "the planner could not make a proposal"
	}
	return &MigrateFailed{What: "proposal", ID: p.ID, Failure: &CloudFailure{Code: code, Message: msg + ". Ask for a new one, or plan by hand."}}
}
