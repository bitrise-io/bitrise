package bitriseapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"
)

// Build is the wire-format build record returned by the Bitrise API. Many
// fields are populated only for finished builds; treat empty values as "not
// yet set".
type Build struct {
	Slug                    string    `json:"slug"`
	BuildNumber             int       `json:"build_number"`
	Status                  int       `json:"status"`
	StatusText              string    `json:"status_text,omitempty"`
	AbortReason             string    `json:"abort_reason,omitempty"`
	Branch                  string    `json:"branch,omitempty"`
	TriggeredWorkflow       string    `json:"triggered_workflow,omitempty"`
	PipelineWorkflowID      string    `json:"pipeline_workflow_id,omitempty"`
	CommitHash              string    `json:"commit_hash,omitempty"`
	CommitMessage           string    `json:"commit_message,omitempty"`
	Tag                     string    `json:"tag,omitempty"`
	PullRequestID           int       `json:"pull_request_id,omitempty"`
	PullRequestTargetBranch string    `json:"pull_request_target_branch,omitempty"`
	PullRequestViewURL      string    `json:"pull_request_view_url,omitempty"`
	TriggeredAt             time.Time `json:"triggered_at,omitempty"`
	FinishedAt              time.Time `json:"finished_at,omitempty"`
	TriggeredBy             string    `json:"triggered_by,omitempty"`
	StackIdentifier         string    `json:"stack_identifier,omitempty"`
	MachineTypeID           string    `json:"machine_type_id,omitempty"`
	CreditCost              int       `json:"credit_cost,omitempty"`
	IsOnHold                bool      `json:"is_on_hold,omitempty"`
	Rebuildable             bool      `json:"rebuildable,omitempty"`
}

// BuildsListOptions filters and paginates GET /apps/{app-slug}/builds. All
// fields are optional. Field names match the API's query parameters.
type BuildsListOptions struct {
	SortBy           string // "created_at" (default) or "running_first"
	Branch           string
	Workflow         string
	CommitMessage    string
	TriggerEventType string // push, pull-request, tag
	PullRequestID    int
	BuildNumber      int
	After            int // unix timestamp
	Before           int // unix timestamp
	// Status is the integer status filter the API accepts: 0=in-progress,
	// 1=success, 2=failed, 3=aborted, 4=aborted-with-success. Tri-state
	// pointer because 0 is a meaningful filter value, not "unset".
	Status          *int
	IsPipelineBuild *bool // tri-state: nil=unset, true/false sent literally
	Next            string
	Limit           int
}

func (o BuildsListOptions) params() url.Values {
	p := url.Values{}
	if o.SortBy != "" {
		p.Set("sort_by", o.SortBy)
	}
	if o.Branch != "" {
		p.Set("branch", o.Branch)
	}
	if o.Workflow != "" {
		p.Set("workflow", o.Workflow)
	}
	if o.CommitMessage != "" {
		p.Set("commit_message", o.CommitMessage)
	}
	if o.TriggerEventType != "" {
		p.Set("trigger_event_type", o.TriggerEventType)
	}
	if o.PullRequestID > 0 {
		p.Set("pull_request_id", strconv.Itoa(o.PullRequestID))
	}
	if o.BuildNumber > 0 {
		p.Set("build_number", strconv.Itoa(o.BuildNumber))
	}
	if o.After > 0 {
		p.Set("after", strconv.Itoa(o.After))
	}
	if o.Before > 0 {
		p.Set("before", strconv.Itoa(o.Before))
	}
	if o.Status != nil {
		p.Set("status", strconv.Itoa(*o.Status))
	}
	if o.IsPipelineBuild != nil {
		p.Set("is_pipeline_build", strconv.FormatBool(*o.IsPipelineBuild))
	}
	if o.Next != "" {
		p.Set("next", o.Next)
	}
	if o.Limit > 0 {
		p.Set("limit", strconv.Itoa(o.Limit))
	}
	return p
}

// Builds returns one page of builds for an app, and the cursor for the next
// page ("" when there isn't one).
// Endpoint: GET /apps/{app-slug}/builds.
func (c *Client) Builds(ctx context.Context, appSlug string, opts BuildsListOptions) ([]Build, string, error) {
	return getPage[Build](ctx, c, "/apps/"+url.PathEscape(appSlug)+"/builds", opts.params())
}

// Build returns details for a single build.
// Endpoint: GET /apps/{app-slug}/builds/{build-slug}.
func (c *Client) Build(ctx context.Context, appSlug, buildSlug string) (Build, error) {
	return getEnvelope[Build](ctx, c, "/apps/"+url.PathEscape(appSlug)+"/builds/"+url.PathEscape(buildSlug), nil)
}

// TriggerBuildRequest is the JSON body sent to POST /apps/{app-slug}/builds.
type TriggerBuildRequest struct {
	HookInfo    TriggerBuildHookInfo `json:"hook_info"`
	BuildParams TriggerBuildParams   `json:"build_params"`
}

// TriggerBuildHookInfo identifies the trigger source. CLI-initiated builds
// use type="bitrise".
type TriggerBuildHookInfo struct {
	Type string `json:"type"`
}

// TriggerBuildEnv is a single environment variable injected into a triggered
// build.
type TriggerBuildEnv struct {
	MappedTo string `json:"mapped_to"`
	Value    string `json:"value"`
	IsExpand bool   `json:"is_expand"`
}

// TriggerBuildParams holds the build-specific parameters of a trigger
// request. Most fields are optional; the API derives defaults from the
// app's trigger map and bitrise.yml when omitted.
//
// Priority is a pointer so an explicit 0 is sent: the API treats a present
// priority as an override of the bitrise.yml and trigger map priority, and
// an absent one as "use those".
type TriggerBuildParams struct {
	WorkflowID    string            `json:"workflow_id,omitempty"`
	PipelineID    string            `json:"pipeline_id,omitempty"`
	Branch        string            `json:"branch,omitempty"`
	BranchDest    string            `json:"branch_dest,omitempty"`
	Tag           string            `json:"tag,omitempty"`
	CommitHash    string            `json:"commit_hash,omitempty"`
	CommitMessage string            `json:"commit_message,omitempty"`
	PullRequestID int               `json:"pull_request_id,omitempty"`
	Priority      *int              `json:"priority,omitempty"`
	Stack         string            `json:"stack,omitempty"`
	MachineTypeID string            `json:"machine_type_id,omitempty"`
	LicensePoolID string            `json:"license_pool_id,omitempty"`
	Environments  []TriggerBuildEnv `json:"environments,omitempty"`
}

// TriggerBuildResponse is the response from POST /apps/{app-slug}/builds.
// The deprecated top-level fields and the modern Results array carry
// overlapping information; for a single-result trigger, the top-level
// fields are used. Results is the source of truth when the API splits a
// pipeline trigger across multiple workflows.
type TriggerBuildResponse struct {
	BuildSlug         string                     `json:"build_slug,omitempty"`
	BuildNumber       int                        `json:"build_number,omitempty"`
	BuildURL          string                     `json:"build_url,omitempty"`
	TriggeredWorkflow string                     `json:"triggered_workflow,omitempty"`
	Service           string                     `json:"service,omitempty"`
	Status            string                     `json:"status,omitempty"`
	Message           string                     `json:"message,omitempty"`
	Slug              string                     `json:"slug,omitempty"`
	Results           []TriggerBuildResponseItem `json:"results,omitempty"`
}

// TriggerBuildResponseItem is one entry from TriggerBuildResponse.Results.
type TriggerBuildResponseItem struct {
	BuildSlug         string `json:"build_slug,omitempty"`
	BuildNumber       int    `json:"build_number,omitempty"`
	BuildURL          string `json:"build_url,omitempty"`
	TriggeredWorkflow string `json:"triggered_workflow,omitempty"`
	TriggeredPipeline string `json:"triggered_pipeline,omitempty"`
	Status            string `json:"status,omitempty"`
	Message           string `json:"message,omitempty"`
}

// TriggerBuild starts a new build.
// Endpoint: POST /apps/{app-slug}/builds.
func (c *Client) TriggerBuild(ctx context.Context, appSlug string, req TriggerBuildRequest) (TriggerBuildResponse, error) {
	return postDecode[TriggerBuildResponse](ctx, c, "/apps/"+url.PathEscape(appSlug)+"/builds", nil, req)
}

// AbortBuildRequest is the JSON body for POST /apps/{app-slug}/builds/{build-slug}/abort.
type AbortBuildRequest struct {
	AbortReason         string `json:"abort_reason,omitempty"`
	AbortWithSuccess    bool   `json:"abort_with_success,omitempty"`
	SkipGitStatusReport bool   `json:"skip_git_status_report,omitempty"`
	SkipNotifications   bool   `json:"skip_notifications,omitempty"`
}

// AbortBuildResponse is the response from POST /apps/{app-slug}/builds/{build-slug}/abort.
type AbortBuildResponse struct {
	Status string `json:"status"`
}

// AbortBuild stops a running or queued build.
// Endpoint: POST /apps/{app-slug}/builds/{build-slug}/abort.
func (c *Client) AbortBuild(ctx context.Context, appSlug, buildSlug string, req AbortBuildRequest) (AbortBuildResponse, error) {
	return postDecode[AbortBuildResponse](ctx, c, "/apps/"+url.PathEscape(appSlug)+"/builds/"+url.PathEscape(buildSlug)+"/abort", nil, req)
}

// RebuildBuildRequest is the JSON body for POST /apps/{app-slug}/builds/{build-slug}/rebuild.
type RebuildBuildRequest struct {
	IsRemote bool `json:"is_remote,omitempty"`
}

// RebuildBuild starts a new build with the parameters and workflow of a
// finished one. The server rejects an unfinished build with a 400.
// Endpoint: POST /apps/{app-slug}/builds/{build-slug}/rebuild.
func (c *Client) RebuildBuild(ctx context.Context, appSlug, buildSlug string, req RebuildBuildRequest) (TriggerBuildResponse, error) {
	return postDecode[TriggerBuildResponse](ctx, c, "/apps/"+url.PathEscape(appSlug)+"/builds/"+url.PathEscape(buildSlug)+"/rebuild", nil, req)
}

// BuildLogResponse is the JSON returned by GET /apps/{app-slug}/builds/{build-slug}/log.
//
// Behavior depends on whether the build is finished: for archived builds,
// ExpiringRawLogURL points at a time-limited URL (typically S3) holding the
// full log and LogChunks may be empty. For in-progress builds, LogChunks
// holds the new chunks since the requested afterTimestamp, and
// NextAfterTimestamp carries the value to pass on the next poll.
type BuildLogResponse struct {
	ExpiringRawLogURL  string          `json:"expiring_raw_log_url,omitempty"`
	IsArchived         bool            `json:"is_archived"`
	LogChunks          []BuildLogChunk `json:"log_chunks,omitempty"`
	NextAfterTimestamp string          `json:"next_after_timestamp,omitempty"`
}

// BuildLogChunk is one piece of build log output.
type BuildLogChunk struct {
	Chunk    string `json:"chunk"`
	Position int    `json:"position"`
}

// BuildLogManifest fetches the log manifest for a build. afterTimestamp is
// sent as the after_timestamp query parameter to request only log chunks
// newer than that value; pass "" for the first call or a full log fetch.
// Endpoint: GET /apps/{app-slug}/builds/{build-slug}/log.
func (c *Client) BuildLogManifest(ctx context.Context, appSlug, buildSlug, afterTimestamp string) (BuildLogResponse, error) {
	var params url.Values
	if afterTimestamp != "" {
		params = url.Values{"after_timestamp": {afterTimestamp}}
	}
	return get[BuildLogResponse](ctx, c, "/apps/"+url.PathEscape(appSlug)+"/builds/"+url.PathEscape(buildSlug)+"/log", params)
}

// BuildLog fetches the log for a build and writes it to w.
//
// For archived (finished) builds, the full log is downloaded from
// ExpiringRawLogURL. For in-progress builds, whatever chunks are currently
// available are written — the caller can re-run to see more. Returns the
// manifest so callers can inspect IsArchived (e.g. to print a "still
// running" hint).
func (c *Client) BuildLog(ctx context.Context, appSlug, buildSlug string, w io.Writer) (BuildLogResponse, error) {
	manifest, err := c.BuildLogManifest(ctx, appSlug, buildSlug, "")
	if err != nil {
		return manifest, err
	}
	if manifest.ExpiringRawLogURL != "" {
		if err := c.streamRawLog(ctx, manifest.ExpiringRawLogURL, w); err != nil {
			return manifest, err
		}
		return manifest, nil
	}
	// The API collects chunks from parallel producers and does not guarantee
	// order even within a single manifest response (Service.Watch reorders
	// across polls for the same reason). Clone so the returned manifest
	// keeps the server's original ordering.
	chunks := slices.Clone(manifest.LogChunks)
	slices.SortFunc(chunks, func(a, b BuildLogChunk) int { return a.Position - b.Position })
	for _, chunk := range chunks {
		if _, err := io.WriteString(w, chunk.Chunk); err != nil {
			return manifest, fmt.Errorf("write log chunk: %w", err)
		}
	}
	return manifest, nil
}

// BuildLogSummary is the step-level summary of a build's execution, returned
// by GET /apps/{app-slug}/builds/{build-slug}/log/summary. Until the build's
// log is archived, IsLogArchived is false and the summary covers only the
// steps that have started so far.
type BuildLogSummary struct {
	IsLogArchived bool                     `json:"is_log_archived"`
	Execution     BuildExecution           `json:"execution"`
	AgentInfo     BuildLogSummaryAgentInfo `json:"agent_info"`
}

// BuildLogSummaryAgentInfo describes the VM the build ran on. For a build that
// never got one, the key is absent and this decodes to its zero value.
type BuildLogSummaryAgentInfo struct {
	StackImageVersion string `json:"stack_image_version"`
}

// BuildExecution holds the workflows of a build in execution order, utility
// workflows (IDs starting with _) included.
type BuildExecution struct {
	Workflows []BuildExecutionWorkflow `json:"workflows"`
}

// BuildExecutionWorkflow is one workflow run within a build.
type BuildExecutionWorkflow struct {
	WorkflowID string               `json:"workflow_id"`
	Steps      []BuildExecutionStep `json:"steps"`
}

// BuildExecutionStep is one step run within a workflow. StatusReason is set
// when the step was skipped; Errors when it failed.
type BuildExecutionStep struct {
	UUID         string           `json:"uuid"`
	StepID       string           `json:"step_id"`
	Title        string           `json:"title,omitempty"`
	Version      string           `json:"version,omitempty"`
	Status       string           `json:"status"`
	StatusReason string           `json:"status_reason,omitempty"`
	StartedAt    time.Time        `json:"started_at,omitempty"`
	FinishedAt   time.Time        `json:"finished_at,omitempty"`
	Errors       []BuildStepError `json:"errors,omitempty"`
}

// BuildStepError is one error a failed step reported.
type BuildStepError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// BuildLogSummary fetches the step-level summary of a build. A non-empty
// statuses or stepID keeps only the matching steps, and drops the workflows
// left without any.
// Endpoint: GET /apps/{app-slug}/builds/{build-slug}/log/summary.
func (c *Client) BuildLogSummary(ctx context.Context, appSlug, buildSlug string, statuses []string, stepID string) (BuildLogSummary, error) {
	params := url.Values{}
	for _, st := range statuses {
		params.Add("status", st)
	}
	if stepID != "" {
		params.Set("step_id", stepID)
	}
	return get[BuildLogSummary](ctx, c, "/apps/"+url.PathEscape(appSlug)+"/builds/"+url.PathEscape(buildSlug)+"/log/summary", params)
}

// BuildStepLog fetches the log of one step run, identified by the UUID the
// log summary lists it with, and writes it to w. Step logs are served only
// from the archive: until the build's log is archived
// (BuildLogSummary.IsLogArchived), and for a step that logged nothing, nothing
// is written.
// Endpoint: GET /apps/{app-slug}/builds/{build-slug}/log/steps/{step-uuid}.
func (c *Client) BuildStepLog(ctx context.Context, appSlug, buildSlug, stepUUID string, w io.Writer) error {
	resp, err := get[struct {
		ExpiringRawLogURL string `json:"expiring_raw_log_url"`
	}](ctx, c, "/apps/"+url.PathEscape(appSlug)+"/builds/"+url.PathEscape(buildSlug)+"/log/steps/"+url.PathEscape(stepUUID), nil)
	if err != nil {
		return err
	}
	if resp.ExpiringRawLogURL == "" {
		return nil
	}
	body, err := c.openRawLog(ctx, resp.ExpiringRawLogURL)
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }()
	// The archived step log is a JSON array of the step's log messages,
	// decoded one at a time so a long log is never held whole.
	dec := json.NewDecoder(body)
	tok, err := dec.Token()
	if err != nil {
		return fmt.Errorf("decode step log: %w", err)
	}
	if tok != json.Delim('[') {
		return fmt.Errorf("decode step log: expected a JSON array, got %v", tok)
	}
	for dec.More() {
		var m struct {
			Message string `json:"message"`
		}
		if err := dec.Decode(&m); err != nil {
			return fmt.Errorf("decode step log: %w", err)
		}
		if _, err := io.WriteString(w, m.Message); err != nil {
			return fmt.Errorf("write step log: %w", err)
		}
	}
	if _, err := dec.Token(); err != nil {
		return fmt.Errorf("decode step log: %w", err)
	}
	if tok, err := dec.Token(); err == nil {
		return fmt.Errorf("decode step log: unexpected %v after the JSON array", tok)
	} else if err != io.EOF {
		return fmt.Errorf("decode step log: %w", err)
	}
	return nil
}

// BuildTestResults is the response of
// GET /apps/{app-slug}/builds/{build-slug}/test-results.
type BuildTestResults struct {
	TestSuites []TestSuite `json:"test_suites"`
}

// TestSuite is one test suite of a build's test report. Suites nest.
type TestSuite struct {
	Name         string      `json:"name"`
	TestCount    int         `json:"test_count"`
	FailureCount int         `json:"failure_count"`
	ErrorCount   int         `json:"error_count"`
	SkippedCount int         `json:"skipped_count"`
	DurationInMS int64       `json:"duration_in_ms"`
	TestCases    []TestCase  `json:"test_cases"`
	TestSuites   []TestSuite `json:"test_suites"`
}

// TestCase is one test case of a suite. Status is passed, failed, skipped or
// error. Runs lists the individual attempts when the test was retried.
// TestSuites names the suites the test case originally belonged to, which can
// differ from where the report nests it.
type TestCase struct {
	Name         string         `json:"name"`
	ClassName    string         `json:"class_name"`
	Status       string         `json:"status"`
	Message      string         `json:"message"`
	DurationInMS int64          `json:"duration_in_ms"`
	Flaky        bool           `json:"flaky"`
	Runs         []TestRun      `json:"runs"`
	TestSuites   []string       `json:"test_suites"`
	Properties   []TestProperty `json:"properties"`
}

// TestProperty is a key/value pair a test report attaches to a test case.
type TestProperty struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// TestRun is one attempt of a retried test case.
type TestRun struct {
	Name         string `json:"name"`
	Status       string `json:"status"`
	Message      string `json:"message"`
	DurationInMS int64  `json:"duration_in_ms"`
}

// TestResultsQuery narrows, sorts and limits the test cases of
// BuildTestResults and BuildTestCases. Zero fields are not sent. Suite and
// ClassName are exact names. SortOrder is only valid with SortBy. Limit keeps
// the first test cases of the whole build in sort order, or in report order
// without SortBy.
type TestResultsQuery struct {
	Statuses  []string
	Suite     string
	ClassName string
	Flaky     *bool
	SortBy    string
	SortOrder string
	Limit     int
}

// BuildTestResults fetches the test report of a finished build. With any
// filter or limit, the server drops the suites left without test cases, and
// keeps the counts of the rest as reported. SortBy orders the suites at every
// level by their first test case, and the test cases within each suite.
// Endpoint: GET /apps/{app-slug}/builds/{build-slug}/test-results.
func (c *Client) BuildTestResults(ctx context.Context, appSlug, buildSlug string, q TestResultsQuery) (BuildTestResults, error) {
	return get[BuildTestResults](ctx, c, "/apps/"+url.PathEscape(appSlug)+"/builds/"+url.PathEscape(buildSlug)+"/test-results", q.params())
}

// BuildTestCases is the response of
// GET /apps/{app-slug}/builds/{build-slug}/test-cases.
type BuildTestCases struct {
	TestCases []FlatTestCase `json:"test_cases"`
}

// FlatTestCase is a test case of BuildTestCases. SuitePath names the suites
// the report nests it in, outermost first.
type FlatTestCase struct {
	TestCase
	SuitePath []string `json:"suite_path"`
}

// BuildTestCases fetches the test cases of a finished build as one list,
// sorted and limited across all suites.
// Endpoint: GET /apps/{app-slug}/builds/{build-slug}/test-cases.
func (c *Client) BuildTestCases(ctx context.Context, appSlug, buildSlug string, q TestResultsQuery) (BuildTestCases, error) {
	return get[BuildTestCases](ctx, c, "/apps/"+url.PathEscape(appSlug)+"/builds/"+url.PathEscape(buildSlug)+"/test-cases", q.params())
}

func (q TestResultsQuery) params() url.Values {
	params := url.Values{}
	for _, st := range q.Statuses {
		params.Add("status", st)
	}
	if q.Suite != "" {
		params.Set("suite", q.Suite)
	}
	if q.ClassName != "" {
		params.Set("class_name", q.ClassName)
	}
	if q.Flaky != nil {
		params.Set("flaky", strconv.FormatBool(*q.Flaky))
	}
	if q.SortBy != "" {
		params.Set("sort_by", q.SortBy)
	}
	if q.SortOrder != "" {
		params.Set("sort_order", q.SortOrder)
	}
	if q.Limit > 0 {
		params.Set("limit", strconv.Itoa(q.Limit))
	}
	return params
}

// streamRawLog GETs rawURL and copies the body to w. rawURL is expected to
// be a presigned URL from BuildLogResponse.ExpiringRawLogURL — no auth
// header is sent to it.
func (c *Client) streamRawLog(ctx context.Context, rawURL string, w io.Writer) error {
	body, err := c.openRawLog(ctx, rawURL)
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }()
	if _, err := io.Copy(w, body); err != nil {
		return fmt.Errorf("stream raw log: %w", err)
	}
	return nil
}

// openRawLog GETs the presigned rawURL, without an auth header, and returns
// the response body.
func (c *Client) openRawLog(ctx context.Context, rawURL string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build log URL request: %w", err)
	}
	resp, err := c.streamHTTPClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch raw log: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("fetch raw log: HTTP %d", resp.StatusCode)
	}
	return resp.Body, nil
}
