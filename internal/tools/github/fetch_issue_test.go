package github

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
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
	fetchIssueRepo       = "https://github.com/example/example-lib"
	fetchIssueNumber     = "42"
	fetchIssuePath       = "/repos/example/example-lib/issues/42"
	fetchIssueComments   = fetchIssuePath + "/comments"
	fetchIssueAdvisoryID = "GHSA-abcd-1234-wxyz"
)

const fetchIssueJSON = `{
	"id": 1234,
	"number": 42,
	"title": "Cache behavior",
	"state": "closed",
	"locked": false,
	"body": "The cache returns stale data.",
	"user": {"login": "alice"},
	"labels": [{"name": "bug"}, {"name": "priority:high"}],
	"assignees": [{"login": "bob"}],
	"comments": 2,
	"created_at": "2026-01-02T03:04:05Z",
	"updated_at": "2026-01-03T04:05:06Z",
	"closed_at": "2026-01-04T05:06:07Z",
	"html_url": "https://github.com/example/example-lib/issues/42"
}`

const fetchIssueCommentsJSON = `[
	{
		"id": 1,
		"body": "Thanks for reporting this.",
		"user": {"login": "carol"},
		"created_at": "2026-01-02T04:00:00Z",
		"updated_at": "2026-01-02T04:00:00Z"
	},
	{
		"id": 2,
		"body": "Reproduced on main.",
		"user": {"login": "dave"},
		"created_at": "2026-01-03T05:00:00Z",
		"updated_at": "2026-01-03T05:30:00Z"
	}
]`

const fetchIssueWantMarkdown = "# Issue #42: Cache behavior\n\n" +
	"**Status:** closed\n\n" +
	"**Author:** @alice\n\n" +
	"**Created:** 2026-01-02T03:04:05Z\n\n" +
	"**Updated:** 2026-01-03T04:05:06Z\n\n" +
	"**Closed:** 2026-01-04T05:06:07Z\n\n" +
	"**URL:** https://github.com/example/example-lib/issues/42\n\n" +
	"**Labels:** bug, priority:high\n\n" +
	"**Assignees:** bob\n\n" +
	"## Description\n\nThe cache returns stale data.\n\n" +
	"## Comments (2)\n\n" +
	"### Comment by @carol\n\nThanks for reporting this.\n\n" +
	"**Created:** 2026-01-02T04:00:00Z\n" +
	"**Updated:** 2026-01-02T04:00:00Z\n\n" +
	"---\n\n" +
	"### Comment by @dave\n\nReproduced on main.\n\n" +
	"**Created:** 2026-01-03T05:00:00Z\n" +
	"**Updated:** 2026-01-03T05:30:00Z\n\n" +
	"---\n\n"

var errFetchIssueConnectionReset = errors.New("connection reset by peer")

type fetchIssueRequest struct {
	method        string
	url           string
	query         string
	authorization string
	accept        string
	apiVersion    string
}

func newFetchIssueHTTPTools(
	t *testing.T,
	handler http.HandlerFunc,
	failRequest func(*http.Request) (*http.Response, error, bool),
) (*GitHubTools, *printerdata.Printer, string, <-chan fetchIssueRequest) {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	httpClient := server.Client()
	requests := make(chan fetchIssueRequest, 4)

	client := testdata.NewClient(t)
	client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
		requests <- fetchIssueRequest{
			method:        req.Method,
			url:           req.URL.String(),
			query:         req.URL.RawQuery,
			authorization: req.Header.Get("Authorization"),
			accept:        req.Header.Get("Accept"),
			apiVersion:    req.Header.Get("X-GitHub-Api-Version"),
		}
		if failRequest != nil {
			if resp, err, handled := failRequest(req); handled {
				return resp, err
			}
		}
		return httpClient.Do(req)
	})

	g, prt := newToolsAt(t, server.URL, client)
	return g, prt, server.URL, requests
}

func writeFetchIssueResponse(w http.ResponseWriter, status int, body string) {
	if status == 0 {
		status = http.StatusOK
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

func assertFetchIssueRequests(
	t *testing.T,
	requests <-chan fetchIssueRequest,
	baseURL string,
	wantPaths []string,
) {
	t.Helper()

	for _, path := range wantPaths {
		select {
		case req := <-requests:
			assert.Equal(t, http.MethodGet, req.method)
			assert.Equal(t, baseURL+path, req.url)
			assert.Empty(t, req.query)
			assert.Equal(t, "Bearer "+testGitHubToken, req.authorization)
			assert.Equal(t, "application/vnd.github+json", req.accept)
			assert.Equal(t, "2026-03-10", req.apiVersion)
		case <-time.After(time.Second):
			t.Fatalf("timed out waiting for request to %s", path)
		}
	}

	assert.Empty(t, requests, "unexpected additional HTTP requests")
}

func TestFetchIssue(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name               string
		enabled            bool
		useServer          bool
		repo               string
		issueNum           string
		issueStatus        int
		issueBody          string
		commentsStatus     int
		commentsBody       string
		advisoryStatus     int
		requestError       error
		failPath           string
		waitForIssueCancel bool
		contextMode        string
		logCommentsError   bool
		wantRequestPaths   []string
		wantMarkdown       string
		want               []string
		notWant            []string
		wantErr            []string
		wantErrIs          error
	}{
		{
			name:             "issue with comments and complete Markdown",
			enabled:          true,
			useServer:        true,
			repo:             fetchIssueRepo,
			issueNum:         fetchIssueNumber,
			issueBody:        fetchIssueJSON,
			commentsBody:     fetchIssueCommentsJSON,
			wantRequestPaths: []string{fetchIssuePath, fetchIssueComments},
			wantMarkdown:     fetchIssueWantMarkdown,
		},
		{
			name:             "GHSA ID delegates to advisory fetch",
			enabled:          true,
			useServer:        true,
			repo:             fetchIssueRepo,
			issueNum:         fetchIssueAdvisoryID,
			advisoryStatus:   http.StatusOK,
			wantRequestPaths: []string{"/advisories/" + fetchIssueAdvisoryID},
			want:             []string{"# Path traversal in example-lib", "**GHSA ID:** " + fetchIssueAdvisoryID},
		},
		{
			name:     "tool disabled",
			enabled:  false,
			repo:     fetchIssueRepo,
			issueNum: fetchIssueNumber,
			wantErr:  []string{"github tool is disabled"},
		},
		{
			name:     "invalid repository URL",
			enabled:  true,
			repo:     "example-lib",
			issueNum: fetchIssueNumber,
			wantErr:  []string{"github_issue: failed to parse repository URL", "invalid GitHub repository URL format"},
		},
		{
			name:             "empty issue body",
			enabled:          true,
			useServer:        true,
			repo:             fetchIssueRepo,
			issueNum:         fetchIssueNumber,
			issueBody:        `{"number":42,"title":"Empty body","state":"open","body":"","user":{"login":"alice"},"comments":0,"html_url":"https://github.com/example/example-lib/issues/42"}`,
			wantRequestPaths: []string{fetchIssuePath},
			want:             []string{"# Issue #42: Empty body", "**Status:** open", "**Author:** @alice"},
			notWant:          []string{"## Description", "## Comments"},
		},
		{
			name:             "issue without comments",
			enabled:          true,
			useServer:        true,
			repo:             fetchIssueRepo,
			issueNum:         fetchIssueNumber,
			issueBody:        `{"number":42,"title":"No replies","state":"open","body":"Waiting for feedback.","user":{"login":"alice"},"comments":0,"html_url":"https://github.com/example/example-lib/issues/42"}`,
			wantRequestPaths: []string{fetchIssuePath},
			want:             []string{"# Issue #42: No replies", "Waiting for feedback."},
			notWant:          []string{"## Comments"},
		},
		{
			name:             "locked issue",
			enabled:          true,
			useServer:        true,
			repo:             fetchIssueRepo,
			issueNum:         fetchIssueNumber,
			issueBody:        `{"number":42,"title":"Locked issue","state":"open","locked":true,"body":"Discussion is locked.","user":{"login":"alice"},"comments":0,"html_url":"https://github.com/example/example-lib/issues/42"}`,
			wantRequestPaths: []string{fetchIssuePath},
			want:             []string{"# Issue #42: Locked issue", "**⚠️ This issue is locked**", "Discussion is locked."},
		},
		{
			name:             "issue API returns 404",
			enabled:          true,
			useServer:        true,
			repo:             fetchIssueRepo,
			issueNum:         fetchIssueNumber,
			issueStatus:      http.StatusNotFound,
			issueBody:        `{"message":"Not Found"}`,
			wantRequestPaths: []string{fetchIssuePath},
			wantErr:          []string{"github_issue: issue #42 returned status 404", "Not Found"},
		},
		{
			name:             "issue API returns 500",
			enabled:          true,
			useServer:        true,
			repo:             fetchIssueRepo,
			issueNum:         fetchIssueNumber,
			issueStatus:      http.StatusInternalServerError,
			issueBody:        "upstream unavailable",
			wantRequestPaths: []string{fetchIssuePath},
			wantErr:          []string{"github_issue: issue #42 returned status 500", "upstream unavailable"},
		},
		{
			name:             "issue API returns an unexpected status",
			enabled:          true,
			useServer:        true,
			repo:             fetchIssueRepo,
			issueNum:         fetchIssueNumber,
			issueStatus:      http.StatusForbidden,
			issueBody:        `{"message":"API rate limit exceeded"}`,
			wantRequestPaths: []string{fetchIssuePath},
			wantErr:          []string{"github_issue: issue #42 returned status 403", "API rate limit exceeded"},
		},
		{
			name:             "issue response is malformed JSON",
			enabled:          true,
			useServer:        true,
			repo:             fetchIssueRepo,
			issueNum:         fetchIssueNumber,
			issueBody:        `{"number":42,"title":`,
			wantRequestPaths: []string{fetchIssuePath},
			wantErr:          []string{"github_issue: failed to parse response"},
		},
		{
			name:             "issue request fails",
			enabled:          true,
			useServer:        true,
			repo:             fetchIssueRepo,
			issueNum:         fetchIssueNumber,
			requestError:     errFetchIssueConnectionReset,
			failPath:         fetchIssuePath,
			wantRequestPaths: []string{fetchIssuePath},
			wantErr:          []string{"github_issue: failed to fetch issue"},
			wantErrIs:        errFetchIssueConnectionReset,
		},
		{
			name:             "caller context is already canceled",
			enabled:          true,
			useServer:        true,
			repo:             fetchIssueRepo,
			issueNum:         fetchIssueNumber,
			contextMode:      "canceled",
			wantRequestPaths: []string{fetchIssuePath},
			wantErr:          []string{"github_issue: failed to fetch issue"},
			wantErrIs:        context.Canceled,
		},
		{
			name:               "caller context times out during request",
			enabled:            true,
			useServer:          true,
			repo:               fetchIssueRepo,
			issueNum:           fetchIssueNumber,
			issueBody:          fetchIssueJSON,
			waitForIssueCancel: true,
			contextMode:        "timeout",
			wantRequestPaths:   []string{fetchIssuePath},
			wantErr:            []string{"github_issue: failed to fetch issue"},
			wantErrIs:          context.DeadlineExceeded,
		},
		{
			name:             "comments API failure is logged and tolerated",
			enabled:          true,
			useServer:        true,
			repo:             fetchIssueRepo,
			issueNum:         fetchIssueNumber,
			issueBody:        fetchIssueJSON,
			commentsStatus:   http.StatusInternalServerError,
			commentsBody:     "comments unavailable",
			logCommentsError: true,
			wantRequestPaths: []string{fetchIssuePath, fetchIssueComments},
			want:             []string{"# Issue #42: Cache behavior", "The cache returns stale data."},
			notWant:          []string{"## Comments"},
		},
		{
			name:             "comments request failure is logged and tolerated",
			enabled:          true,
			useServer:        true,
			repo:             fetchIssueRepo,
			issueNum:         fetchIssueNumber,
			issueBody:        fetchIssueJSON,
			requestError:     errFetchIssueConnectionReset,
			failPath:         fetchIssueComments,
			logCommentsError: true,
			wantRequestPaths: []string{fetchIssuePath, fetchIssueComments},
			want:             []string{"# Issue #42: Cache behavior", "The cache returns stale data."},
			notWant:          []string{"## Comments"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var (
				g        *GitHubTools
				prt      *printerdata.Printer
				baseURL  string
				requests <-chan fetchIssueRequest
			)

			if tt.useServer {
				handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					switch r.URL.Path {
					case fetchIssuePath:
						if tt.waitForIssueCancel {
							select {
							case <-r.Context().Done():
								return
							case <-time.After(2 * time.Second):
								writeFetchIssueResponse(w, http.StatusInternalServerError, "request did not time out")
								return
							}
						}
						writeFetchIssueResponse(w, tt.issueStatus, tt.issueBody)
					case fetchIssueComments:
						body := tt.commentsBody
						if body == "" {
							body = fetchIssueCommentsJSON
						}
						writeFetchIssueResponse(w, tt.commentsStatus, body)
					case "/advisories/" + tt.issueNum:
						writeFetchIssueResponse(w, tt.advisoryStatus, testAdvisoryJSON)
					default:
						http.NotFound(w, r)
					}
				})
				failRequest := func(req *http.Request) (*http.Response, error, bool) {
					if tt.requestError != nil && req.URL.Path == tt.failPath {
						return nil, tt.requestError, true
					}
					return nil, nil, false
				}
				g, prt, baseURL, requests = newFetchIssueHTTPTools(t, handler, failRequest)

				if strings.HasPrefix(tt.issueNum, "GHSA-") {
					prt.EXPECT().ToolCall(printer.IconSearch, "github_advisory", "advisory", tt.issueNum).Return()
				} else {
					prt.EXPECT().ToolCall(printer.IconSearch, "github_issue", "repo", tt.repo, "issue", tt.issueNum).Return()
				}
				if tt.logCommentsError {
					prt.EXPECT().ToolCall(
						printer.IconError,
						"github_issue: failed to fetch comments",
						"repo", tt.repo,
						"issue", tt.issueNum,
						"err", mock.Anything,
					).Return()
				}
			} else {
				g, prt = newRepositoryTools(t, tt.enabled, nil)
			}

			ctx := context.Background()
			var cancel context.CancelFunc
			switch tt.contextMode {
			case "canceled":
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "timeout":
				ctx, cancel = context.WithTimeout(ctx, 25*time.Millisecond)
			}
			if cancel != nil {
				t.Cleanup(cancel)
			}

			got, err := g.FetchIssue(ctx, tt.repo, tt.issueNum)

			if len(tt.wantRequestPaths) > 0 {
				assertFetchIssueRequests(t, requests, baseURL, tt.wantRequestPaths)
			}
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
			if tt.wantMarkdown != "" {
				assert.Equal(t, tt.wantMarkdown, got)
			}
			for _, want := range tt.want {
				assert.Contains(t, got, want)
			}
			for _, notWant := range tt.notWant {
				assert.NotContains(t, got, notWant)
			}
		})
	}
}
