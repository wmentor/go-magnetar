package requester

import (
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
)

// stubClient is a minimal plugin.Client for unit tests.
type stubClient struct {
	fn func(req *http.Request) (*http.Response, error)
}

func (s *stubClient) Do(req *http.Request) (*http.Response, error) {
	return s.fn(req)
}

var stubPrinter = printer.New(io.Discard, false)

func TestRetryClient_Success(t *testing.T) {
	t.Parallel()

	inner := &stubClient{fn: func(_ *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK}, nil
	}}

	rc := newRetryClient(inner, stubPrinter)
	req, _ := http.NewRequest(http.MethodGet, "http://example.com", nil)

	resp, err := rc.Do(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

// Verify retryClient satisfies plugin.Client.
func TestRetryClient_ImplementsPluginClient(t *testing.T) {
	t.Parallel()

	var _ plugin.Client = (*retryClient)(nil)
}

// Verify factory.GetRetrier returns a working retrier.
func TestFactory_GetRetrier(t *testing.T) {
	t.Parallel()

	factory := NewFactory(nil, stubPrinter)
	retrier := factory.GetRetrier()
	require.NotNil(t, retrier)

	var _ plugin.Client = retrier
}

// Verify delay progression: 15s, 30s, 1m, 2m, 4m, 8m, 15m (capped).
func TestRetryDelayProgression(t *testing.T) {
	t.Parallel()

	delays := make([]time.Duration, 0, retryMaxAttempts)
	delay := retryInitDelay

	for range retryMaxAttempts {
		delays = append(delays, delay)
		delay *= 2
		if delay > retryMaxDelay {
			delay = retryMaxDelay
		}
	}

	require.Equal(t, 15*time.Second, delays[0])
	require.Equal(t, 30*time.Second, delays[1])
	require.Equal(t, time.Minute, delays[2])
	require.Equal(t, 2*time.Minute, delays[3])
	require.Equal(t, 4*time.Minute, delays[4])
	require.Equal(t, 8*time.Minute, delays[5])
	require.Equal(t, 15*time.Minute, delays[6])
	// All subsequent delays should be capped at 15 minutes.
	for i := 7; i < len(delays); i++ {
		require.Equal(t, retryMaxDelay, delays[i])
	}
}

func TestRetryClient_NoRetryOnSuccess(t *testing.T) {
	t.Parallel()

	calls := 0
	inner := &stubClient{fn: func(_ *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: http.StatusOK}, nil
	}}

	rc := newRetryClient(inner, stubPrinter)
	req, _ := http.NewRequest(http.MethodGet, "http://example.com", nil)

	resp, err := rc.Do(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, 1, calls, "should not retry on success")
}

func TestRetryClient_NoRetryOn4xx(t *testing.T) {
	t.Parallel()

	calls := 0
	inner := &stubClient{fn: func(_ *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: http.StatusBadRequest}, nil
	}}

	rc := newRetryClient(inner, stubPrinter)
	req, _ := http.NewRequest(http.MethodGet, "http://example.com", nil)

	resp, err := rc.Do(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	require.Equal(t, 1, calls, "should not retry on 4xx")
}
