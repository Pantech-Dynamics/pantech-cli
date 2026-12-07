package api

// ResourceMap is everything the organization runs, what each resource has
// cost this month, and how the resources connect: GET /resource-map.
type ResourceMap struct {
	Nodes []ResourceMapNode `json:"nodes"`
	Edges []ResourceMapEdge `json:"edges"`
	// Partial names the kinds that could not be read in time (and traffic
	// when the measured edges are missing); empty when the map is complete.
	Partial []string `json:"partial"`
}

// ResourceMapNode is one resource on the map. Zone is nil for a bucket;
// MonthlyCost is nil when billing could not answer in time or the key's
// member may not read billing.
type ResourceMapNode struct {
	ID          string  `json:"id"`
	Kind        string  `json:"kind"`
	Name        string  `json:"name"`
	Status      string  `json:"status"`
	Zone        *string `json:"zone"`
	MonthlyCost *Money  `json:"monthly_cost"`
}

// ResourceMapEdge links two nodes. HowKnown is configured or measured; the
// byte counts are set only on a measured (traffic) edge.
type ResourceMapEdge struct {
	From        string `json:"from"`
	To          string `json:"to"`
	Kind        string `json:"kind"`
	HowKnown    string `json:"how_known"`
	BytesFromTo *int64 `json:"bytes_from_to"`
	BytesToFrom *int64 `json:"bytes_to_from"`
}

// GoalTemplate is a goal's filled template; a field its kind does not take
// is nil or false.
type GoalTemplate struct {
	Instances *GoalInstances `json:"instances,omitempty"`
	Schedule  *GoalSchedule  `json:"schedule,omitempty"`
	Volumes   bool           `json:"volumes,omitempty"`
	Snapshots bool           `json:"snapshots,omitempty"`
}

// GoalInstances says which instances: exactly one of All, InstanceIDs or
// TagKey.
type GoalInstances struct {
	All         bool     `json:"all,omitempty"`
	InstanceIDs []string `json:"instance_ids,omitempty"`
	TagKey      *string  `json:"tag_key,omitempty"`
	TagValue    *string  `json:"tag_value,omitempty"`
}

// GoalSchedule is a daily stop and start, HH:MM in TimeZone; Days empty is
// every day.
type GoalSchedule struct {
	StopAt   string   `json:"stop_at"`
	StartAt  string   `json:"start_at"`
	TimeZone string   `json:"time_zone,omitempty"`
	Days     []string `json:"days,omitempty"`
}

// Input is the template as a request sends it: only the fields that are
// set, so a goal's or a draft's template can be created as is.
func (t GoalTemplate) Input() GoalTemplate {
	in := GoalTemplate{Volumes: t.Volumes, Snapshots: t.Snapshots}
	if i := t.Instances; i != nil {
		ci := GoalInstances{All: i.All, InstanceIDs: i.InstanceIDs}
		if i.TagKey != nil && *i.TagKey != "" {
			ci.TagKey = i.TagKey
			if i.TagValue != nil && *i.TagValue != "" {
				ci.TagValue = i.TagValue
			}
		}
		in.Instances = &ci
	}
	if s := t.Schedule; s != nil {
		cs := *s
		in.Schedule = &cs
	}
	return in
}

// Goal is a kind of change the organization wants, with its template and
// approval mode.
type Goal struct {
	ID           string       `json:"id"`
	Name         string       `json:"name"`
	Kind         string       `json:"kind"`
	Template     GoalTemplate `json:"template"`
	ApprovalMode string       `json:"approval_mode"`
	Status       string       `json:"status"`
	PausedReason *string      `json:"paused_reason"`
	PausedAction *string      `json:"paused_action"`
	CreatedBy    string       `json:"created_by"`
	CreatedAt    *string      `json:"created_at"`
	UpdatedAt    *string      `json:"updated_at"`
	Version      int          `json:"version"`
}

// GoalDraft is a goal drafted from a sentence; nothing exists until it is
// created.
type GoalDraft struct {
	Name         string       `json:"name"`
	Kind         string       `json:"kind"`
	Template     GoalTemplate `json:"template"`
	ApprovalMode string       `json:"approval_mode"`
}

// CreateGoalRequest is the body of POST /goals.
type CreateGoalRequest struct {
	Name         string       `json:"name"`
	Kind         string       `json:"kind"`
	Template     GoalTemplate `json:"template"`
	ApprovalMode string       `json:"approval_mode,omitempty"`
}

// GoalProposal is one change a goal proposed. Version is what an approval
// names.
type GoalProposal struct {
	ID       string `json:"id"`
	GoalID   string `json:"goal_id"`
	Change   string `json:"change"`
	Resource struct {
		Type string `json:"type"`
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"resource"`
	Current       string  `json:"current"`
	Proposed      string  `json:"proposed"`
	TargetPlan    *string `json:"target_plan"`
	MonthlyEffect *Money  `json:"monthly_effect"`
	Risk          string  `json:"risk"`
	State         string  `json:"state"`
	Approvable    bool    `json:"approvable"`
	ExpiresAt     *string `json:"expires_at"`
	DecidedBy     *string `json:"decided_by"`
	DecidedAt     *string `json:"decided_at"`
	AutoApproved  bool    `json:"auto_approved"`
	OperationID   *string `json:"operation_id"`
	FailureCode   *string `json:"failure_code"`
	CreatedAt     *string `json:"created_at"`
	Version       int     `json:"version"`
}
