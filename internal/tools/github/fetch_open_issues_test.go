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

func newOpenIssuesTools(t *testing.T, enabled bool, baseURL string, client *http.Client, expectFetch bool) *GitHubTools {
	t.Helper()

	cfg := testdata.NewConfig(t)
	cfg.EXPECT().Bool("github.enable").Return(enabled)
	if enabled {
		cfg.EXPECT().String("github.base_url").Return(baseURL)
	}

	prt := printerdata.NewPrinter(t)
	factory := testdata.NewClientFactory(t)

	if enabled && expectFetch {
		prt.EXPECT().ToolCall(printer.IconSearch, "github_open_issues", "repo", mock.Anything).Return()
		cfg.EXPECT().String("github.base_url").Return(baseURL)
		cfg.EXPECT().String("github.api_key").Return(testGitHubToken)
		factory.EXPECT().Get().Return(client)
		factory.EXPECT().Put(client).Return()
	}

	return New(cfg, prt, factory, nil)
}

func TestFetchOpenIssues(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		enabled     bool
		expectFetch bool
		repo        string
		timeout     time.Duration
		closeServer bool
		handler     http.HandlerFunc
		want        []string
		wantErr     []string
		wantErrIs   error
	}{
		{
			name:        "valid repository with open issues",
			enabled:     true,
			expectFetch: true,
			repo:        "https://github.com/octocat/hello-world",
			handler: func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodGet, r.Method)
				assert.Equal(t, "/repos/octocat/hello-world/issues", r.URL.Path)
				assert.Equal(t, "open", r.URL.Query().Get("state"))
				assert.Equal(t, "created", r.URL.Query().Get("sort"))
				assert.Equal(t, "desc", r.URL.Query().Get("direction"))
				assert.Equal(t, "Bearer "+testGitHubToken, r.Header.Get("Authorization"))
				assert.Equal(t, "application/vnd.github+json", r.Header.Get("Accept"))
				assert.Equal(t, "2026-03-10", r.Header.Get("X-GitHub-Api-Version"))

				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`[
					{
						"number": 42,
						"url": "https://api.github.com/repos/octocat/hello-world/issues/42",
						"user": {"login": "alice"},
						"title": "Fix crash on startup",
						"created_at": "2026-12-02T10:00:00Z",
						"state": "open"
					}
				]`))
			},
			want: []string{
				"# Open Issues\n\n",
				"**Total Open Issues:** 1\n\n",
				"| [#42](https://api.github.com/repos/octocat/hello-world/issues/42) | Fix crash on startup | @alice | 2026-12-02T10:00:00Z |",
			},
		},
		{
			name:        "multiple issues preserve descending creation order",
			enabled:     true,
			expectFetch: true,
			repo:        "octocat/hello-world",
			handler: func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/repos/octocat/hello-world/issues", r.URL.Path)
				assert.Equal(t, "created", r.URL.Query().Get("sort"))
				assert.Equal(t, "desc", r.URL.Query().Get("direction"))

				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`[
					{
						"number": 102,
						"url": "https://api.github.com/repos/octocat/hello-world/issues/102",
						"user": {"login": "bob"},
						"title": "Newer issue",
						"created_at": "2026-12-05T12:00:00Z",
						"state": "open"
					},
					{
						"number": 101,
						"url": "https://api.github.com/repos/octocat/hello-world/issues/101",
						"user": {"login": "carol"},
						"title": "Older issue",
						"created_at": "2026-12-01T08:00:00Z",
						"state": "open"
					}
				]`))
			},
			want: []string{
				"**Total Open Issues:** 2\n\n",
				"| [#102](https://api.github.com/repos/octocat/hello-world/issues/102) | Newer issue | @bob | 2026-12-05T12:00:00Z |\n| [#101](https://api.github.com/repos/octocat/hello-world/issues/101) | Older issue | @carol | 2026-12-01T08:00:00Z |",
			},
		},
		{
			name:        "empty issues list",
			enabled:     true,
			expectFetch: true,
			repo:        "octocat/hello-world",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`[]`))
			},
			want: []string{
				"# Open Issues\n\n",
				"No open issues found.\n\n",
			},
		},
		{
			name:    "tool disabled",
			enabled: false,
			repo:    "octocat/hello-world",
			wantErr: []string{"github tool is disabled"},
		},
		{
			name:        "invalid repository URL",
			enabled:     true,
			expectFetch: false,
			repo:        "invalid-repo-url",
			wantErr:     []string{"github_open_issues: failed to parse repository URL"},
		},
		{
			name:        "API returns 404 not found",
			enabled:     true,
			expectFetch: true,
			repo:        "octocat/missing-repo",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"message":"Not Found"}`))
			},
			wantErr: []string{
				"github_open_issues: issues endpoint returned status 404",
				`{"message":"Not Found"}`,
			},
		},
		{
			name:        "API returns 500 server error",
			enabled:     true,
			expectFetch: true,
			repo:        "octocat/hello-world",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte("internal server error"))
			},
			wantErr: []string{
				"github_open_issues: issues endpoint returned status 500",
				"internal server error",
			},
		},
		{
			name:        "network error when server is closed",
			enabled:     true,
			expectFetch: true,
			repo:        "octocat/hello-world",
			closeServer: true,
			handler:     func(w http.ResponseWriter, _ *http.Request) {},
			wantErr:     []string{"github_open_issues: failed to fetch issues"},
		},
		{
			name:        "malformed JSON response",
			enabled:     true,
			expectFetch: true,
			repo:        "octocat/hello-world",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`[{"number": 1, "title": `))
			},
			wantErr: []string{"github_open_issues: failed to parse response"},
		},
		{
			name:        "context timeout",
			enabled:     true,
			expectFetch: true,
			repo:        "octocat/hello-world",
			timeout:     20 * time.Millisecond,
			handler: func(_ http.ResponseWriter, r *http.Request) {
				<-r.Context().Done()
			},
			wantErr:   []string{"github_open_issues: failed to fetch issues"},
			wantErrIs: context.DeadlineExceeded,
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

			g := newOpenIssuesTools(t, tt.enabled, baseURL, client, tt.expectFetch)

			ctx := context.Background()
			if tt.timeout > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, tt.timeout)
				t.Cleanup(cancel)
			}

			got, err := g.FetchOpenIssues(ctx, tt.repo)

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
