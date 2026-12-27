package api

import "encoding/json"

// Serverless functions: code on its own URL, its versions, keys, calls,
// metrics and schedules. Only what the CLI shows is here; --json prints the
// API's own body.

// Function is a function and the URL it answers on. Auth is key or public.
type Function struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	ZoneID         string `json:"zone_id"`
	URL            string `json:"url"`
	DefaultURL     string `json:"default_url"`
	Auth           string `json:"auth"`
	MaxConcurrency int    `json:"max_concurrency"`
	LatestVersion  int    `json:"latest_version"`
	ActiveVersion  int    `json:"active_version"`
	State          string `json:"state"`
	CreatedAt      string `json:"created_at"`
}

// FunctionEnvVar is one environment variable of a version. A secret's value
// is never returned.
type FunctionEnvVar struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Secret bool   `json:"secret"`
	// Keep, on a deploy, keeps a secret's value from the serving version.
	Keep bool `json:"keep,omitempty"`
}

// FunctionSecret is a project secret: its name and a digest of its value,
// never the value.
type FunctionSecret struct {
	Name      string `json:"name"`
	Digest    string `json:"digest"`
	UpdatedAt string `json:"updated_at"`
}

// FunctionVersion is one deploy. State is building, ready or failed.
type FunctionVersion struct {
	Number         int              `json:"number"`
	Runtime        string           `json:"runtime"`
	Handler        string           `json:"handler"`
	MemoryMiB      int              `json:"memory_mib"`
	TimeoutSeconds int              `json:"timeout_seconds"`
	Environment    []FunctionEnvVar `json:"environment"`
	State          string           `json:"state"`
	FailureReason  *string          `json:"failure_reason"`
	Active         bool             `json:"active"`
	CreatedAt      *string          `json:"created_at"`
	FinishedAt     *string          `json:"finished_at"`
	// RuntimeNotice is set when the runtime is deprecated: what to move to.
	RuntimeNotice *string `json:"runtime_notice,omitempty"`
}

// FunctionDeployment is an accepted deploy.
type FunctionDeployment struct {
	OperationID string          `json:"operation_id"`
	Status      string          `json:"status"`
	Version     FunctionVersion `json:"version"`
}

// FunctionKey is a key callers send. Key is set in the answer to a create
// alone.
type FunctionKey struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Hint      string  `json:"hint"`
	CreatedAt *string `json:"created_at"`
	RevokedAt *string `json:"revoked_at"`
	Key       string  `json:"key,omitempty"`
}

// FunctionInvocation is one call; Lines only when read one at a time.
type FunctionInvocation struct {
	RequestID    string  `json:"request_id"`
	Version      int     `json:"version"`
	StartedAt    string  `json:"started_at"`
	DurationMS   float64 `json:"duration_ms"`
	Outcome      string  `json:"outcome"`
	Status       int     `json:"status"`
	LineCount    int     `json:"line_count"`
	DroppedBytes int     `json:"dropped_bytes"`
	Lines        []struct {
		At     string `json:"at"`
		Stream string `json:"stream"`
		Text   string `json:"text"`
	} `json:"lines"`
}

// FunctionInvokeResult is what a direct invoke returned.
type FunctionInvokeResult struct {
	RequestID  string          `json:"request_id"`
	Version    int             `json:"version"`
	Outcome    string          `json:"outcome"`
	DurationMS float64         `json:"duration_ms"`
	Response   json.RawMessage `json:"response"`
}

// FunctionMetricsCounts are a span's calls and durations.
type FunctionMetricsCounts struct {
	Requests   int      `json:"requests"`
	Errors     int      `json:"errors"`
	Timeouts   int      `json:"timeouts"`
	Crashes    int      `json:"crashes"`
	Throttled  int      `json:"throttled"`
	Busy       int      `json:"busy"`
	ColdStarts int      `json:"cold_starts"`
	P50MS      *float64 `json:"p50_ms"`
	P95MS      *float64 `json:"p95_ms"`
	P99MS      *float64 `json:"p99_ms"`
}

// FunctionMetrics are a function's calls over a period.
type FunctionMetrics struct {
	Period string                `json:"period"`
	Total  FunctionMetricsCounts `json:"total"`
	Month  struct {
		Requests   int     `json:"requests"`
		GiBSeconds float64 `json:"gib_seconds"`
	} `json:"month"`
}

// FunctionSchedule calls a function on a cron or rate expression. State is
// active or paused.
type FunctionSchedule struct {
	ID          string  `json:"id"`
	Expression  string  `json:"expression"`
	TimeZone    string  `json:"time_zone"`
	Description string  `json:"description"`
	State       string  `json:"state"`
	NextRunAt   *string `json:"next_run_at"`
	LastRunAt   *string `json:"last_run_at"`
	LastOutcome *string `json:"last_outcome"`
}

// FunctionAsyncInvocation is an event handed to a function to run later.
type FunctionAsyncInvocation struct {
	ID                 string  `json:"id"`
	FunctionID         string  `json:"function_id"`
	Status             string  `json:"status"`
	Attempts           int     `json:"attempts"`
	MaxRetries         int     `json:"max_retries"`
	MaxEventAgeSeconds int     `json:"max_event_age_seconds"`
	LastOutcome        *string `json:"last_outcome"`
	LastRequestID      *string `json:"last_request_id"`
	CreatedAt          string  `json:"created_at"`
	NextAttemptAt      *string `json:"next_attempt_at"`
	FinishedAt         *string `json:"finished_at"`
}
