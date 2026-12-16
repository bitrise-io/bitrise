package httpfetch

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/hashicorp/go-retryablehttp"
	"github.com/stretchr/testify/require"
)

// The stalling servers use real sockets, which rules out testing/synctest, so
// these tests use millisecond bounds instead.

// stallingServer runs prelude on every request, then never finishes the response.
func stallingServer(t *testing.T, prelude func(w http.ResponseWriter)) *httptest.Server {
	t.Helper()
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		prelude(w)
		select {
		case <-r.Context().Done():
		case <-done:
		}
	}))
	// Close waits for the handlers to return, so unblock them first: cleanups
	// run in reverse registration order.
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(done) })
	return srv
}

// newTestClient is the production client stack with the given header timeout
// and a millisecond retry backoff.
func newTestClient(t *testing.T, responseHeaderTimeout time.Duration) *client {
	t.Helper()
	c := &client{httpClient: newRetryingClient(testLogger{t}, responseHeaderTimeout)}
	rt := c.httpClient.Transport.(*retryablehttp.RoundTripper)
	rt.Client.RetryWaitMin = time.Millisecond
	rt.Client.RetryWaitMax = time.Millisecond
	return c
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestNewClientPinsTheRetryPolicyAndHeaderTimeout(t *testing.T) {
	rt := NewClient(testLogger{t}).(*client).httpClient.Transport.(*retryablehttp.RoundTripper)

	require.Equal(t, retryMax, rt.Client.RetryMax)
	require.Equal(t, retryWaitMin, rt.Client.RetryWaitMin)
	require.Equal(t, retryWaitMax, rt.Client.RetryWaitMax)
	require.Equal(t, DefaultResponseHeaderTimeout, rt.Client.HTTPClient.Transport.(*http.Transport).ResponseHeaderTimeout)
}

func TestHeaderTimeoutFailsEachAttemptAgainstASilentServer(t *testing.T) {
	var requests atomic.Int32
	srv := stallingServer(t, func(http.ResponseWriter) { requests.Add(1) })
	c := newTestClient(t, 20*time.Millisecond)

	_, err := c.Get(t.Context(), srv.URL)

	var netErr net.Error
	require.ErrorAs(t, err, &netErr)
	require.True(t, netErr.Timeout())
	require.Contains(t, err.Error(), "timeout awaiting response headers")
	// The client can give up on an attempt before the server's handler has run.
	require.Eventually(t, func() bool { return requests.Load() == 1+retryMax }, 5*time.Second, 5*time.Millisecond)
}

func TestRetryAfterIsCappedAtRetryWaitMax(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			w.Header().Set("Retry-After", "3600")
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	body, err := newTestClient(t, DefaultResponseHeaderTimeout).Get(ctx, srv.URL)

	require.NoError(t, err, "the 1h Retry-After should have been capped, not waited out to the deadline")
	require.NoError(t, body.Close())
	require.EqualValues(t, 2, requests.Load())
}

func TestDownloadSetsItsDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var remaining time.Duration
		c := NewWithClient(&http.Client{Transport: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
			deadline, ok := r.Context().Deadline()
			if !ok {
				return nil, errors.New("the request has no deadline")
			}
			remaining = time.Until(deadline)
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("content"))}, nil
		})})

		err := c.Download(t.Context(), filepath.Join(t.TempDir(), "out.bin"), "http://steplib.invalid/step.zip")

		require.NoError(t, err)
		require.Equal(t, DefaultDownloadTimeout, remaining)
	})
}

func TestDownloadLeavesNothingBehindWhenTheBodyStalls(t *testing.T) {
	srv := stallingServer(t, func(w http.ResponseWriter) {
		// t.Errorf, not require: this runs on the server's goroutine.
		if _, err := w.Write([]byte("partial")); err != nil {
			t.Errorf("write partial body: %s", err)
		}
		w.(http.Flusher).Flush()
	})
	destDir := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()

	err := newTestClient(t, DefaultResponseHeaderTimeout).Download(ctx, filepath.Join(destDir, "out.bin"), srv.URL)

	require.ErrorIs(t, err, context.DeadlineExceeded)
	entries, err := os.ReadDir(destDir)
	require.NoError(t, err)
	require.Empty(t, entries, "neither the file nor its temp file may be left behind")
}
