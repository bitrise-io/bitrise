package steplibrary

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bitrise-io/bitrise/v3/stepman/internal/httpfetch"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHTTPAPI(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/v2/index/step_ids.json", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"step_ids":["hello-step","git-clone"]}`))
	})
	mux.HandleFunc("/v2/index/steps/hello-step/latest.json", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"step_id":"hello-step","latest":"2.0.0","latest_by_major":{"1":"1.1.0","2":"2.0.0"}}`))
	})
	mux.HandleFunc("/v2/index/steps/hello-step/versions.json", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"step_id":"hello-step","versions":["2.0.0","1.1.0","1.0.0"]}`))
	})
	mux.HandleFunc("/v2/steps/hello-step/step-info.json", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"maintainer":"bitrise","deprecation":null,"asset_urls":["assets/icon.svg"]}`))
	})
	mux.HandleFunc("/v2/steps/hello-step/2.0.0/step.json", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"title":"Hello","summary":"says hi"}`))
	})
	mux.HandleFunc("/v2/steps/hello-step/2.0.0/src.zip", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("PK\x03\x04seed-zip-bytes"))
	})

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	api := NewHTTPAPI(nopLogger{}, []string{srv.URL}, httpfetch.NewWithClient(srv.Client()))
	ctx := t.Context()

	t.Run("GetAllStepIDs", func(t *testing.T) {
		got, gotErr := api.GetAllStepIDs(ctx)
		require.NoError(t, gotErr, "GetAllStepIDs")
		assert.Equal(t, []string{"hello-step", "git-clone"}, got, "step IDs")
	})

	t.Run("GetLatestStepVersions", func(t *testing.T) {
		got, gotErr := api.GetLatestStepVersions(ctx, "hello-step")
		require.NoError(t, gotErr, "GetLatestStepVersions")
		assert.Equal(t, "hello-step", got.StepID, "StepID")
		assert.Equal(t, "2.0.0", got.Latest, "Latest")
		assert.Equal(t, "2.0.0", got.LatestByMajor["2"], "LatestByMajor[2]")
	})

	t.Run("GetAllStepVersions returns only version strings", func(t *testing.T) {
		got, gotErr := api.GetAllStepVersions(ctx, "hello-step")
		require.NoError(t, gotErr, "GetAllStepVersions")
		assert.Equal(t, []string{"2.0.0", "1.1.0", "1.0.0"}, got, "versions")
	})

	t.Run("GetStepGroupInfo", func(t *testing.T) {
		got, gotErr := api.GetStepGroupInfo(ctx, "hello-step")
		require.NoError(t, gotErr, "GetStepGroupInfo")
		assert.Equal(t, "bitrise", got.Maintainer, "Maintainer")
		assert.Nil(t, got.Deprecation, "Deprecation")
		assert.Equal(t, []string{"assets/icon.svg"}, got.AssetURLs, "AssetURLs")
	})

	t.Run("GetStepModel decodes step.json into models.StepModel", func(t *testing.T) {
		got, gotErr := api.GetStepModel(ctx, ResolvedStepVersion{ID: "hello-step", Version: "2.0.0"})
		require.NoError(t, gotErr, "GetStepModel")
		require.NotNil(t, got.Title, "Title")
		assert.Equal(t, "Hello", *got.Title, "Title")
	})

	t.Run("404 surfaces as a typed StatusError", func(t *testing.T) {
		_, gotErr := api.GetLatestStepVersions(ctx, "missing-step")
		require.Error(t, gotErr, "GetLatestStepVersions for missing step")
		var statusErr *httpfetch.StatusError
		require.ErrorAs(t, gotErr, &statusErr)
		assert.Equal(t, http.StatusNotFound, statusErr.Code, "status code")
	})
}

// TestHTTPAPI_fetchJSON_propagatesCloseError verifies the named-return + defer
// pattern in fetchJSONFrom: when decoding succeeds but closing the body fails, the
// close error must surface as the call's error.
func TestHTTPAPI_fetchJSON_propagatesCloseError(t *testing.T) {
	closeErr := errors.New("boom")
	api := NewHTTPAPI(nopLogger{}, []string{"http://example.test"},
		fakeGetFetcher{body: `{"step_ids":["a","b"]}`, closeErr: closeErr})

	_, gotErr := api.GetAllStepIDs(t.Context())
	require.Error(t, gotErr, "GetAllStepIDs")
	require.ErrorIs(t, gotErr, closeErr, "close failure surfaces as the call error")
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestHTTPAPICapsEachInventoryRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var remaining time.Duration
		fetcher := httpfetch.NewWithClient(&http.Client{Transport: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
			deadline, ok := r.Context().Deadline()
			if !ok {
				return nil, errors.New("the request has no deadline")
			}
			remaining = time.Until(deadline)
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"step_ids":[]}`))}, nil
		})})

		_, err := NewHTTPAPI(nopLogger{}, []string{"http://steplib.invalid"}, fetcher).GetAllStepIDs(t.Context())

		require.NoError(t, err)
		require.Equal(t, inventoryTimeout, remaining)
	})
}

func TestHTTPAPIFallback(t *testing.T) {
	const stepIDs = `{"step_ids":["script"]}`
	respond := func(status int, body string) roundTripperFunc {
		return func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
		}
	}
	hang := func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	}

	tests := []struct {
		name            string
		primary, mirror roundTripperFunc
		wantHosts       []string // over two reads
		wantErr         string
	}{
		{name: "primary works", primary: respond(200, stepIDs), wantHosts: []string{"primary", "primary"}},
		{name: "primary returns an error status", primary: respond(502, ""), mirror: respond(200, stepIDs), wantHosts: []string{"primary", "mirror", "mirror"}},
		{name: "primary hangs", primary: hang, mirror: respond(200, stepIDs), wantHosts: []string{"primary", "mirror", "mirror"}},
		{name: "both fail", primary: respond(502, ""), mirror: respond(503, ""), wantHosts: []string{"primary", "mirror", "primary", "mirror"}, wantErr: "503"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var gotHosts []string
				transport := roundTripperFunc(func(r *http.Request) (*http.Response, error) {
					gotHosts = append(gotHosts, r.URL.Host)
					if r.URL.Host == "primary" {
						return tt.primary(r)
					}
					return tt.mirror(r)
				})
				api := NewHTTPAPI(nopLogger{}, []string{"http://primary", "http://mirror"}, httpfetch.NewWithClient(&http.Client{Transport: transport}))

				for range 2 {
					got, err := api.GetAllStepIDs(t.Context())
					if tt.wantErr != "" {
						require.ErrorContains(t, err, tt.wantErr)
						continue
					}
					require.NoError(t, err)
					require.Equal(t, []string{"script"}, got)
				}
				require.Equal(t, tt.wantHosts, gotHosts)
			})
		})
	}
}

type nopLogger struct{}

func (nopLogger) Debugf(string, ...any) {}
func (nopLogger) Errorf(string, ...any) {}
func (nopLogger) Infof(string, ...any)  {}
func (nopLogger) Warnf(string, ...any)  {}
