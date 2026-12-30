// Package github unit tests for the GitHub tools.
//
// This file contains unit tests for FetchAdvisory, which fetches a GitHub
// Security Advisory, and FetchRepository, which fetches a repository and its
// README. Both format the result as Markdown. The config, the printer, the
// HTTP client and its factory are mocks, so no request leaves the test.
//
// FetchAdvisory cases:
//   - A valid advisory ID: the request and the Markdown
//   - The tool disabled
//   - An advisory ID the API does not know (404)
//   - An error status from the API, and a request that fails
//   - A malformed JSON response
//   - A context that times out before the client answers
//
// FetchRepository cases:
//   - A valid repository with a README: both requests and the Markdown
//   - A README that returns 404, and a README request that fails
//   - The tool disabled, and a repository URL that does not parse
//   - A repository the API does not know (404), and an error status
//   - A malformed JSON response
//
// Both send their requests to github.base_url, and the README request stops
// when the caller's context is cancelled. So do the requests that FetchIssue
// and FetchPullRequest send after their first one, each with its own timeout.
//
// The github.yml files are loaded with the real config, to check that the token
// they refer to reaches the request.
//
// Tests follow table-driven patterns with t.Parallel() for concurrent execution.

package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/config/configure"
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

const (
	testRepository     = "https://github.com/example/example-lib"
	testRepositoryPath = "/repos/example/example-lib"
	testReadme         = "# example-lib\n\nHello from the README.\n"
)

const testRepositoryJSON = `{
	"full_name": "example/example-lib",
	"default_branch": "main",
	"license": {"key": "mit", "name": "MIT License"},
	"language": "Go",
	"forks_count": 3,
	"archived": false,
	"stargazers_count": 42,
	"open_issues_count": 5,
	"topics": ["rag", "cli"],
	"description": "A knowledge base tool.",
	"html_url": "https://github.com/example/example-lib"
}`

// readmeResponse returns a README response whose base64 content is broken by
// a newline, as the GitHub API sends it.
func readmeResponse(t *testing.T) *http.Response {
	t.Helper()

	encoded := base64.StdEncoding.EncodeToString([]byte(testReadme))
	body, err := json.Marshal(map[string]string{
		"name":     "README.md",
		"encoding": "base64",
		"content":  encoded[:16] + "\n" + encoded[16:],
	})
	require.NoError(t, err)

	return response(http.StatusOK, string(body))
}

// newRepositoryTools returns GitHubTools built on mocks for FetchRepository,
// and the printer mock so a case can expect the calls it makes. With enabled
// false the config turns the tool off and nothing else may be called. A nil
// client means no request is expected.
func newRepositoryTools(t *testing.T, enabled bool, client *testdata.Client) (*GitHubTools, *printerdata.Printer) {
	t.Helper()

	cfg := testdata.NewConfig(t)
	cfg.EXPECT().Bool("github.enable").Return(enabled)
	prt := printerdata.NewPrinter(t)
	factory := testdata.NewClientFactory(t)

	if enabled {
		cfg.EXPECT().String("github.base_url").Return(testGitHubBaseURL)
	}
	if client != nil {
		cfg.EXPECT().String("github.api_key").Return(testGitHubToken)
		factory.EXPECT().Get().Return(client)
		factory.EXPECT().Put(client).Return()
	}

	return New(cfg, prt, factory, nil), prt
}

func TestFetchRepository(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		enabled    bool
		repo       string
		repository func(t *testing.T) (*http.Response, error)
		readme     func(t *testing.T) (*http.Response, error)
		readmeErr  bool
		want       []string
		notWant    []string
		wantErr    []string
	}{
		{
			name:    "valid repository with a README",
			enabled: true,
			repo:    testRepository,
			repository: func(_ *testing.T) (*http.Response, error) {
				return response(http.StatusOK, testRepositoryJSON), nil
			},
			readme: func(t *testing.T) (*http.Response, error) {
				t.Helper()
				return readmeResponse(t), nil
			},
			want: []string{
				"# example/example-lib\n\n",
				"**Default Branch:** main\n\n",
				"**License:** MIT License\n\n",
				"**Language:** Go\n\n",
				"**Forks:** 3 | **Stars:** 42 | **Open Issues:** 5\n\n",
				"**Topics:** rag, cli\n\n",
				"**Description:**\nA knowledge base tool.\n\n",
				"**README:**\n" + testReadme,
			},
		},
		{
			name:    "README that returns 404",
			enabled: true,
			repo:    "example/example-lib",
			repository: func(_ *testing.T) (*http.Response, error) {
				return response(http.StatusOK, testRepositoryJSON), nil
			},
			readme: func(_ *testing.T) (*http.Response, error) {
				return response(http.StatusNotFound, `{"message":"Not Found"}`), nil
			},
			want:    []string{"# example/example-lib\n\n", "**Language:** Go\n\n"},
			notWant: []string{"**README:**"},
		},
		{
			name:    "README request that fails",
			enabled: true,
			repo:    testRepository,
			repository: func(_ *testing.T) (*http.Response, error) {
				return response(http.StatusOK, testRepositoryJSON), nil
			},
			readme: func(_ *testing.T) (*http.Response, error) {
				return nil, errConnectionReset
			},
			readmeErr: true,
			want:      []string{"# example/example-lib\n\n", "**Language:** Go\n\n"},
			notWant:   []string{"**README:**"},
		},
		{
			name:    "tool disabled",
			enabled: false,
			repo:    testRepository,
			wantErr: []string{"github tool is disabled"},
		},
		{
			name:    "repository URL that does not parse",
			enabled: true,
			repo:    "example-lib",
			wantErr: []string{"github_repo: failed to parse repository URL"},
		},
		{
			name:    "repository the API does not know",
			enabled: true,
			repo:    testRepository,
			repository: func(_ *testing.T) (*http.Response, error) {
				return response(http.StatusNotFound, `{"message":"Not Found"}`), nil
			},
			wantErr: []string{
				"github_repo: repository example/example-lib returned status 404",
				`{"message":"Not Found"}`,
			},
		},
		{
			name:    "error status from the API",
			enabled: true,
			repo:    testRepository,
			repository: func(_ *testing.T) (*http.Response, error) {
				return response(http.StatusInternalServerError, "upstream unavailable"), nil
			},
			wantErr: []string{
				"github_repo: repository example/example-lib returned status 500",
				"upstream unavailable",
			},
		},
		{
			name:    "malformed JSON",
			enabled: true,
			repo:    testRepository,
			repository: func(_ *testing.T) (*http.Response, error) {
				return response(http.StatusOK, `{"full_name": "example/example-lib", "topics": [`), nil
			},
			wantErr: []string{"github_repo: failed to parse response"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var client *testdata.Client
			if tt.repository != nil {
				client = testdata.NewClient(t)
				client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
					assert.Equal(t, http.MethodGet, req.Method)
					assert.Equal(t, "Bearer "+testGitHubToken, req.Header.Get("Authorization"))
					assert.Equal(t, "application/vnd.github+json", req.Header.Get("Accept"))

					switch {
					case req.URL.Path == testRepositoryPath:
						return tt.repository(t)
					case req.URL.Path == testRepositoryPath+"/readme" && tt.readme != nil:
						return tt.readme(t)
					default:
						t.Errorf("unexpected request to %s", req.URL.Path)
						return nil, errors.New("unexpected request")
					}
				})
			}
			g, prt := newRepositoryTools(t, tt.enabled, client)
			if tt.repository != nil {
				prt.EXPECT().ToolCall(printer.IconSearch, "github_repo", "repo", tt.repo).Return()
			}
			if tt.readmeErr {
				prt.EXPECT().ToolCall(printer.IconError, "github_repo: failed to fetch README", "repo", tt.repo, "err", mock.Anything).Return()
			}

			got, err := g.FetchRepository(context.Background(), tt.repo)

			if len(tt.wantErr) > 0 {
				require.Error(t, err)
				assert.Empty(t, got)
				for _, want := range tt.wantErr {
					assert.Contains(t, err.Error(), want)
				}
				return
			}

			require.NoError(t, err)
			for _, want := range tt.want {
				assert.Contains(t, got, want)
			}
			for _, notWant := range tt.notWant {
				assert.NotContains(t, got, notWant)
			}
		})
	}
}

// newToolsAt returns enabled GitHubTools on mocks whose github.base_url is
// baseURL, and the printer mock so a test can expect the calls it makes.
func newToolsAt(t *testing.T, baseURL string, client *testdata.Client) (*GitHubTools, *printerdata.Printer) {
	t.Helper()

	cfg := testdata.NewConfig(t)
	cfg.EXPECT().Bool("github.enable").Return(true)
	cfg.EXPECT().String("github.base_url").Return(baseURL)
	cfg.EXPECT().String("github.api_key").Return(testGitHubToken)
	factory := testdata.NewClientFactory(t)
	factory.EXPECT().Get().Return(client)
	factory.EXPECT().Put(client).Return()
	prt := printerdata.NewPrinter(t)

	return New(cfg, prt, factory, nil), prt
}

func TestFetchSendsRequestsToBaseURL(t *testing.T) {
	t.Parallel()

	const baseURL = "https://ghe.example.com/api/v3"

	var urls []string
	client := testdata.NewClient(t)
	client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
		urls = append(urls, req.URL.String())
		assert.Equal(t, "Bearer "+testGitHubToken, req.Header.Get("Authorization"))

		switch {
		case strings.HasSuffix(req.URL.Path, "/advisories/"+testAdvisoryID):
			return response(http.StatusOK, testAdvisoryJSON), nil
		case strings.HasSuffix(req.URL.Path, testRepositoryPath):
			return response(http.StatusOK, testRepositoryJSON), nil
		default:
			return response(http.StatusNotFound, `{"message":"Not Found"}`), nil
		}
	})
	g, prt := newToolsAt(t, baseURL, client)
	prt.EXPECT().ToolCall(printer.IconSearch, "github_advisory", "advisory", testAdvisoryID).Return()
	prt.EXPECT().ToolCall(printer.IconSearch, "github_repo", "repo", testRepository).Return()

	_, err := g.FetchAdvisory(context.Background(), testAdvisoryID)
	require.NoError(t, err)
	_, err = g.FetchRepository(context.Background(), testRepository)
	require.NoError(t, err)

	assert.Equal(t, []string{
		baseURL + "/advisories/" + testAdvisoryID,
		baseURL + testRepositoryPath,
		baseURL + testRepositoryPath + "/readme",
	}, urls)
}

// TestFetchSendsTokenFromConfigFiles checks that every github.yml names the key
// the tools read. It cannot use t.Parallel() because it sets GITHUB_TOKEN via
// t.Setenv.
func TestFetchSendsTokenFromConfigFiles(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", testGitHubToken)

	shipped, err := os.ReadFile("../../template/templates/plugins/github.yml")
	require.NoError(t, err)
	example, err := os.ReadFile("../../../configs/plugins/github.yml")
	require.NoError(t, err)
	setup, err := configure.RenderGitHubConfig(configure.GitHubData{
		Enable:  true,
		BaseURL: testGitHubBaseURL,
		APIKey:  "$env:GITHUB_TOKEN",
	})
	require.NoError(t, err)

	tests := []struct {
		name    string
		content string
	}{
		{name: "shipped with the program", content: string(shipped)},
		{name: "configs directory", content: string(example)},
		{name: "written by --setup", content: setup},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			require.NoError(t, os.Mkdir(filepath.Join(dir, "plugins"), 0o755))
			configPath := filepath.Join(dir, "config.yml")
			require.NoError(t, os.WriteFile(configPath, []byte("version: \"1.0\"\n"), 0o600))
			// The plugin is off in the shipped files.
			enabled := strings.Replace(tt.content, "enable: false", "enable: true", 1)
			require.NoError(t, os.WriteFile(filepath.Join(dir, "plugins", "github.yml"), []byte(enabled), 0o600))

			cfg, err := config.Load(configPath)
			require.NoError(t, err)

			client := testdata.NewClient(t)
			client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
				assert.Equal(t, "Bearer "+testGitHubToken, req.Header.Get("Authorization"))
				return response(http.StatusOK, testAdvisoryJSON), nil
			})
			factory := testdata.NewClientFactory(t)
			factory.EXPECT().Get().Return(client)
			factory.EXPECT().Put(client).Return()
			prt := printerdata.NewPrinter(t)
			prt.EXPECT().ToolCall(printer.IconSearch, "github_advisory", "advisory", testAdvisoryID).Return()

			_, err = New(cfg, prt, factory, nil).FetchAdvisory(context.Background(), testAdvisoryID)
			require.NoError(t, err)
		})
	}
}

func TestFetchRepositoryReadmeFollowsCallerContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	var readmeCtxErr error
	client := testdata.NewClient(t)
	client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Path, "/readme") {
			readmeCtxErr = req.Context().Err()
			if readmeCtxErr != nil {
				return nil, readmeCtxErr
			}
			return readmeResponse(t), nil
		}
		// The caller gives up while the repository request is answered.
		cancel()
		return response(http.StatusOK, testRepositoryJSON), nil
	})
	g, prt := newToolsAt(t, testGitHubBaseURL, client)
	prt.EXPECT().ToolCall(printer.IconSearch, "github_repo", "repo", testRepository).Return()
	prt.EXPECT().ToolCall(printer.IconError, "github_repo: failed to fetch README", "repo", testRepository, "err", mock.Anything).Return()

	got, err := g.FetchRepository(ctx, testRepository)

	require.NoError(t, err)
	require.ErrorIs(t, readmeCtxErr, context.Canceled)
	assert.Contains(t, got, "# example/example-lib\n\n")
	assert.NotContains(t, got, "**README:**")
}

func TestFetchFollowUpRequests(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		fetch    func(g *GitHubTools, ctx context.Context, repo string, number string) (string, error)
		tool     string
		param    string
		number   string
		path     string
		body     string
		followUp []string
		want     string
	}{
		{
			name:     "issue",
			fetch:    (*GitHubTools).FetchIssue,
			tool:     "github_issue",
			param:    "issue",
			number:   fetchIssueNumber,
			path:     fetchIssuePath,
			body:     fetchIssueJSON,
			followUp: []string{"comments"},
			want:     "# Issue #42: Cache behavior\n\n",
		},
		{
			name:     "pull request",
			fetch:    (*GitHubTools).FetchPullRequest,
			tool:     "github_pull_request",
			param:    "pr",
			number:   "7",
			path:     testRepositoryPath + "/pulls/7",
			body:     `{"number": 7, "title": "Add a cache", "state": "open"}`,
			followUp: []string{"files", "comments", "reviews"},
			want:     "# Pull Request #7: Add a cache\n\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name+" stops with the caller", func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithCancel(context.Background())
			t.Cleanup(cancel)

			ctxErrs := make(map[string]error)
			client := testdata.NewClient(t)
			client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
				if req.URL.Path == tt.path {
					// The caller gives up while the first request is answered.
					cancel()
					assert.ErrorIs(t, req.Context().Err(), context.Canceled, "context of the first request")
					return response(http.StatusOK, tt.body), nil
				}
				err := req.Context().Err()
				ctxErrs[strings.TrimPrefix(req.URL.Path, tt.path+"/")] = err
				if err != nil {
					return nil, err
				}
				return response(http.StatusOK, `[]`), nil
			})
			g, prt := newToolsAt(t, testGitHubBaseURL, client)
			prt.EXPECT().ToolCall(printer.IconSearch, tt.tool, "repo", testRepository, tt.param, tt.number).Return()
			for _, name := range tt.followUp {
				prt.EXPECT().ToolCall(printer.IconError, tt.tool+": failed to fetch "+name, "repo", testRepository, tt.param, tt.number, "err", mock.Anything).Return()
			}

			got, err := tt.fetch(g, ctx, testRepository, tt.number)

			require.NoError(t, err)
			assert.Contains(t, got, tt.want)
			assert.Len(t, ctxErrs, len(tt.followUp))
			for _, name := range tt.followUp {
				require.ErrorIs(t, ctxErrs[name], context.Canceled, "context of the %s request", name)
			}
		})

		t.Run(tt.name+" has a timeout per request", func(t *testing.T) {
			t.Parallel()

			// synctest runs this on a clock of its own: the sleep takes no time and
			// each timeout can be read exactly.
			synctest.Test(t, func(t *testing.T) {
				var timeouts []time.Duration
				client := testdata.NewClient(t)
				client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
					deadline, _ := req.Context().Deadline()
					timeouts = append(timeouts, time.Until(deadline))
					time.Sleep(time.Second)
					if req.URL.Path == tt.path {
						return response(http.StatusOK, tt.body), nil
					}
					return response(http.StatusOK, `[]`), nil
				})
				g, prt := newToolsAt(t, testGitHubBaseURL, client)
				prt.EXPECT().ToolCall(printer.IconSearch, tt.tool, "repo", testRepository, tt.param, tt.number).Return()

				got, err := tt.fetch(g, context.Background(), testRepository, tt.number)

				require.NoError(t, err)
				assert.Contains(t, got, tt.want)
				assert.Equal(t, slices.Repeat([]time.Duration{githubDefaultTimeout}, 1+len(tt.followUp)), timeouts)
			})
		})
	}
}

// #716: the github tool was the one Exec* that dereferenced its params
// without a nil check, so a call with no arguments panicked instead of
// returning an error to the model.
func TestExecWithNilParamsIsAnError(t *testing.T) {
	tools := &GitHubTools{enabled: true}

	res, err := tools.Exec(context.Background(), nil)

	if err == nil {
		t.Fatalf("Exec(nil) returned %v, want an error", res)
	}
	if res != nil {
		t.Fatalf("Exec(nil) returned %v with the error, want nil", res)
	}
}
