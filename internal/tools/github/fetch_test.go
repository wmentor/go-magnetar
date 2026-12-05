// Package github unit tests for the GitHub tools.
//
// This file contains unit tests for the FetchAdvisory method, which fetches a
// GitHub Security Advisory and formats it as Markdown. The config, the printer,
// the HTTP client and its factory are mocks, so no request leaves the test.
// The tests cover:
//   - A valid advisory ID: the request and the Markdown
//   - The tool disabled
//   - An advisory ID the API does not know (404)
//   - An error status from the API, and a request that fails
//   - A malformed JSON response
//   - A context that times out before the client answers
//
// Tests follow table-driven patterns with t.Parallel() for concurrent execution.

package github

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/plugin/testdata"
	"github.com/wmentor/go-magnetar/internal/printer"
	printerdata "github.com/wmentor/go-magnetar/internal/printer/testdata"
)

const (
	testAdvisoryID    = "GHSA-abcd-1234-wxyz"
	testGitHubToken   = "test-token"
	testGitHubBaseURL = "https://api.github.com"
)

const testAdvisoryJSON = `{
	"ghsa_id": "GHSA-abcd-1234-wxyz",
	"cve_id": "CVE-2026-12345",
	"summary": "Path traversal in example-lib",
	"description": "A crafted archive writes outside the target directory.",
	"severity": "high",
	"published_at": "2026-11-01T10:00:00Z",
	"updated_at": "2026-11-02T10:00:00Z",
	"references": ["https://example.com/advisories/1"],
	"vulnerabilities": [{
		"package": {"ecosystem": "go", "name": "example.com/example-lib"},
		"vulnerable_version_range": "< 1.4.2",
		"first_patched_version": "1.4.2"
	}]
}`

var errConnectionReset = errors.New("connection reset by peer")

// newAdvisoryTools returns GitHubTools built on mocks. With enabled false the
// config turns the tool off and nothing else may be called. Otherwise client
// answers the one request FetchAdvisory makes.
func newAdvisoryTools(t *testing.T, enabled bool, client *testdata.Client) *GitHubTools {
	t.Helper()

	cfg := testdata.NewConfig(t)
	cfg.EXPECT().Bool("github.enable").Return(enabled)
	prt := printerdata.NewPrinter(t)
	factory := testdata.NewClientFactory(t)

	if enabled {
		cfg.EXPECT().String("github.base_url").Return(testGitHubBaseURL)
		cfg.EXPECT().String("github.api_key").Return(testGitHubToken)
		prt.EXPECT().ToolCall(printer.IconSearch, "github_advisory", "advisory", mock.Anything).Return()
		factory.EXPECT().Get().Return(client)
		factory.EXPECT().Put(client).Return()
	}

	return New(cfg, prt, factory, nil)
}

// response returns an HTTP response with the given status and body.
func response(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestFetchAdvisory(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		enabled    bool
		advisoryID string
		timeout    time.Duration
		do         func(t *testing.T, req *http.Request) (*http.Response, error)
		want       []string
		wantErr    []string
		wantErrIs  error
	}{
		{
			name:       "valid advisory ID",
			enabled:    true,
			advisoryID: testAdvisoryID,
			do: func(t *testing.T, req *http.Request) (*http.Response, error) {
				t.Helper()
				assert.Equal(t, http.MethodGet, req.Method)
				assert.Equal(t, "/advisories/"+testAdvisoryID, req.URL.Path)
				assert.Equal(t, "Bearer "+testGitHubToken, req.Header.Get("Authorization"))
				assert.Equal(t, "application/vnd.github+json", req.Header.Get("Accept"))
				assert.Equal(t, "2026-03-10", req.Header.Get("X-GitHub-Api-Version"))
				return response(http.StatusOK, testAdvisoryJSON), nil
			},
			want: []string{
				"# Path traversal in example-lib\n\n",
				"**GHSA ID:** GHSA-abcd-1234-wxyz\n\n",
				"**CVE ID:** CVE-2026-12345\n\n",
				"**Severity:** high\n\n",
				"## Description\n\nA crafted archive writes outside the target directory.\n\n",
				"- https://example.com/advisories/1\n",
				"**Package:** example.com/example-lib (go)\n\n",
			},
		},
		{
			name:       "tool disabled",
			enabled:    false,
			advisoryID: testAdvisoryID,
			wantErr:    []string{"github tool is disabled"},
		},
		{
			name:       "advisory ID the API does not know",
			enabled:    true,
			advisoryID: "GHSA-0000-0000-0000",
			do: func(t *testing.T, req *http.Request) (*http.Response, error) {
				t.Helper()
				assert.Equal(t, "/advisories/GHSA-0000-0000-0000", req.URL.Path)
				return response(http.StatusNotFound, `{"message":"Not Found"}`), nil
			},
			wantErr: []string{
				"github_advisory: advisory GHSA-0000-0000-0000 returned status 404",
				`{"message":"Not Found"}`,
			},
		},
		{
			name:       "error status from the API",
			enabled:    true,
			advisoryID: testAdvisoryID,
			do: func(t *testing.T, _ *http.Request) (*http.Response, error) {
				t.Helper()
				return response(http.StatusInternalServerError, "upstream unavailable"), nil
			},
			wantErr: []string{
				"github_advisory: advisory " + testAdvisoryID + " returned status 500",
				"upstream unavailable",
			},
		},
		{
			name:       "request that fails",
			enabled:    true,
			advisoryID: testAdvisoryID,
			do: func(t *testing.T, _ *http.Request) (*http.Response, error) {
				t.Helper()
				return nil, errConnectionReset
			},
			wantErr:   []string{"github_advisory: failed to fetch advisory"},
			wantErrIs: errConnectionReset,
		},
		{
			name:       "malformed JSON",
			enabled:    true,
			advisoryID: testAdvisoryID,
			do: func(t *testing.T, _ *http.Request) (*http.Response, error) {
				t.Helper()
				return response(http.StatusOK, `{"ghsa_id": "GHSA-abcd-1234-wxyz", "summary": `), nil
			},
			wantErr: []string{"github_advisory: failed to parse response"},
		},
		{
			name:       "context times out before the client answers",
			enabled:    true,
			advisoryID: testAdvisoryID,
			timeout:    20 * time.Millisecond,
			do: func(t *testing.T, req *http.Request) (*http.Response, error) {
				t.Helper()
				<-req.Context().Done()
				return nil, req.Context().Err()
			},
			wantErr:   []string{"github_advisory: failed to fetch advisory"},
			wantErrIs: context.DeadlineExceeded,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var client *testdata.Client
			if tt.do != nil {
				client = testdata.NewClient(t)
				client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
					return tt.do(t, req)
				})
			}
			g := newAdvisoryTools(t, tt.enabled, client)

			ctx := context.Background()
			if tt.timeout > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, tt.timeout)
				t.Cleanup(cancel)
			}

			got, err := g.FetchAdvisory(ctx, tt.advisoryID)

			if len(tt.wantErr) > 0 {
				require.Error(t, err)
				assert.Empty(t, got)
				for _, want := range tt.wantErr {
					assert.Contains(t, err.Error(), want)
				}
				if tt.wantErrIs != nil {
					require.ErrorIs(t, err, tt.wantErrIs)
				}
				return
			}

			require.NoError(t, err)
			for _, want := range tt.want {
				assert.Contains(t, got, want)
			}
		})
	}
}
