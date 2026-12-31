package tree

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/pkg/errors"

	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/tools"
)

const (
	gitlabDefaultTimeout = time.Minute
	// gitlabTreePerPage is GitLab's maximum page size for the repository tree endpoint.
	gitlabTreePerPage = 100
	// gitlabTreeMaxPages bounds the number of pages fetched for a single listing.
	gitlabTreeMaxPages = 50
)

// GitLabTreeParams represents parameters for the gitlab_tree tool.
type GitLabTreeParams struct {
	ProjectPath string `json:"project_path" jsonschema_description:"GitLab project path (e.g., 'namespace/project' or 'group/subgroup/project')"`
	Branch      string `json:"branch" jsonschema_description:"Branch name (default: 'main')"`
	Path        string `json:"path" jsonschema_description:"Path to directory (default: '' for root)"`
}

// treeItem is one entry returned by the GitLab repository tree endpoint.
type treeItem struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Type   string `json:"type"`
	Mode   string `json:"mode"`
	Target string `json:"target"`
}

// Tool provides gitlab_tree operation as LLM tool.
type Tool struct {
	cfg           plugin.Config
	printer       printer.Printer
	clientFactory plugin.ClientFactory
}

// New creates a new Tool instance.
func New(cfg plugin.Config, p printer.Printer, clientFactory plugin.ClientFactory) *Tool {
	return &Tool{
		cfg:           cfg,
		printer:       p,
		clientFactory: clientFactory,
	}
}

// Name returns the tool name.
func (t *Tool) Name() string {
	return "gitlab_tree"
}

// Description returns the tool description.
func (t *Tool) Description() string {
	return "List repository contents at root or specified path"
}

// Exec executes the gitlab_tree tool and returns the result.
func (t *Tool) Exec(ctx context.Context, params *GitLabTreeParams) (any, error) {
	if params == nil {
		return nil, errors.New("invalid params")
	}

	// Default branch to 'main' if not specified
	branch := params.Branch
	if branch == "" {
		branch = "main"
	}

	t.printer.ToolCall(printer.IconSearch, "gitlab_tree", "project_path", params.ProjectPath, "branch", branch, "path", params.Path)

	ctx, cancel := context.WithTimeout(ctx, gitlabDefaultTimeout)
	defer cancel()

	client := t.clientFactory.Get()
	defer t.clientFactory.Put(client)

	items, truncated, err := t.fetchAllTreePages(ctx, client, params.ProjectPath, branch, params.Path)
	if err != nil {
		return nil, err
	}

	return &tools.Response{
		Status: tools.StatusOK,
		Result: formatTreeMarkdown(items, params.Path, truncated),
	}, nil
}

// fetchAllTreePages fetches all pages of the repository tree and returns the combined
// items along with a flag indicating whether the listing was truncated.
func (t *Tool) fetchAllTreePages(ctx context.Context, client plugin.Client, projectPath, branch, path string) ([]treeItem, bool, error) {
	var items []treeItem

	for page := 1; ; page++ {
		pageItems, nextPage, err := t.fetchTreePage(ctx, client, projectPath, branch, path, page)
		if err != nil {
			return nil, false, err
		}
		items = append(items, pageItems...)

		nextPage = strings.TrimSpace(nextPage)
		if nextPage == "" {
			return items, false, nil
		}

		next, convErr := strconv.Atoi(nextPage)
		if convErr != nil || next <= page {
			return items, true, nil //nolint:nilerr // ok.
		}
		if page >= gitlabTreeMaxPages {
			return items, true, nil
		}
	}
}

// fetchTreePage fetches one page of the repository tree and returns its items
// and the raw X-Next-Page header value (empty on the last page).
func (t *Tool) fetchTreePage(ctx context.Context, client plugin.Client, projectPath, branch, path string, page int) ([]treeItem, string, error) {
	// URL-encode the project path
	encodedProjectPath := url.PathEscape(projectPath)

	// Build API URL
	apiURL := fmt.Sprintf("%s/api/v4/projects/%s/repository/tree?ref=%s&per_page=%d",
		t.cfg.String("gitlab.base_url"), encodedProjectPath, url.QueryEscape(branch), gitlabTreePerPage)

	// Add path parameter if specified
	if path != "" {
		encodedPath := url.PathEscape(path)
		apiURL += fmt.Sprintf("&path=%s", encodedPath)
	}

	if page > 1 {
		apiURL += fmt.Sprintf("&page=%d", page)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, http.NoBody)
	if err != nil {
		return nil, "", fmt.Errorf("gitlab: failed to create request for tree %q in project %q: %w",
			path, projectPath, err)
	}

	request.Header.Set("Authorization", "Bearer "+t.cfg.String("gitlab.api_key"))
	request.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(request)
	if err != nil {
		return nil, "", fmt.Errorf("gitlab: failed to fetch tree %q in project %q: %w",
			path, projectPath, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("gitlab: tree %q in project %q returned status %d",
			path, projectPath, resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", fmt.Errorf("gitlab: failed to read response body: %w", err)
	}

	var treeItems []treeItem
	if err := json.Unmarshal(body, &treeItems); err != nil {
		return nil, "", fmt.Errorf("gitlab: failed to parse response: %w", err)
	}

	return treeItems, resp.Header.Get("X-Next-Page"), nil
}

// formatTreeMarkdown formats directory tree as Markdown.
func formatTreeMarkdown(treeItems []treeItem, path string, truncated bool) string {
	var sb strings.Builder

	if path == "" {
		fmt.Fprintf(&sb, "**Repository root contents**\n\n")
	} else {
		fmt.Fprintf(&sb, "**Contents of %s**\n\n", path)
	}

	sb.WriteString("| Name | Type | Size |\n")
	sb.WriteString("|------|------|------|\n")

	for _, item := range treeItems {
		sizeStr := "-"
		switch item.Type {
		case "blob":
			sizeStr = "file"
		case "tree":
			sizeStr = "dir"
		}
		fmt.Fprintf(&sb, "| %s | %s | %s |\n", item.Name, item.Type, sizeStr)
	}

	sb.WriteString("\n")
	if truncated {
		sb.WriteString("> **Note:** This listing is incomplete; more entries exist in this directory.\n")
	}
	return sb.String()
}
