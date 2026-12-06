package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/plugin/testdata"
	"github.com/wmentor/go-magnetar/internal/printer"
	printerdata "github.com/wmentor/go-magnetar/internal/printer/testdata"
)

type milestoneIssuesToolCall int

const (
	issuesCallNone milestoneIssuesToolCall = iota
	issuesCallSuccess
	issuesCallFetchErr
	issuesCallStatusErr
	issuesCallParseErr
)

func newMilestoneTools(
	t *testing.T,
	enabled bool,
	baseURL string,
	client *http.Client,
	expectFetch bool,
	issuesCall milestoneIssuesToolCall,
) *GitHubTools {
	t.Helper()

	cfg := testdata.NewConfig(t)
	cfg.EXPECT().Bool("github.enable").Return(enabled)
	if enabled {
		cfg.EXPECT().String("github.base_url").Return(baseURL)
	}

	prt := printerdata.NewPrinter(t)
	factory := testdata.NewClientFactory(t)

	if enabled && expectFetch {
		prt.EXPECT().ToolCall(printer.IconSearch, "github_milestone", "repo", mock.Anything, "milestone", mock.Anything).Return()
		cfg.EXPECT().String("github.base_url").Return(baseURL)
		cfg.EXPECT().String("github.api_key").Return(testGitHubToken)
		factory.EXPECT().Get().Return(client)
		factory.EXPECT().Put(client).Return()

		switch issuesCall {
		case issuesCallSuccess:
			prt.EXPECT().ToolCall(printer.IconSearch, "github_milestone: fetched issues", "count", mock.Anything).Return()
		case issuesCallFetchErr:
			prt.EXPECT().ToolCall(printer.IconError, "github_milestone: failed to fetch issues", "err", mock.Anything).Return()
		case issuesCallStatusErr:
			prt.EXPECT().ToolCall(printer.IconError, "github_milestone: issues endpoint returned error", "status", mock.Anything, "body", mock.Anything).Return()
		case issuesCallParseErr:
			prt.EXPECT().ToolCall(printer.IconError, "github_milestone: failed to parse issues response", "err", mock.Anything).Return()
		case issuesCallNone:
		}
	}

	return New(cfg, prt, factory, nil)
}

func TestFetchMilestone(t *testing.T) {
	t.Parallel()

	const validMilestoneJSON = `{
		"url": "https://api.github.com/repos/octocat/hello-world/milestones/1",
		"html_url": "https://github.com/octocat/hello-world/milestone/1",
		"number": 1,
		"state": "open",
		"title": "v1.0 Release",
		"description": "First stable release.",
		"creator": {"login": "octocat"},
		"open_issues": 1,
		"closed_issues": 2,
		"created_at": "2026-01-01T00:00:00Z",
		"updated_at": "2026-01-05T12:00:00Z",
		"due_on": "2026-02-01T00:00:00Z"
	}`

	tests := []struct {
		name        string
		enabled     bool
		expectFetch bool
		issuesCall  milestoneIssuesToolCall
		repo        string
		milestone   string
		timeout     time.Duration
		closeServer bool
		handler     http.HandlerFunc
		want        []string
		wantErr     []string
		wantErrIs   error
	}{
		{
			name:        "valid milestone with issues",
			enabled:     true,
			expectFetch: true,
			issuesCall:  issuesCallSuccess,
			repo:        "https://github.com/octocat/hello-world",
			milestone:   "1",
			handler: func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodGet, r.Method)
				assert.Equal(t, "Bearer "+testGitHubToken, r.Header.Get("Authorization"))
				assert.Equal(t, "application/vnd.github+json", r.Header.Get("Accept"))
				assert.Equal(t, "2026-03-10", r.Header.Get("X-GitHub-Api-Version"))

				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/repos/octocat/hello-world/milestones/1":
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write([]byte(validMilestoneJSON))
				case "/repos/octocat/hello-world/issues":
					assert.Equal(t, "all", r.URL.Query().Get("state"))
					assert.Equal(t, "1", r.URL.Query().Get("milestone"))
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write([]byte(`[
						{
							"number": 10,
							"title": "Add unit tests",
							"state": "open",
							"labels": [{"name": "testing"}],
							"user": {"login": "alice"},
							"created_at": "2026-01-02T00:00:00Z",
							"updated_at": "2026-01-03T00:00:00Z",
							"html_url": "https://github.com/octocat/hello-world/issues/10"
						}
					]`))
				default:
					t.Fatalf("unexpected request path: %s", r.URL.Path)
				}
			},
			want: []string{
				"# Milestone #1: v1.0 Release\n\n",
				"**Status:** open\n\n",
				"**Creator:** @octocat\n\n",
				"**Due on:** 2026-02-01T00:00:00Z\n\n",
				"## Description\n\nFirst stable release.\n\n",
				"**Issues:** 1 open, 2 closed\n\n",
				"## Issues (1)\n\n",
				"### [10] Add unit tests\n\n",
				"**URL:** https://github.com/octocat/hello-world/issues/10\n\n",
				"**Labels:** testing\n\n",
			},
		},
		{
			name:        "short repo format without issues",
			enabled:     true,
			expectFetch: true,
			issuesCall:  issuesCallSuccess,
			repo:        "octocat/hello-world",
			milestone:   "1",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/repos/octocat/hello-world/milestones/1":
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write([]byte(validMilestoneJSON))
				case "/repos/octocat/hello-world/issues":
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write([]byte(`[]`))
				default:
					t.Fatalf("unexpected request path: %s", r.URL.Path)
				}
			},
			want: []string{
				"# Milestone #1: v1.0 Release\n\n",
				"**Issues:** 1 open, 2 closed\n\n",
			},
		},
		{
			name:      "tool disabled",
			enabled:   false,
			repo:      "octocat/hello-world",
			milestone: "1",
			wantErr:   []string{"github tool is disabled"},
		},
		{
			name:        "invalid repository URL",
			enabled:     true,
			expectFetch: false,
			repo:        "invalid-repo-url",
			milestone:   "1",
			wantErr:     []string{"github_milestone: failed to parse repository URL"},
		},
		{
			name:        "milestone API returns 404 not found",
			enabled:     true,
			expectFetch: true,
			issuesCall:  issuesCallNone,
			repo:        "octocat/hello-world",
			milestone:   "999",
			handler: func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/repos/octocat/hello-world/milestones/999", r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"message":"Not Found"}`))
			},
			wantErr: []string{
				"github_milestone: milestone #999 returned status 404",
				`{"message":"Not Found"}`,
			},
		},
		{
			name:        "milestone API returns 500 server error",
			enabled:     true,
			expectFetch: true,
			issuesCall:  issuesCallNone,
			repo:        "octocat/hello-world",
			milestone:   "1",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte("internal server error"))
			},
			wantErr: []string{
				"github_milestone: milestone #1 returned status 500",
				"internal server error",
			},
		},
		{
			name:        "network error when server is closed",
			enabled:     true,
			expectFetch: true,
			issuesCall:  issuesCallNone,
			repo:        "octocat/hello-world",
			milestone:   "1",
			closeServer: true,
			handler:     func(http.ResponseWriter, *http.Request) {},
			wantErr:     []string{"github_milestone: failed to fetch milestone"},
		},
		{
			name:        "malformed milestone JSON response",
			enabled:     true,
			expectFetch: true,
			issuesCall:  issuesCallNone,
			repo:        "octocat/hello-world",
			milestone:   "1",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"number": 1, "title": `))
			},
			wantErr: []string{"github_milestone: failed to parse response"},
		},
		{
			name:        "context timeout",
			enabled:     true,
			expectFetch: true,
			issuesCall:  issuesCallNone,
			repo:        "octocat/hello-world",
			milestone:   "1",
			timeout:     20 * time.Millisecond,
			handler: func(_ http.ResponseWriter, r *http.Request) {
				<-r.Context().Done()
			},
			wantErr:   []string{"github_milestone: failed to fetch milestone"},
			wantErrIs: context.DeadlineExceeded,
		},
		{
			name:        "issues endpoint returns error status",
			enabled:     true,
			expectFetch: true,
			issuesCall:  issuesCallStatusErr,
			repo:        "octocat/hello-world",
			milestone:   "1",
			handler: func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/repos/octocat/hello-world/milestones/1":
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write([]byte(validMilestoneJSON))
				case "/repos/octocat/hello-world/issues":
					w.WriteHeader(http.StatusInternalServerError)
					_, _ = w.Write([]byte("issues unavailable"))
				default:
					t.Fatalf("unexpected request path: %s", r.URL.Path)
				}
			},
			want: []string{
				"# Milestone #1: v1.0 Release\n\n",
				"**Issues:** 1 open, 2 closed\n\n",
			},
		},
		{
			name:        "issues endpoint returns malformed JSON",
			enabled:     true,
			expectFetch: true,
			issuesCall:  issuesCallParseErr,
			repo:        "octocat/hello-world",
			milestone:   "1",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/repos/octocat/hello-world/milestones/1":
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write([]byte(validMilestoneJSON))
				case "/repos/octocat/hello-world/issues":
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write([]byte(`[{"number": 10, `))
				default:
					t.Fatalf("unexpected request path: %s", r.URL.Path)
				}
			},
			want: []string{
				"# Milestone #1: v1.0 Release\n\n",
				"**Issues:** 1 open, 2 closed\n\n",
			},
		},
		{
			name:        "issues endpoint network error",
			enabled:     true,
			expectFetch: true,
			issuesCall:  issuesCallFetchErr,
			repo:        "octocat/hello-world",
			milestone:   "1",
			handler: func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/repos/octocat/hello-world/milestones/1":
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write([]byte(validMilestoneJSON))
				case "/repos/octocat/hello-world/issues":
					hj, ok := w.(http.Hijacker)
					require.True(t, ok)
					conn, _, err := hj.Hijack()
					require.NoError(t, err)
					_ = conn.Close()
				default:
					t.Fatalf("unexpected request path: %s", r.URL.Path)
				}
			},
			want: []string{
				"# Milestone #1: v1.0 Release\n\n",
				"**Issues:** 1 open, 2 closed\n\n",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var baseURL string
			var client *http.Client
			if tt.handler != nil {
				srv := httptest.NewServer(tt.handler)
				baseURL = srv.URL
				client = srv.Client()
				if tt.closeServer {
					srv.Close()
				} else {
					t.Cleanup(srv.Close)
				}
			} else {
				baseURL = testGitHubBaseURL
			}

			g := newMilestoneTools(t, tt.enabled, baseURL, client, tt.expectFetch, tt.issuesCall)

			ctx := context.Background()
			if tt.timeout > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, tt.timeout)
				t.Cleanup(cancel)
			}

			got, err := g.FetchMilestone(ctx, tt.repo, tt.milestone)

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
