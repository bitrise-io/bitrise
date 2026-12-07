package bitriseapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuilds_PathAndQueryParams(t *testing.T) {
	var gotPath, gotQuery string
	srv := newFakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(`{"data":[],"paging":{"next":""}}`))
	})

	status := 1
	pipelineBuild := true
	_, _, err := newAPIClient(t, srv.URL, "t").Builds(context.Background(), "my-app", BuildsListOptions{
		Branch:          "main",
		Workflow:        "deploy",
		Status:          &status,
		IsPipelineBuild: &pipelineBuild,
		Limit:           20,
		Next:            "cur",
	})
	require.NoError(t, err)
	assert.Equal(t, "/apps/my-app/builds", gotPath)
	q, err := url.ParseQuery(gotQuery)
	require.NoError(t, err)
	assert.Equal(t, "main", q.Get("branch"))
	assert.Equal(t, "deploy", q.Get("workflow"))
	assert.Equal(t, "1", q.Get("status"))
	assert.Equal(t, "true", q.Get("is_pipeline_build"))
	assert.Equal(t, "20", q.Get("limit"))
	assert.Equal(t, "cur", q.Get("next"))
}

func TestBuilds_StatusZeroIsValidFilter(t *testing.T) {
	var gotQuery string
	srv := newFakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(`{"data":[]}`))
	})

	zero := 0
	_, _, err := newAPIClient(t, srv.URL, "t").Builds(context.Background(), "my-app", BuildsListOptions{Status: &zero})
	require.NoError(t, err)
	q, err := url.ParseQuery(gotQuery)
	require.NoError(t, err)
	assert.Equal(t, "0", q.Get("status"))
}

func TestBuilds_NoStatusOmitsParam(t *testing.T) {
	var gotQuery string
	srv := newFakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(`{"data":[]}`))
	})

	_, _, err := newAPIClient(t, srv.URL, "t").Builds(context.Background(), "my-app", BuildsListOptions{})
	require.NoError(t, err)
	q, err := url.ParseQuery(gotQuery)
	require.NoError(t, err)
	assert.False(t, q.Has("status"), "status query param should be omitted when filter is nil")
}

func TestBuilds_ParsesResponse(t *testing.T) {
	srv := newFakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{
  "data": [
    {
      "slug": "build-1",
      "build_number": 42,
      "status": 1,
      "status_text": "success",
      "branch": "main",
      "triggered_workflow": "primary",
      "commit_hash": "deadbeef",
      "triggered_at": "2026-05-06T10:00:00Z",
      "finished_at": "2026-05-06T10:05:00Z"
    }
  ],
  "paging": {"next": "cursor-abc"}
}`))
	})

	builds, next, err := newAPIClient(t, srv.URL, "t").Builds(context.Background(), "my-app", BuildsListOptions{})
	require.NoError(t, err)
	require.Len(t, builds, 1)
	b := builds[0]
	assert.Equal(t, "build-1", b.Slug)
	assert.Equal(t, 42, b.BuildNumber)
	assert.Equal(t, 1, b.Status)
	assert.False(t, b.TriggeredAt.IsZero())
	assert.False(t, b.FinishedAt.IsZero())
	assert.Equal(t, "cursor-abc", next)
}

func TestBuild_Single(t *testing.T) {
	var gotPath string
	srv := newFakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(`{"data":{"slug":"build-xyz","build_number":7,"status":2,"status_text":"failed","triggered_workflow":"deploy"}}`))
	})

	b, err := newAPIClient(t, srv.URL, "t").Build(context.Background(), "my-app", "build-xyz")
	require.NoError(t, err)
	assert.Equal(t, "/apps/my-app/builds/build-xyz", gotPath)
	assert.Equal(t, "build-xyz", b.Slug)
	assert.Equal(t, 7, b.BuildNumber)
	assert.Equal(t, 2, b.Status)
	assert.Equal(t, "deploy", b.TriggeredWorkflow)
}

func TestTriggerBuild_RequestAndResponse(t *testing.T) {
	var gotMethod, gotPath, gotContentType string
	var gotBody []byte
	srv := newFakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotContentType = r.Header.Get("Content-Type")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{
  "build_slug": "new-build-001",
  "build_number": 99,
  "build_url": "https://app.bitrise.io/build/new-build-001",
  "triggered_workflow": "deploy",
  "status": "ok",
  "message": "Build triggered"
}`))
	})

	resp, err := newAPIClient(t, srv.URL, "t").TriggerBuild(context.Background(), "my-app", TriggerBuildRequest{
		HookInfo: TriggerBuildHookInfo{Type: "bitrise"},
		BuildParams: TriggerBuildParams{
			WorkflowID: "deploy",
			Branch:     "release/2.0",
			CommitHash: "abc123",
		},
	})
	require.NoError(t, err)
	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/apps/my-app/builds", gotPath)
	assert.Equal(t, "application/json", gotContentType)

	var sent map[string]any
	require.NoError(t, json.Unmarshal(gotBody, &sent))
	hi, _ := sent["hook_info"].(map[string]any)
	assert.Equal(t, "bitrise", hi["type"])
	bp, _ := sent["build_params"].(map[string]any)
	assert.Equal(t, "deploy", bp["workflow_id"])
	assert.Equal(t, "release/2.0", bp["branch"])
	assert.Equal(t, "abc123", bp["commit_hash"])

	assert.Equal(t, "new-build-001", resp.BuildSlug)
	assert.Equal(t, 99, resp.BuildNumber)
	assert.NotEmpty(t, resp.BuildURL)
}

func TestTriggerBuild_PropagatesAPIError(t *testing.T) {
	srv := newFakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"workflow_id is required"}`))
	})

	_, err := newAPIClient(t, srv.URL, "t").TriggerBuild(context.Background(), "my-app", TriggerBuildRequest{})
	require.Error(t, err)
	apiErr, ok := err.(*APIError)
	require.True(t, ok, "expected *APIError, got %T", err)
	assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
}

func TestAbortBuild_RequestAndResponse(t *testing.T) {
	var gotMethod, gotPath string
	var gotBody []byte
	srv := newFakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	resp, err := newAPIClient(t, srv.URL, "t").AbortBuild(context.Background(), "my-app", "build-1", AbortBuildRequest{
		AbortReason:      "no longer needed",
		AbortWithSuccess: true,
	})
	require.NoError(t, err)
	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/apps/my-app/builds/build-1/abort", gotPath)
	assert.Equal(t, AbortBuildResponse{Status: "ok"}, resp)
	assert.JSONEq(t, `{"abort_reason":"no longer needed","abort_with_success":true}`, string(gotBody))
}

func TestAbortBuild_PropagatesAPIError(t *testing.T) {
	srv := newFakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"build not found"}`))
	})

	_, err := newAPIClient(t, srv.URL, "t").AbortBuild(context.Background(), "my-app", "missing", AbortBuildRequest{})
	require.Error(t, err)
	apiErr, ok := err.(*APIError)
	require.True(t, ok, "expected *APIError, got %T", err)
	assert.Equal(t, http.StatusNotFound, apiErr.StatusCode)
}

func TestRebuildBuild_RequestAndResponse(t *testing.T) {
	tests := []struct {
		name     string
		req      RebuildBuildRequest
		wantBody string
	}{
		{name: "default", req: RebuildBuildRequest{}, wantBody: `{}`},
		{name: "remote access", req: RebuildBuildRequest{IsRemote: true}, wantBody: `{"is_remote":true}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotMethod, gotPath string
			var gotBody []byte
			srv := newFakeServer(t, func(w http.ResponseWriter, r *http.Request) {
				gotMethod = r.Method
				gotPath = r.URL.Path
				gotBody, _ = io.ReadAll(r.Body)
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"build_slug":"new-build","build_number":8,"triggered_workflow":"deploy"}`))
			})

			resp, err := newAPIClient(t, srv.URL, "t").RebuildBuild(context.Background(), "my-app", "build-1", tt.req)
			require.NoError(t, err)
			assert.Equal(t, http.MethodPost, gotMethod)
			assert.Equal(t, "/apps/my-app/builds/build-1/rebuild", gotPath)
			assert.JSONEq(t, tt.wantBody, string(gotBody))
			assert.Equal(t, "new-build", resp.BuildSlug)
			assert.Equal(t, 8, resp.BuildNumber)
			assert.Equal(t, "deploy", resp.TriggeredWorkflow)
		})
	}
}

func TestBuildLog_StreamsArchivedURL(t *testing.T) {
	var gotAuthHeader string
	rawSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuthHeader = r.Header.Get("Authorization")
		_, _ = w.Write([]byte("FULL ARCHIVED LOG CONTENT\n"))
	}))
	t.Cleanup(rawSrv.Close)

	apiSrv := newFakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"is_archived":          true,
			"expiring_raw_log_url": rawSrv.URL,
		})
	})

	var buf bytes.Buffer
	manifest, err := newAPIClient(t, apiSrv.URL, "t").BuildLog(context.Background(), "my-app", "my-build", &buf)
	require.NoError(t, err)
	assert.True(t, manifest.IsArchived)
	assert.Contains(t, buf.String(), "FULL ARCHIVED LOG CONTENT")
	assert.Empty(t, gotAuthHeader, "the presigned URL must not receive our Authorization header")
}

func TestBuildLog_StreamsChunksWhenNotArchived(t *testing.T) {
	apiSrv := newFakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{
  "is_archived": false,
  "log_chunks": [
    {"chunk": "first chunk\n", "position": 0},
    {"chunk": "second chunk\n", "position": 1}
  ]
}`))
	})

	var buf bytes.Buffer
	manifest, err := newAPIClient(t, apiSrv.URL, "t").BuildLog(context.Background(), "my-app", "my-build", &buf)
	require.NoError(t, err)
	assert.False(t, manifest.IsArchived)
	assert.Contains(t, buf.String(), "first chunk")
	assert.Contains(t, buf.String(), "second chunk")
}

func TestBuildLog_OutOfOrderChunksAreSorted(t *testing.T) {
	apiSrv := newFakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{
  "is_archived": false,
  "log_chunks": [
    {"chunk": "b\n", "position": 1},
    {"chunk": "a\n", "position": 0}
  ]
}`))
	})

	var buf bytes.Buffer
	_, err := newAPIClient(t, apiSrv.URL, "t").BuildLog(context.Background(), "my-app", "my-build", &buf)
	require.NoError(t, err)
	assert.Equal(t, "a\nb\n", buf.String())
}

func TestBuildLog_PropagatesManifestError(t *testing.T) {
	apiSrv := newFakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"build not found"}`))
	})

	var buf bytes.Buffer
	_, err := newAPIClient(t, apiSrv.URL, "t").BuildLog(context.Background(), "my-app", "missing", &buf)
	require.Error(t, err)
	assert.Empty(t, buf.String(), "buffer should be untouched on error")
}

func TestBuildLogManifest_SendsAfterTimestampParam(t *testing.T) {
	var gotQuery string
	srv := newFakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(`{"is_archived":false}`))
	})

	_, err := newAPIClient(t, srv.URL, "t").BuildLogManifest(context.Background(), "my-app", "my-build", "ts-abc")
	require.NoError(t, err)
	q, err := url.ParseQuery(gotQuery)
	require.NoError(t, err)
	assert.Equal(t, "ts-abc", q.Get("after_timestamp"))
}

func TestBuildLogManifest_OmitsAfterTimestampWhenEmpty(t *testing.T) {
	var gotQuery string
	srv := newFakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(`{"is_archived":false}`))
	})

	_, err := newAPIClient(t, srv.URL, "t").BuildLogManifest(context.Background(), "my-app", "my-build", "")
	require.NoError(t, err)
	q, err := url.ParseQuery(gotQuery)
	require.NoError(t, err)
	assert.False(t, q.Has("after_timestamp"), "after_timestamp should be omitted on first call")
}

func TestBuildLogManifest_ParsesNextAfterTimestamp(t *testing.T) {
	srv := newFakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{
  "is_archived": false,
  "next_after_timestamp": "2026-05-06T10:01:00Z",
  "log_chunks": [{"chunk": "hello\n", "position": 0}]
}`))
	})

	manifest, err := newAPIClient(t, srv.URL, "t").BuildLogManifest(context.Background(), "my-app", "my-build", "")
	require.NoError(t, err)
	assert.Equal(t, "2026-05-06T10:01:00Z", manifest.NextAfterTimestamp)
	require.Len(t, manifest.LogChunks, 1)
	assert.Equal(t, "hello\n", manifest.LogChunks[0].Chunk)
}

func TestBuildLogSummary_PathAndStackImageVersion(t *testing.T) {
	var gotPath string
	srv := newFakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(`{
  "agent_info": {"stack_image_version": "2-161-0", "machine_type": "g2.mac.m4.5c-14g"},
  "app_id": "my-app",
  "execution": {"workflows": [{"steps": [{"step_id": "git-clone"}]}]},
  "is_log_archived": true
}`))
	})

	summary, err := newAPIClient(t, srv.URL, "t").BuildLogSummary(context.Background(), "my-app", "my-build", nil, "")
	require.NoError(t, err)
	assert.Equal(t, "/apps/my-app/builds/my-build/log/summary", gotPath)
	assert.Equal(t, "2-161-0", summary.AgentInfo.StackImageVersion)
}

func TestBuildLogSummary_PropagatesAPIError(t *testing.T) {
	srv := newFakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})

	_, err := newAPIClient(t, srv.URL, "t").BuildLogSummary(context.Background(), "my-app", "my-build", nil, "")
	var apiErr *APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusNotFound, apiErr.StatusCode)
}

func TestBuildStepLog_ConcatenatesArchivedMessages(t *testing.T) {
	var gotAuthHeader string
	rawSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuthHeader = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`[{"message":"first\n","level":"normal"},{"message":"second\n","level":"error"}]`))
	}))
	t.Cleanup(rawSrv.Close)

	var gotPath string
	apiSrv := newFakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = fmt.Fprintf(w, `{"expiring_raw_log_url":%q}`, rawSrv.URL)
	})

	var log strings.Builder
	require.NoError(t, newAPIClient(t, apiSrv.URL, "t").BuildStepLog(context.Background(), "my-app", "my-build", "step-1", &log))
	assert.Equal(t, "/apps/my-app/builds/my-build/log/steps/step-1", gotPath)
	assert.Equal(t, "first\nsecond\n", log.String())
	assert.Empty(t, gotAuthHeader, "the presigned URL must not receive our Authorization header")
}

func TestBuildStepLog_EmptyWithoutArchiveURL(t *testing.T) {
	for _, body := range []string{
		`{"log_chunks":[],"next_before_timestamp":null,"next_after_timestamp":null}`,
		`{"log_chunks":null,"next_before_timestamp":null,"next_after_timestamp":null}`,
	} {
		apiSrv := newFakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(body))
		})

		var log strings.Builder
		require.NoError(t, newAPIClient(t, apiSrv.URL, "t").BuildStepLog(context.Background(), "my-app", "my-build", "step-1", &log))
		assert.Empty(t, log.String())
	}
}

func TestBuildStepLog_RejectsMalformedArchive(t *testing.T) {
	for _, body := range []string{"not json", `{"message":"a"}`, `[{"message":"a"}`, `[{"message":1}]`, `[{"message":"a"}] x`, `[{"message":"a"}] []`} {
		rawSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(body))
		}))
		t.Cleanup(rawSrv.Close)
		apiSrv := newFakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = fmt.Fprintf(w, `{"expiring_raw_log_url":%q}`, rawSrv.URL)
		})

		err := newAPIClient(t, apiSrv.URL, "t").BuildStepLog(context.Background(), "my-app", "my-build", "step-1", io.Discard)
		require.ErrorContains(t, err, "decode step log", "body %q", body)
	}
}

func TestBuildLogSummary_PathAndParse(t *testing.T) {
	var gotPath string
	srv := newFakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(`{
  "app_id": "my-app",
  "is_log_archived": true,
  "execution": {
    "workflows": [{
      "uuid": "wf-1",
      "workflow_id": "primary",
      "steps": [
        {"uuid": "s-1", "step_id": "git-clone", "title": "Git clone", "version": "8.5.1", "status": "success",
         "started_at": "2026-10-19T13:25:35Z", "finished_at": "2026-10-19T13:25:38.793Z"},
        {"uuid": "s-2", "step_id": "script", "title": "Tests", "status": "failed",
         "errors": [{"code": 1, "message": "exit status 1"}]}
      ]
    }]
  }
}`))
	})

	summary, err := newAPIClient(t, srv.URL, "t").BuildLogSummary(context.Background(), "my-app", "my-build", nil, "")
	require.NoError(t, err)
	assert.Equal(t, "/apps/my-app/builds/my-build/log/summary", gotPath)
	assert.True(t, summary.IsLogArchived)
	require.Len(t, summary.Execution.Workflows, 1)
	wf := summary.Execution.Workflows[0]
	assert.Equal(t, "primary", wf.WorkflowID)
	require.Len(t, wf.Steps, 2)
	assert.Equal(t, "s-1", wf.Steps[0].UUID)
	assert.Equal(t, "8.5.1", wf.Steps[0].Version)
	assert.Equal(t, time.Date(2026, 10, 19, 13, 25, 38, 793_000_000, time.UTC), wf.Steps[0].FinishedAt.UTC())
	assert.Equal(t, []BuildStepError{{Code: 1, Message: "exit status 1"}}, wf.Steps[1].Errors)
	assert.True(t, wf.Steps[1].StartedAt.IsZero())
}

func TestBuildTestResults_PathAndParse(t *testing.T) {
	var gotPath string
	srv := newFakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(`{"test_suites": [{
  "name": "LoginTests", "test_count": 2, "failure_count": 1, "error_count": 0, "skipped_count": 0, "duration_in_ms": 1500,
  "test_cases": [
    {"name": "testRetry", "class_name": "LoginTests", "status": "passed", "duration_in_ms": 1300, "flaky": true,
     "runs": [{"name": "run 1", "status": "failed", "message": "timeout", "duration_in_ms": 900}]},
    {"name": "testWrongPassword", "class_name": "LoginTests", "status": "failed", "message": "boom", "duration_in_ms": 200,
     "test_suites": ["AppTests", "LoginTests"], "properties": [{"key": "test-identifier", "value": "LoginTests/testWrongPassword()"}]}
  ],
  "test_suites": [{"name": "SSO", "test_count": 0, "test_cases": [], "test_suites": []}]
}]}`))
	})

	res, err := newAPIClient(t, srv.URL, "t").BuildTestResults(context.Background(), "my-app", "my-build", TestResultsQuery{})
	require.NoError(t, err)
	assert.Equal(t, "/apps/my-app/builds/my-build/test-results", gotPath)
	require.Len(t, res.TestSuites, 1)
	su := res.TestSuites[0]
	assert.Equal(t, "LoginTests", su.Name)
	assert.Equal(t, 2, su.TestCount)
	assert.Equal(t, 1, su.FailureCount)
	assert.Equal(t, int64(1500), su.DurationInMS)
	require.Len(t, su.TestCases, 2)
	assert.True(t, su.TestCases[0].Flaky)
	assert.Equal(t, []TestRun{{Name: "run 1", Status: "failed", Message: "timeout", DurationInMS: 900}}, su.TestCases[0].Runs)
	assert.Equal(t, "boom", su.TestCases[1].Message)
	assert.Equal(t, []string{"AppTests", "LoginTests"}, su.TestCases[1].TestSuites)
	assert.Equal(t, []TestProperty{{Key: "test-identifier", Value: "LoginTests/testWrongPassword()"}}, su.TestCases[1].Properties)
	require.Len(t, su.TestSuites, 1)
	assert.Equal(t, "SSO", su.TestSuites[0].Name)
}

func TestBuildTestCases_PathQueryAndParse(t *testing.T) {
	var gotPath string
	var gotQuery url.Values
	srv := newFakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQuery = r.URL.Path, r.URL.Query()
		_, _ = w.Write([]byte(`{"test_cases": [
  {"name": "testSAML", "class_name": "SSOTests", "status": "error", "message": "crashed", "duration_in_ms": 300,
   "test_suites": ["SSO"], "properties": [{"key": "test-identifier", "value": "SSOTests/testSAML()"}],
   "suite_path": ["LoginTests", "SSO"], "test_case_identifier": "SSOTests/testSAML()"}
]}`))
	})

	res, err := newAPIClient(t, srv.URL, "t").BuildTestCases(context.Background(), "my-app", "my-build", TestResultsQuery{SortBy: "duration", SortOrder: "desc", Limit: 20})
	require.NoError(t, err)
	assert.Equal(t, "/apps/my-app/builds/my-build/test-cases", gotPath)
	assert.Equal(t, url.Values{"sort_by": {"duration"}, "sort_order": {"desc"}, "limit": {"20"}}, gotQuery)
	assert.Equal(t, []FlatTestCase{{
		TestCase: TestCase{
			Name: "testSAML", ClassName: "SSOTests", Status: "error", Message: "crashed", DurationInMS: 300,
			TestSuites: []string{"SSO"}, Properties: []TestProperty{{Key: "test-identifier", Value: "SSOTests/testSAML()"}},
		},
		SuitePath: []string{"LoginTests", "SSO"},
	}}, res.TestCases)
}

func TestBuildLogSummary_Query(t *testing.T) {
	var gotQuery url.Values
	srv := newFakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query()
		_, _ = w.Write([]byte(`{}`))
	})
	c := newAPIClient(t, srv.URL, "t")

	_, err := c.BuildLogSummary(context.Background(), "my-app", "my-build", nil, "")
	require.NoError(t, err)
	assert.Empty(t, gotQuery)

	_, err = c.BuildLogSummary(context.Background(), "my-app", "my-build", []string{"failed", "aborted"}, "xcode-test")
	require.NoError(t, err)
	assert.Equal(t, url.Values{"status": {"failed", "aborted"}, "step_id": {"xcode-test"}}, gotQuery)
}

func TestBuildTestResults_Query(t *testing.T) {
	var gotQuery url.Values
	srv := newFakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query()
		_, _ = w.Write([]byte(`{"test_suites": []}`))
	})
	c := newAPIClient(t, srv.URL, "t")

	_, err := c.BuildTestResults(context.Background(), "my-app", "my-build", TestResultsQuery{})
	require.NoError(t, err)
	assert.Empty(t, gotQuery)

	notFlaky := false
	_, err = c.BuildTestResults(context.Background(), "my-app", "my-build", TestResultsQuery{
		Statuses: []string{"failed", "error"}, Suite: "Login Tests", ClassName: "LoginTests", Flaky: &notFlaky,
		SortBy: "duration", SortOrder: "desc", Limit: 20,
	})
	require.NoError(t, err)
	assert.Equal(t, url.Values{
		"status":     {"failed", "error"},
		"suite":      {"Login Tests"},
		"class_name": {"LoginTests"},
		"flaky":      {"false"},
		"sort_by":    {"duration"},
		"sort_order": {"desc"},
		"limit":      {"20"},
	}, gotQuery)
}
