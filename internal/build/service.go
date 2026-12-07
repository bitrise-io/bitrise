// Package build holds the business-logic layer for build operations.
package build

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bitrise-io/bitrise/v3/internal/bitriseapi"
)

// Build is the CLI-facing build record. JSON/YAML tags define the stable
// --format json/yml shape.
type Build struct {
	Slug                    string     `json:"id" yaml:"id"`
	AppSlug                 string     `json:"app_id" yaml:"app_id"`
	BuildNumber             int        `json:"build_number" yaml:"build_number"`
	Status                  string     `json:"status" yaml:"status"`
	StatusText              string     `json:"status_text,omitempty" yaml:"status_text,omitempty"`
	AbortReason             string     `json:"abort_reason,omitempty" yaml:"abort_reason,omitempty"`
	IsOnHold                bool       `json:"is_on_hold,omitempty" yaml:"is_on_hold,omitempty"`
	Rebuildable             bool       `json:"rebuildable,omitempty" yaml:"rebuildable,omitempty"`
	Workflow                string     `json:"workflow,omitempty" yaml:"workflow,omitempty"`
	PipelineWorkflowID      string     `json:"pipeline_workflow_id,omitempty" yaml:"pipeline_workflow_id,omitempty"`
	Branch                  string     `json:"branch,omitempty" yaml:"branch,omitempty"`
	Tag                     string     `json:"tag,omitempty" yaml:"tag,omitempty"`
	PullRequestID           int        `json:"pull_request_id,omitempty" yaml:"pull_request_id,omitempty"`
	PullRequestTargetBranch string     `json:"pull_request_target_branch,omitempty" yaml:"pull_request_target_branch,omitempty"`
	PullRequestViewURL      string     `json:"pull_request_view_url,omitempty" yaml:"pull_request_view_url,omitempty"`
	CommitHash              string     `json:"commit_hash,omitempty" yaml:"commit_hash,omitempty"`
	CommitMessage           string     `json:"commit_message,omitempty" yaml:"commit_message,omitempty"`
	TriggeredAt             time.Time  `json:"triggered_at,omitempty" yaml:"triggered_at,omitempty"`
	TriggeredBy             string     `json:"triggered_by,omitempty" yaml:"triggered_by,omitempty"`
	FinishedAt              *time.Time `json:"finished_at,omitempty" yaml:"finished_at,omitempty"`
	StackIdentifier         string     `json:"stack_identifier,omitempty" yaml:"stack_identifier,omitempty"`
	StackImageVersion       string     `json:"stack_image_version,omitempty" yaml:"stack_image_version,omitempty"`
	MachineTypeID           string     `json:"machine_type_id,omitempty" yaml:"machine_type_id,omitempty"`
	CreditCost              int        `json:"credit_cost,omitempty" yaml:"credit_cost,omitempty"`
	BuildURL                string     `json:"build_url,omitempty" yaml:"build_url,omitempty"`
}

// TriggerEnv is an environment variable to inject into a triggered build.
type TriggerEnv struct {
	Key      string
	Value    string
	IsExpand bool
}

// TriggerRequest describes a build to start.
type TriggerRequest struct {
	AppSlug       string
	Workflow      string
	Pipeline      string
	Branch        string
	BranchDest    string
	Tag           string
	CommitHash    string
	CommitMessage string
	PullRequestID int
	Priority      *int
	Stack         string
	MachineTypeID string
	LicensePoolID string
	Environments  []TriggerEnv
}

// ListOptions filters and paginates build lists. Status is a CLI-friendly
// string ("success", "failed", "aborted", "aborted-with-success",
// "in-progress"); the service translates it to the API's integer value.
// IsPipelineBuild is a tri-state: nil = no filter, true/false = filtered.
type ListOptions struct {
	AppSlug          string
	Branch           string
	Workflow         string
	CommitMessage    string
	TriggerEventType string
	PullRequestID    int
	BuildNumber      int
	After            *time.Time
	Before           *time.Time
	Status           string
	SortBy           string
	IsPipelineBuild  *bool
	Limit            int
	Cursor           string
}

// ListResult is one page of builds plus the cursor for the next page.
type ListResult struct {
	Items      []Build `json:"items" yaml:"items"`
	NextCursor string  `json:"next_cursor,omitempty" yaml:"next_cursor,omitempty"`
}

// Step is one step run of a build. Workflow is the workflow it ran in, so a
// flat list keeps the grouping. ID is the step run's UUID, not the step's
// library ID, which is StepID.
type Step struct {
	ID           string      `json:"id" yaml:"id"`
	Workflow     string      `json:"workflow" yaml:"workflow"`
	StepID       string      `json:"step_id" yaml:"step_id"`
	Title        string      `json:"title,omitempty" yaml:"title,omitempty"`
	Version      string      `json:"version,omitempty" yaml:"version,omitempty"`
	Status       string      `json:"status" yaml:"status"`
	StatusReason string      `json:"status_reason,omitempty" yaml:"status_reason,omitempty"`
	StartedAt    *time.Time  `json:"started_at,omitempty" yaml:"started_at,omitempty"`
	FinishedAt   *time.Time  `json:"finished_at,omitempty" yaml:"finished_at,omitempty"`
	Errors       []StepError `json:"errors,omitempty" yaml:"errors,omitempty"`
}

// RunTime reports how long the step ran. ok is false for a step that didn't
// run or hasn't finished: a skipped step carries timestamps too.
func (st Step) RunTime() (d time.Duration, ok bool) {
	if st.StartedAt == nil || st.FinishedAt == nil || strings.HasPrefix(st.Status, "skipped") {
		return 0, false
	}
	return st.FinishedAt.Sub(*st.StartedAt), true
}

// FailedBuild reports whether the step failed the build (FailedStepStatuses).
func (st Step) FailedBuild() bool {
	return slices.Contains(FailedStepStatuses, st.Status)
}

// SkippedAfterFailure reports whether the step was skipped because an earlier
// step failed. The Bitrise CLI sets plain "skipped" for nothing else (a run_if
// skip is skipped_with_run_if), so next to that failed step, StatusReason adds
// nothing.
func (st Step) SkippedAfterFailure() bool {
	return st.Status == "skipped"
}

// StepError is one error a failed step reported.
type StepError struct {
	Code    int    `json:"code" yaml:"code"`
	Message string `json:"message" yaml:"message"`
}

// StepStatuses lists every status a step can have in the summary, as
// build-log-service defines them (domain.StepStatus). Besides the results the
// Bitrise CLI reports, a step is started while it runs, and when the build is
// aborted, the running step becomes aborted and the steps after it not_started.
var StepStatuses = []string{
	"not_started", "started", "success", "failed", "failed_skippable", "skipped", "skipped_with_run_if",
	"preparation_failed", "aborted", "aborted_with_custom_timeout", "aborted_with_no_output",
}

// FailedStepStatuses are the statuses the "failed" filter matches: every way
// a step can fail the build. failed_skippable is not one, the build went on,
// and neither is aborted, which means the build itself was aborted.
var FailedStepStatuses = []string{"failed", "preparation_failed", "aborted_with_custom_timeout", "aborted_with_no_output"}

// StepsResult is the steps of a build, in execution order. Complete is false
// until the build's log is archived, which happens a little after the build
// finishes: until then Items lists only the steps that have started so far.
type StepsResult struct {
	Items    []Step `json:"items" yaml:"items"`
	Complete bool   `json:"complete" yaml:"complete"`
}

// StepLog is a step run of a build with its log.
type StepLog struct {
	Step `yaml:",inline"`
	Log  string `json:"log" yaml:"log"`
}

// StepLogsResult is the steps of a build with their logs, in execution order.
// Complete is false until the build's log is archived; until then the logs
// are empty, and Items lists only the steps that have started so far.
type StepLogsResult struct {
	Items    []StepLog `json:"items" yaml:"items"`
	Complete bool      `json:"complete" yaml:"complete"`
}

// LogResult is a build's full log. Complete is false until the log is
// archived; until then Log holds only what has been logged so far.
type LogResult struct {
	Log      string `json:"log" yaml:"log"`
	Complete bool   `json:"complete" yaml:"complete"`
}

// TestResultsResult is the test report of a build: its top-level suites.
type TestResultsResult struct {
	TestSuites []TestSuite `json:"test_suites" yaml:"test_suites"`
}

// TestCasesResult is the test cases of a build as one list.
type TestCasesResult struct {
	Items []FlatTestCase `json:"items" yaml:"items"`
}

// FlatTestCase is a test case of TestCasesResult. SuitePath names the suites
// the report nests it in, outermost first, which can differ from TestSuites.
type FlatTestCase struct {
	TestCase  `yaml:",inline"`
	SuitePath []string `json:"suite_path" yaml:"suite_path"`
}

// TestSuite is one suite of a build's test report. The counts and duration
// are the suite's own totals as reported, and stay so when a filter leaves
// out some of its test cases.
type TestSuite struct {
	Name         string      `json:"name" yaml:"name"`
	TestCount    int         `json:"test_count" yaml:"test_count"`
	FailureCount int         `json:"failure_count" yaml:"failure_count"`
	ErrorCount   int         `json:"error_count" yaml:"error_count"`
	SkippedCount int         `json:"skipped_count" yaml:"skipped_count"`
	DurationMS   int64       `json:"duration_ms" yaml:"duration_ms"`
	TestCases    []TestCase  `json:"test_cases" yaml:"test_cases"`
	TestSuites   []TestSuite `json:"test_suites" yaml:"test_suites"`
}

// TestCase is one test case of a suite. Runs lists its attempts when it was
// retried. TestSuites names the suites the test case originally belonged to,
// which can differ from where the report nests it, and Identifier is the test
// framework's own identifier of it, when the report gives one.
type TestCase struct {
	Name       string    `json:"name" yaml:"name"`
	ClassName  string    `json:"class_name,omitempty" yaml:"class_name,omitempty"`
	TestSuites []string  `json:"test_suites,omitempty" yaml:"test_suites,omitempty"`
	Identifier string    `json:"identifier,omitempty" yaml:"identifier,omitempty"`
	Status     string    `json:"status" yaml:"status"`
	Message    string    `json:"message,omitempty" yaml:"message,omitempty"`
	DurationMS int64     `json:"duration_ms" yaml:"duration_ms"`
	Flaky      bool      `json:"flaky" yaml:"flaky"`
	Runs       []TestRun `json:"runs,omitempty" yaml:"runs,omitempty"`
}

// TestRun is one attempt of a retried test case.
type TestRun struct {
	Name       string `json:"name,omitempty" yaml:"name,omitempty"`
	Status     string `json:"status" yaml:"status"`
	Message    string `json:"message,omitempty" yaml:"message,omitempty"`
	DurationMS int64  `json:"duration_ms" yaml:"duration_ms"`
}

// TestStatuses lists every status a test case can have.
var TestStatuses = []string{"passed", "failed", "skipped", "error"}

// TestSortFields lists the fields test cases can be sorted by. Ascending
// status order puts error first, then failed, skipped and passed.
var TestSortFields = []string{"duration", "name", "status"}

// TestSortOrders lists the directions of a test case sort.
var TestSortOrders = []string{"asc", "desc"}

// MaxTestResultsLimit is the most test cases one request can be limited to.
const MaxTestResultsLimit = 1000

// TestResultsFilter narrows, sorts and limits a test report. Every set field
// must match. Statuses matches any of the listed statuses. Suite is the exact
// name of a suite at any depth, and keeps that suite's whole subtree.
// ClassName is an exact class name. Name is a case-insensitive substring of a
// test case's name as listed (TestCaseDisplayName). SortBy sorts the suites at every level and
// the test cases within each suite, and SortOrder, which needs SortBy, sets
// its direction. Limit keeps the first test cases of the whole build in that
// order, or in report order without SortBy.
// Name is matched on the client, everything else on the server.
type TestResultsFilter struct {
	Statuses  []string
	Suite     string
	ClassName string
	Name      string
	Flaky     *bool
	SortBy    string
	SortOrder string
	Limit     int
}

// IsSet reports whether the filter can leave out test cases. Sorting alone
// does not.
func (f TestResultsFilter) IsSet() bool {
	return len(f.Statuses) > 0 || f.Suite != "" || f.ClassName != "" || f.Name != "" || f.Flaky != nil || f.Limit > 0
}

// Service exposes build operations to the cmd layer.
type Service struct {
	client *bitriseapi.Client
}

// NewService returns a Service backed by the given API client. The client
// must be non-nil — every method makes a network call.
func NewService(client *bitriseapi.Client) *Service {
	return &Service{client: client}
}

// Trigger starts a new build for the given app + workflow.
// Endpoint: POST /apps/{app-slug}/builds.
func (s *Service) Trigger(ctx context.Context, req TriggerRequest) (Build, error) {
	if s.client == nil {
		return Build{}, fmt.Errorf("API client not configured")
	}
	if req.AppSlug == "" {
		return Build{}, fmt.Errorf("app ID is required")
	}
	envs := make([]bitriseapi.TriggerBuildEnv, 0, len(req.Environments))
	for _, e := range req.Environments {
		envs = append(envs, bitriseapi.TriggerBuildEnv{MappedTo: e.Key, Value: e.Value, IsExpand: e.IsExpand})
	}
	resp, err := s.client.TriggerBuild(ctx, req.AppSlug, bitriseapi.TriggerBuildRequest{
		HookInfo: bitriseapi.TriggerBuildHookInfo{Type: "bitrise"},
		BuildParams: bitriseapi.TriggerBuildParams{
			WorkflowID:    req.Workflow,
			PipelineID:    req.Pipeline,
			Branch:        req.Branch,
			BranchDest:    req.BranchDest,
			Tag:           req.Tag,
			CommitHash:    req.CommitHash,
			CommitMessage: req.CommitMessage,
			PullRequestID: req.PullRequestID,
			Priority:      req.Priority,
			Stack:         req.Stack,
			MachineTypeID: req.MachineTypeID,
			LicensePoolID: req.LicensePoolID,
			Environments:  envs,
		},
	})
	if err != nil {
		var apiErr *bitriseapi.APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
			return Build{}, fmt.Errorf("app %q not found", req.AppSlug)
		}
		return Build{}, err
	}
	// The response carries none of the source fields, so echo what was sent.
	b := triggerRespToBuild(resp, req.AppSlug)
	b.Branch = req.Branch
	b.Tag = req.Tag
	b.CommitHash = req.CommitHash
	b.CommitMessage = req.CommitMessage
	if b.Workflow == "" {
		b.Workflow = req.Workflow
	}
	return b, nil
}

// List returns one page of builds for an app.
// Endpoint: GET /apps/{app-slug}/builds.
func (s *Service) List(ctx context.Context, opts ListOptions) (ListResult, error) {
	if s.client == nil {
		return ListResult{}, fmt.Errorf("API client not configured")
	}
	if opts.AppSlug == "" {
		return ListResult{}, fmt.Errorf("app is required")
	}
	statusInt, err := parseStatusFilter(opts.Status)
	if err != nil {
		return ListResult{}, err
	}
	apiOpts := bitriseapi.BuildsListOptions{
		SortBy:           opts.SortBy,
		Branch:           opts.Branch,
		Workflow:         opts.Workflow,
		CommitMessage:    opts.CommitMessage,
		TriggerEventType: opts.TriggerEventType,
		PullRequestID:    opts.PullRequestID,
		BuildNumber:      opts.BuildNumber,
		Status:           statusInt,
		IsPipelineBuild:  opts.IsPipelineBuild,
		Limit:            opts.Limit,
		Next:             opts.Cursor,
	}
	if opts.After != nil {
		apiOpts.After = int(opts.After.Unix())
	}
	if opts.Before != nil {
		apiOpts.Before = int(opts.Before.Unix())
	}
	builds, nextCursor, err := s.client.Builds(ctx, opts.AppSlug, apiOpts)
	if err != nil {
		var apiErr *bitriseapi.APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
			return ListResult{}, fmt.Errorf("app %q not found", opts.AppSlug)
		}
		return ListResult{}, err
	}
	items := make([]Build, 0, len(builds))
	for _, b := range builds {
		items = append(items, fromAPI(b, opts.AppSlug))
	}
	return ListResult{Items: items, NextCursor: nextCursor}, nil
}

// View returns details for a single build.
// Endpoint: GET /apps/{app-slug}/builds/{build-slug}.
func (s *Service) View(ctx context.Context, appSlug, buildSlug string) (Build, error) {
	if s.client == nil {
		return Build{}, fmt.Errorf("API client not configured")
	}
	if appSlug == "" {
		return Build{}, fmt.Errorf("app ID is required")
	}
	if buildSlug == "" {
		return Build{}, fmt.Errorf("build ID is required")
	}
	b, err := s.client.Build(ctx, appSlug, buildSlug)
	if err != nil {
		var apiErr *bitriseapi.APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
			return Build{}, fmt.Errorf("build %q not found", buildSlug)
		}
		return Build{}, err
	}
	return fromAPI(b, appSlug), nil
}

// StackImageVersion returns the version of the stack image the build's VM
// booted, e.g. "2-161-0".
// Returns "" and no error for a build whose VM never started: its summary
// exists but has no agent_info.
// Endpoint: GET /apps/{app-slug}/builds/{build-slug}/log/summary.
func (s *Service) StackImageVersion(ctx context.Context, appSlug, buildSlug string) (string, error) {
	if s.client == nil {
		return "", fmt.Errorf("API client not configured")
	}
	summary, err := s.client.BuildLogSummary(ctx, appSlug, buildSlug, nil, "")
	if err != nil {
		return "", err
	}
	return summary.AgentInfo.StackImageVersion, nil
}

// Log streams the build log for the given build to w. For finished builds
// the full archived log is streamed; for in-progress builds the chunks
// available so far are written. It reports whether the log is complete, which
// it is once archived, a little after the build finishes.
// Endpoint: GET /apps/{app-slug}/builds/{build-slug}/log.
func (s *Service) Log(ctx context.Context, appSlug, buildSlug string, w io.Writer) (bool, error) {
	if s.client == nil {
		return false, fmt.Errorf("API client not configured")
	}
	if appSlug == "" {
		return false, fmt.Errorf("app ID is required")
	}
	if buildSlug == "" {
		return false, fmt.Errorf("build ID is required")
	}
	manifest, err := s.client.BuildLog(ctx, appSlug, buildSlug, w)
	if err != nil {
		var apiErr *bitriseapi.APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
			return false, fmt.Errorf("build %q not found", buildSlug)
		}
		return false, err
	}
	return manifest.IsArchived || manifest.ExpiringRawLogURL != "", nil
}

// LogText returns the build log Log would stream, keeping only its last tail
// lines when tail > 0.
func (s *Service) LogText(ctx context.Context, appSlug, buildSlug string, tail int) (LogResult, error) {
	if tail < 0 {
		return LogResult{}, fmt.Errorf("tail must not be negative")
	}
	buf := newLogBuffer(tail)
	complete, err := s.Log(ctx, appSlug, buildSlug, buf)
	if err != nil {
		return LogResult{}, err
	}
	return LogResult{Log: buf.String(), Complete: complete}, nil
}

// Steps returns the steps of a build across all its workflows, in execution
// order. A non-empty status keeps only the steps with that status, except
// "failed", which keeps every step that failed the build (FailedStepStatuses).
// A non-empty stepID keeps only the runs of that step, and non-empty stepUUIDs
// only those step runs. Once the build's log is archived, a stepID or step UUID
// the build has no step for is an error.
// Endpoint: GET /apps/{app-slug}/builds/{build-slug}/log/summary.
func (s *Service) Steps(ctx context.Context, appSlug, buildSlug, status, stepID string, stepUUIDs []string) (StepsResult, error) {
	if s.client == nil {
		return StepsResult{}, fmt.Errorf("API client not configured")
	}
	if appSlug == "" {
		return StepsResult{}, fmt.Errorf("app ID is required")
	}
	if buildSlug == "" {
		return StepsResult{}, fmt.Errorf("build ID is required")
	}
	if err := ValidateStepStatus(status); err != nil {
		return StepsResult{}, err
	}
	var statuses []string
	switch status {
	case "":
	case "failed":
		statuses = FailedStepStatuses
	default:
		statuses = []string{status}
	}
	// The server would leave out a requested step whose status or step ID
	// doesn't match, which would then look missing below, so with stepUUIDs
	// both are matched here instead.
	serverStatuses, serverStepID := statuses, stepID
	if len(stepUUIDs) > 0 {
		serverStatuses, serverStepID = nil, ""
	}
	summary, err := s.client.BuildLogSummary(ctx, appSlug, buildSlug, serverStatuses, serverStepID)
	if err != nil {
		var apiErr *bitriseapi.APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound {
			return StepsResult{}, err
		}
		// A build that has not started running yet has no summary either, so
		// the 404 alone doesn't say whether the build exists.
		b, buildErr := s.client.Build(ctx, appSlug, buildSlug)
		if buildErr != nil {
			if errors.As(buildErr, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
				return StepsResult{}, fmt.Errorf("build %q not found", buildSlug)
			}
			return StepsResult{}, fmt.Errorf("no step summary for build %q, and looking up the build failed: %w", buildSlug, buildErr)
		}
		switch statusString(b.Status) {
		case "in-progress": // includes queued and on-hold builds
			return StepsResult{Items: []Step{}}, nil
		case "aborted", "aborted-with-success": // aborted before any step ran
			return StepsResult{Items: []Step{}, Complete: true}, nil
		}
		return StepsResult{}, fmt.Errorf("build %q has no step summary", buildSlug)
	}
	items := []Step{}
	found := map[string]bool{}
	for _, wf := range summary.Execution.Workflows {
		for _, st := range wf.Steps {
			if len(stepUUIDs) > 0 {
				if !slices.Contains(stepUUIDs, st.UUID) {
					continue
				}
				found[st.UUID] = true
				if len(statuses) > 0 && !slices.Contains(statuses, st.Status) {
					continue
				}
				if stepID != "" && st.StepID != stepID {
					continue
				}
			}
			items = append(items, stepFromAPI(st, wf.WorkflowID))
		}
	}
	// A step that has not started yet is missing from an unarchived summary,
	// so only a final summary proves an ID wrong.
	if summary.IsLogArchived {
		for _, id := range stepUUIDs {
			if !found[id] {
				return StepsResult{}, fmt.Errorf("step %q not found in build %q", id, buildSlug)
			}
		}
		// With a status filter too, an empty result can also mean the step ran
		// with another status, so only a summary filtered by step ID alone
		// tells.
		if len(items) == 0 && stepID != "" && len(stepUUIDs) == 0 {
			exists := false
			if len(statuses) > 0 {
				byID, err := s.client.BuildLogSummary(ctx, appSlug, buildSlug, nil, stepID)
				if err != nil {
					return StepsResult{}, err
				}
				for _, wf := range byID.Execution.Workflows {
					exists = exists || len(wf.Steps) > 0
				}
			}
			if !exists {
				return StepsResult{}, fmt.Errorf("step %q not found in build %q", stepID, buildSlug)
			}
		}
	}
	return StepsResult{Items: items, Complete: summary.IsLogArchived}, nil
}

// StepLogs returns the steps of a build Steps would, each with its log. tail >
// 0 keeps only the last tail lines of each log. Until the build's log is
// archived the step logs are not served, so every log is empty and Complete is
// false.
// Endpoint: GET /apps/{app-slug}/builds/{build-slug}/log/steps/{step-uuid}.
func (s *Service) StepLogs(ctx context.Context, appSlug, buildSlug, status, stepID string, stepUUIDs []string, tail int) (StepLogsResult, error) {
	if tail < 0 {
		return StepLogsResult{}, fmt.Errorf("tail must not be negative")
	}
	steps, err := s.Steps(ctx, appSlug, buildSlug, status, stepID, stepUUIDs)
	if err != nil {
		return StepLogsResult{}, err
	}
	res := StepLogsResult{Items: make([]StepLog, 0, len(steps.Items)), Complete: steps.Complete}
	for _, st := range steps.Items {
		var b strings.Builder
		if steps.Complete {
			if err := s.StepLog(ctx, appSlug, buildSlug, st.ID, tail, &b); err != nil {
				return StepLogsResult{}, err
			}
		}
		res.Items = append(res.Items, StepLog{Step: st, Log: b.String()})
	}
	return res, nil
}

// StepLog writes the log of one step run, identified by its UUID (Step.ID), to
// w: streamed as it downloads, or with tail > 0 only its last tail lines. The
// log is served only once the build's log is archived (StepsResult.Complete);
// before that, nothing is written.
// Endpoint: GET /apps/{app-slug}/builds/{build-slug}/log/steps/{step-uuid}.
func (s *Service) StepLog(ctx context.Context, appSlug, buildSlug, stepUUID string, tail int, w io.Writer) error {
	if s.client == nil {
		return fmt.Errorf("API client not configured")
	}
	if tail < 0 {
		return fmt.Errorf("tail must not be negative")
	}
	dst := w
	var buf interface {
		io.Writer
		String() string
	}
	if tail > 0 {
		buf = newLogBuffer(tail)
		dst = buf
	}
	if err := s.client.BuildStepLog(ctx, appSlug, buildSlug, stepUUID, dst); err != nil {
		return fmt.Errorf("fetch log of step %q: %w", stepUUID, err)
	}
	if buf != nil {
		_, err := io.WriteString(w, buf.String())
		return err
	}
	return nil
}

// logArchiveTimeout bounds WaitForLogArchive. Archiving normally takes a few
// seconds after the build finishes; a log still not archived after this is
// unlikely to be soon.
var logArchiveTimeout = time.Minute

// WaitForLogArchive polls the build's log summary every interval until the
// log is archived, which is when StepLogs can return the step logs, calling
// waiting once if the first poll finds it not archived yet. It gives up
// without an error after logArchiveTimeout, leaving StepLogs to report the
// log as incomplete, and so does a build without a summary, leaving the error
// to StepLogs.
func (s *Service) WaitForLogArchive(ctx context.Context, appSlug, buildSlug string, interval time.Duration, waiting func()) error {
	if s.client == nil {
		return fmt.Errorf("API client not configured")
	}
	if interval <= 0 {
		interval = 3 * time.Second
	}
	// The timeout also bounds an in-flight request, so a slow response can't
	// stretch the wait or turn giving up into an error.
	dctx, cancel := context.WithTimeout(ctx, logArchiveTimeout)
	defer cancel()
	for first := true; ; first = false {
		summary, err := s.client.BuildLogSummary(dctx, appSlug, buildSlug, nil, "")
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if dctx.Err() != nil {
				return nil
			}
			var apiErr *bitriseapi.APIError
			if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
				return nil
			}
			return err
		}
		if summary.IsLogArchived {
			return nil
		}
		if first && waiting != nil {
			waiting()
		}
		select {
		case <-dctx.Done():
			return ctx.Err()
		case <-time.After(interval):
		}
	}
}

// ValidateStepStatus checks a step status filter: empty, or one of
// StepStatuses.
func ValidateStepStatus(status string) error {
	if status != "" && !slices.Contains(StepStatuses, status) {
		return fmt.Errorf("unknown step status %q (expected: %s)", status, strings.Join(StepStatuses, ", "))
	}
	return nil
}

// TestResults returns the test report of a finished build, narrowed by f.
// When f is set, suites left with no test cases and no child suites are
// dropped.
// Endpoint: GET /apps/{app-slug}/builds/{build-slug}/test-results.
func (s *Service) TestResults(ctx context.Context, appSlug, buildSlug string, f TestResultsFilter) (TestResultsResult, error) {
	if err := s.checkTestResultsRequest(appSlug, buildSlug, f); err != nil {
		return TestResultsResult{}, err
	}
	resp, err := s.client.BuildTestResults(ctx, appSlug, buildSlug, f.query())
	if err != nil {
		return TestResultsResult{}, testResultsError(err, buildSlug)
	}
	suites := testSuitesFromAPI(resp.TestSuites, strings.ToLower(f.Name))
	if f.Name != "" && f.SortBy != "" {
		sortTestSuites(suites, f)
	}
	if f.Name != "" && f.Limit > 0 {
		suites = limitTestCases(suites, f)
	}
	return TestResultsResult{TestSuites: suites}, nil
}

// TestCases returns the test cases of a finished build as one list, narrowed
// by f, with the sort and limit applied across all suites.
// Endpoint: GET /apps/{app-slug}/builds/{build-slug}/test-cases.
func (s *Service) TestCases(ctx context.Context, appSlug, buildSlug string, f TestResultsFilter) (TestCasesResult, error) {
	if err := s.checkTestResultsRequest(appSlug, buildSlug, f); err != nil {
		return TestCasesResult{}, err
	}
	resp, err := s.client.BuildTestCases(ctx, appSlug, buildSlug, f.query())
	if err != nil {
		return TestCasesResult{}, testResultsError(err, buildSlug)
	}
	name := strings.ToLower(f.Name)
	items := []FlatTestCase{}
	for _, tc := range resp.TestCases {
		if name != "" && !strings.Contains(strings.ToLower(TestCaseDisplayName(tc.ClassName, tc.Name)), name) {
			continue
		}
		items = append(items, FlatTestCase{TestCase: testCaseFromAPI(tc.TestCase), SuitePath: tc.SuitePath})
	}
	// The list comes sorted, so the first ones left by the name filter are
	// the ones the server's limit would have kept.
	if f.Name != "" && f.Limit > 0 && len(items) > f.Limit {
		items = items[:f.Limit]
	}
	return TestCasesResult{Items: items}, nil
}

func (s *Service) checkTestResultsRequest(appSlug, buildSlug string, f TestResultsFilter) error {
	if s.client == nil {
		return fmt.Errorf("API client not configured")
	}
	if appSlug == "" {
		return fmt.Errorf("app ID is required")
	}
	if buildSlug == "" {
		return fmt.Errorf("build ID is required")
	}
	for _, st := range f.Statuses {
		if !slices.Contains(TestStatuses, st) {
			return fmt.Errorf("unknown test status %q (expected: %s)", st, strings.Join(TestStatuses, ", "))
		}
	}
	if f.SortBy != "" && !slices.Contains(TestSortFields, f.SortBy) {
		return fmt.Errorf("unknown sort field %q (expected: %s)", f.SortBy, strings.Join(TestSortFields, ", "))
	}
	if f.SortOrder != "" {
		if !slices.Contains(TestSortOrders, f.SortOrder) {
			return fmt.Errorf("unknown sort order %q (expected: %s)", f.SortOrder, strings.Join(TestSortOrders, ", "))
		}
		if f.SortBy == "" {
			return fmt.Errorf("a sort order needs a sort field")
		}
	}
	if f.Limit < 0 || f.Limit > MaxTestResultsLimit {
		return fmt.Errorf("limit must be between 0 (all) and %d", MaxTestResultsLimit)
	}
	return nil
}

func (f TestResultsFilter) query() bitriseapi.TestResultsQuery {
	q := bitriseapi.TestResultsQuery{
		Statuses:  f.Statuses,
		Suite:     f.Suite,
		ClassName: f.ClassName,
		Flaky:     f.Flaky,
		SortBy:    f.SortBy,
		SortOrder: f.SortOrder,
	}
	// The server would apply the limit before the name filter, which runs on
	// the client, and leave fewer test cases than asked for.
	if f.Name == "" {
		q.Limit = f.Limit
	}
	return q
}

func testResultsError(err error, buildSlug string) error {
	var apiErr *bitriseapi.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case http.StatusBadRequest:
			// Either the build has not finished yet or a filter value is
			// invalid; the message says which.
			if apiErr.Message != "" {
				return errors.New(apiErr.Message)
			}
		case http.StatusForbidden:
			if apiErr.Message != "" {
				return errors.New(apiErr.Message)
			}
			return fmt.Errorf("the plan of the app's workspace does not include test reports")
		case http.StatusNotFound:
			return fmt.Errorf("build %q not found", buildSlug)
		}
	}
	return err
}

// AbortRequest describes a build-abort operation.
type AbortRequest struct {
	AppSlug             string
	BuildSlug           string
	Reason              string
	AbortWithSuccess    bool
	SkipGitStatusReport bool
	SkipNotifications   bool
}

// AbortResult is the CLI-facing result of aborting a build.
type AbortResult struct {
	AppSlug   string `json:"app_id" yaml:"app_id"`
	BuildSlug string `json:"build_id" yaml:"build_id"`
	Status    string `json:"status" yaml:"status"`
}

// Abort stops a running or queued build.
// Endpoint: POST /apps/{app-slug}/builds/{build-slug}/abort.
func (s *Service) Abort(ctx context.Context, req AbortRequest) (AbortResult, error) {
	if s.client == nil {
		return AbortResult{}, fmt.Errorf("API client not configured")
	}
	if req.AppSlug == "" {
		return AbortResult{}, fmt.Errorf("app ID is required")
	}
	if req.BuildSlug == "" {
		return AbortResult{}, fmt.Errorf("build ID is required")
	}
	resp, err := s.client.AbortBuild(ctx, req.AppSlug, req.BuildSlug, bitriseapi.AbortBuildRequest{
		AbortReason:         req.Reason,
		AbortWithSuccess:    req.AbortWithSuccess,
		SkipGitStatusReport: req.SkipGitStatusReport,
		SkipNotifications:   req.SkipNotifications,
	})
	if err != nil {
		var apiErr *bitriseapi.APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
			return AbortResult{}, fmt.Errorf("build %q not found", req.BuildSlug)
		}
		return AbortResult{}, err
	}
	return AbortResult{
		AppSlug:   req.AppSlug,
		BuildSlug: req.BuildSlug,
		Status:    resp.Status,
	}, nil
}

// RebuildRequest describes a build-rebuild operation.
type RebuildRequest struct {
	AppSlug      string
	BuildSlug    string
	RemoteAccess bool
}

// Rebuild starts a new build with the parameters and workflow of a finished
// build. The response has no branch, tag or commit, so the returned Build
// leaves them empty.
// Endpoint: POST /apps/{app-slug}/builds/{build-slug}/rebuild.
func (s *Service) Rebuild(ctx context.Context, req RebuildRequest) (Build, error) {
	if s.client == nil {
		return Build{}, fmt.Errorf("API client not configured")
	}
	if req.AppSlug == "" {
		return Build{}, fmt.Errorf("app ID is required")
	}
	if req.BuildSlug == "" {
		return Build{}, fmt.Errorf("build ID is required")
	}
	resp, err := s.client.RebuildBuild(ctx, req.AppSlug, req.BuildSlug, bitriseapi.RebuildBuildRequest{IsRemote: req.RemoteAccess})
	if err != nil {
		var apiErr *bitriseapi.APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
			return Build{}, fmt.Errorf("build %q not found", req.BuildSlug)
		}
		return Build{}, err
	}
	return triggerRespToBuild(resp, req.AppSlug), nil
}

// fromAPI maps a bitriseapi.Build (wire shape) into the CLI's Build type.
// appSlug comes from the request, not the response, since the API doesn't
// echo it back.
func fromAPI(b bitriseapi.Build, appSlug string) Build {
	out := Build{
		Slug:                    b.Slug,
		AppSlug:                 appSlug,
		BuildNumber:             b.BuildNumber,
		Status:                  statusString(b.Status),
		StatusText:              b.StatusText,
		AbortReason:             b.AbortReason,
		IsOnHold:                b.IsOnHold,
		Rebuildable:             b.Rebuildable,
		Workflow:                b.TriggeredWorkflow,
		PipelineWorkflowID:      b.PipelineWorkflowID,
		Branch:                  b.Branch,
		Tag:                     b.Tag,
		PullRequestID:           b.PullRequestID,
		PullRequestTargetBranch: b.PullRequestTargetBranch,
		PullRequestViewURL:      b.PullRequestViewURL,
		CommitHash:              b.CommitHash,
		CommitMessage:           b.CommitMessage,
		TriggeredBy:             b.TriggeredBy,
		StackIdentifier:         b.StackIdentifier,
		MachineTypeID:           b.MachineTypeID,
		CreditCost:              b.CreditCost,
	}
	if !b.TriggeredAt.IsZero() {
		out.TriggeredAt = b.TriggeredAt.UTC()
	}
	if !b.FinishedAt.IsZero() {
		t := b.FinishedAt.UTC()
		out.FinishedAt = &t
	}
	return out
}

func stepFromAPI(st bitriseapi.BuildExecutionStep, workflow string) Step {
	out := Step{
		ID:           st.UUID,
		Workflow:     workflow,
		StepID:       st.StepID,
		Title:        st.Title,
		Version:      st.Version,
		Status:       st.Status,
		StatusReason: st.StatusReason,
	}
	if !st.StartedAt.IsZero() {
		t := st.StartedAt.UTC()
		out.StartedAt = &t
	}
	if !st.FinishedAt.IsZero() {
		t := st.FinishedAt.UTC()
		out.FinishedAt = &t
	}
	for _, e := range st.Errors {
		out.Errors = append(out.Errors, StepError{Code: e.Code, Message: e.Message})
	}
	return out
}

// testSuitesFromAPI converts suites. A non-empty name, which must be
// lowercase, keeps only the test cases whose TestCaseDisplayName contains it,
// and drops the suites left without test cases and child suites.
func testSuitesFromAPI(suites []bitriseapi.TestSuite, name string) []TestSuite {
	out := []TestSuite{}
	for _, su := range suites {
		ts := TestSuite{
			Name:         su.Name,
			TestCount:    su.TestCount,
			FailureCount: su.FailureCount,
			ErrorCount:   su.ErrorCount,
			SkippedCount: su.SkippedCount,
			DurationMS:   su.DurationInMS,
			TestCases:    []TestCase{},
			TestSuites:   testSuitesFromAPI(su.TestSuites, name),
		}
		for _, tc := range su.TestCases {
			if name == "" || strings.Contains(strings.ToLower(TestCaseDisplayName(tc.ClassName, tc.Name)), name) {
				ts.TestCases = append(ts.TestCases, testCaseFromAPI(tc))
			}
		}
		if name != "" && len(ts.TestCases) == 0 && len(ts.TestSuites) == 0 {
			continue
		}
		out = append(out, ts)
	}
	return out
}

// TestCaseDisplayName is how test results name a test case: Class.name, or
// the name alone when it already starts with the class name, as in Jest
// reports, which give the full name as both.
func TestCaseDisplayName(className, name string) string {
	if className == "" || strings.HasPrefix(name, className) {
		return name
	}
	return className + "." + name
}

// limitTestCases keeps the first limit test cases in the order the server
// applies its own limit in: all test cases of the build ranked together by
// the sort, or in the order listed without one, ties keeping that order. It
// drops the suites left without any.
func limitTestCases(suites []TestSuite, f TestResultsFilter) []TestSuite {
	var ranked []*TestCase
	var collect func(suites []TestSuite)
	collect = func(suites []TestSuite) {
		for i := range suites {
			for j := range suites[i].TestCases {
				ranked = append(ranked, &suites[i].TestCases[j])
			}
			collect(suites[i].TestSuites)
		}
	}
	collect(suites)

	if f.SortBy != "" {
		slices.SortStableFunc(ranked, func(a, b *TestCase) int {
			return orderTestCases(*a, *b, f)
		})
	}
	kept := map[*TestCase]bool{}
	for _, tc := range ranked[:min(f.Limit, len(ranked))] {
		kept[tc] = true
	}
	return keepTestCases(suites, kept)
}

// sortTestSuites orders the suites at every level by their first test case, as
// the server does. The server sorts before the name filter, which runs on the
// client and can change which test case comes first. Suites without test cases
// go last. It returns the first test case of suites.
func sortTestSuites(suites []TestSuite, f TestResultsFilter) *TestCase {
	type keyedSuite struct {
		suite TestSuite
		first *TestCase
	}
	keyed := make([]keyedSuite, len(suites))
	for i := range suites {
		first := sortTestSuites(suites[i].TestSuites, f)
		// A suite's own test cases are already sorted; on a tie the server
		// takes the suite's own over its nested suites'.
		if len(suites[i].TestCases) > 0 && (first == nil || orderTestCases(suites[i].TestCases[0], *first, f) <= 0) {
			first = &suites[i].TestCases[0]
		}
		keyed[i] = keyedSuite{suite: suites[i], first: first}
	}
	slices.SortStableFunc(keyed, func(a, b keyedSuite) int {
		switch {
		case a.first == nil && b.first == nil:
			return 0
		case a.first == nil:
			return 1
		case b.first == nil:
			return -1
		}
		return orderTestCases(*a.first, *b.first, f)
	})
	for i, k := range keyed {
		suites[i] = k.suite
	}
	if len(keyed) == 0 {
		return nil
	}
	return keyed[0].first
}

func orderTestCases(a, b TestCase, f TestResultsFilter) int {
	order := compareTestCases(a, b, f.SortBy)
	if f.SortOrder == "desc" {
		return -order
	}
	return order
}

func compareTestCases(a, b TestCase, sortBy string) int {
	switch sortBy {
	case "duration":
		return cmp.Compare(a.DurationMS, b.DurationMS)
	case "name":
		return cmp.Compare(testCaseSortName(a), testCaseSortName(b))
	case "status":
		return cmp.Compare(testStatusRank(a.Status), testStatusRank(b.Status))
	}
	return 0
}

// testCaseSortName is the server's name sort key: class_name.name, ignoring
// case. Unlike TestCaseDisplayName, it keeps a class name the name already
// starts with.
func testCaseSortName(tc TestCase) string {
	if tc.ClassName == "" {
		return strings.ToLower(tc.Name)
	}
	return strings.ToLower(tc.ClassName + "." + tc.Name)
}

func testStatusRank(status string) int {
	if i := slices.Index(testStatusSortOrder, status); i >= 0 {
		return i
	}
	return len(testStatusSortOrder)
}

var testStatusSortOrder = []string{"error", "failed", "skipped", "passed"}

func keepTestCases(suites []TestSuite, kept map[*TestCase]bool) []TestSuite {
	out := []TestSuite{}
	for _, su := range suites {
		cases := []TestCase{}
		for i := range su.TestCases {
			if kept[&su.TestCases[i]] {
				cases = append(cases, su.TestCases[i])
			}
		}
		nested := keepTestCases(su.TestSuites, kept)
		if len(cases) == 0 && len(nested) == 0 {
			continue
		}
		su.TestCases = cases
		su.TestSuites = nested
		out = append(out, su)
	}
	return out
}

// testIdentifierProperty is the test case property test reports use for the
// test framework's own identifier.
const testIdentifierProperty = "test-identifier"

func testCaseFromAPI(tc bitriseapi.TestCase) TestCase {
	out := TestCase{
		Name:       tc.Name,
		ClassName:  tc.ClassName,
		TestSuites: tc.TestSuites,
		Status:     tc.Status,
		Message:    tc.Message,
		DurationMS: tc.DurationInMS,
		Flaky:      tc.Flaky,
	}
	for _, p := range tc.Properties {
		if p.Key == testIdentifierProperty {
			out.Identifier = p.Value
			break
		}
	}
	for _, r := range tc.Runs {
		out.Runs = append(out.Runs, TestRun{Name: r.Name, Status: r.Status, Message: r.Message, DurationMS: r.DurationInMS})
	}
	return out
}

// triggerRespToBuild collapses the trigger (or rebuild) response into our
// Build shape, preferring the modern Results[0] over the deprecated top-level
// fields.
func triggerRespToBuild(resp bitriseapi.TriggerBuildResponse, appSlug string) Build {
	slug := resp.BuildSlug
	number := resp.BuildNumber
	url := resp.BuildURL
	workflow := resp.TriggeredWorkflow
	if len(resp.Results) > 0 {
		r := resp.Results[0]
		if r.BuildSlug != "" {
			slug = r.BuildSlug
		}
		if r.BuildNumber != 0 {
			number = r.BuildNumber
		}
		if r.BuildURL != "" {
			url = r.BuildURL
		}
		if r.TriggeredWorkflow != "" {
			workflow = r.TriggeredWorkflow
		}
	}
	return Build{
		Slug:        slug,
		AppSlug:     appSlug,
		BuildNumber: number,
		Status:      "in-progress",
		StatusText:  resp.Message,
		Workflow:    workflow,
		TriggeredAt: time.Now().UTC(),
		BuildURL:    url,
	}
}

// statusString translates the API's integer status into a stable string for
// --format json/yml. Unknown values fall through as the integer for
// forward-compat with new statuses.
func statusString(n int) string {
	switch n {
	case 0:
		return "in-progress"
	case 1:
		return "success"
	case 2:
		return "failed"
	case 3:
		return "aborted"
	case 4:
		return "aborted-with-success"
	default:
		return strconv.Itoa(n)
	}
}

// parseStatusFilter is the inverse of statusString. Returns a nil pointer
// (not an error) when s is empty, signaling "no filter requested".
func parseStatusFilter(s string) (*int, error) {
	if s == "" {
		return nil, nil
	}
	var n int
	switch s {
	case "in-progress":
		n = 0
	case "success":
		n = 1
	case "failed":
		n = 2
	case "aborted":
		n = 3
	case "aborted-with-success":
		n = 4
	default:
		return nil, fmt.Errorf("unknown build status %q (expected: in-progress, success, failed, aborted, aborted-with-success)", s)
	}
	return &n, nil
}

// newLogBuffer returns a buffer that keeps everything written to it, or only
// the last tail lines when tail > 0.
func newLogBuffer(tail int) interface {
	io.Writer
	fmt.Stringer
} {
	if tail > 0 {
		return &tailBuffer{n: tail}
	}
	return &strings.Builder{}
}

// tailBuffer keeps the last n lines written to it, so a long log is never held
// whole. A trailing newline ends the last line rather than starting one.
type tailBuffer struct {
	n int
	// lines holds the last complete lines, newline included, as a ring
	// starting at next once it has n lines.
	lines []string
	next  int
	cur   []byte
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	written := len(p)
	for {
		i := bytes.IndexByte(p, '\n')
		if i < 0 {
			t.cur = append(t.cur, p...)
			return written, nil
		}
		line := string(append(t.cur, p[:i+1]...))
		t.cur = t.cur[:0]
		p = p[i+1:]
		if len(t.lines) < t.n {
			t.lines = append(t.lines, line)
			continue
		}
		t.lines[t.next] = line
		t.next = (t.next + 1) % t.n
	}
}

func (t *tailBuffer) String() string {
	lines := append(slices.Clone(t.lines[t.next:]), t.lines[:t.next]...)
	if len(t.cur) > 0 && len(lines) == t.n {
		lines = lines[1:]
	}
	return strings.Join(lines, "") + string(t.cur)
}
