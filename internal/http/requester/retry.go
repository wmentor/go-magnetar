package requester

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
)

const (
	retryMaxAttempts = 20
	retryInitDelay   = 15 * time.Second
	retryMaxDelay    = 15 * time.Minute
)

var errRetryExhausted = errors.New("requester: retry attempts exhausted")

// retryClient wraps a plugin.Client and retries failed requests with
// exponential backoff: 15s, 30s, 1m, 2m, ..., capped at 15 minutes.
// Maximum number of attempts is 20 (1 initial + 19 retries).
type retryClient struct {
	wrapped plugin.Client
	printer printer.Printer
}

func newRetryClient(wrapped plugin.Client, p printer.Printer) *retryClient {
	return &retryClient{wrapped: wrapped, printer: p}
}

func (r *retryClient) Do(req *http.Request) (*http.Response, error) {
	// Prepare GetBody function for retry attempts.
	getBody := req.GetBody
	if getBody == nil && req.Body != nil {
		// Read body once and create GetBody function.
		bodyBytes, err := io.ReadAll(req.Body)
		req.Body.Close()
		if err != nil {
			return nil, err
		}
		getBody = func() (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(bodyBytes)), nil
		}
	}

	delay := retryInitDelay

	for attempt := range retryMaxAttempts {
		// Clone request preserving original context.
		reqCopy := req.Clone(req.Context())
		if getBody != nil {
			body, err := getBody()
			if err != nil {
				return nil, err
			}
			reqCopy.Body = body
		}

		resp, err := r.wrapped.Do(reqCopy)
		if err == nil && resp != nil && resp.StatusCode < 500 {
			return resp, nil
		}

		// Last attempt — return whatever we got.
		if attempt == retryMaxAttempts-1 {
			if err != nil {
				r.printer.Error("retry: attempts exhausted", "url", req.URL.String(), "err", err)
				return nil, errors.Join(err, errRetryExhausted)
			}
			return resp, nil
		}

		// Log retry attempt.
		if err != nil {
			r.printer.Error("retry: request failed, will retry", "url", req.URL.String(), "attempt", attempt+1, "err", err)
		} else {
			r.printer.Error("retry: server error, will retry", "url", req.URL.String(), "attempt", attempt+1, "status", resp.StatusCode)
		}

		// Wait before retry, but respect context cancellation.
		select {
		case <-req.Context().Done():
			return nil, req.Context().Err()
		case <-time.After(delay):
		}

		delay *= 2
		if delay > retryMaxDelay {
			delay = retryMaxDelay
		}
	}

	// Unreachable.
	return nil, errRetryExhausted
}
