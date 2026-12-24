package confluence

import (
	"context"
	"io"
	"net/http"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/http/requester"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/tools"
)

// mockClient implements the requester.Client interface for testing
type mockClient struct {
	resp    *http.Response
	err     error
	lastReq *http.Request
}

func (m *mockClient) Do(req *http.Request) (*http.Response, error) {
	m.lastReq = req
	return m.resp, m.err
}

// mockClientFactory implements the requester.ClientFactory interface for testing
type mockClientFactory struct {
	client *mockClient
}

func (f *mockClientFactory) Get() plugin.Client {
	return f.client
}

func (f *mockClientFactory) Put(_ plugin.Client) {
}

func (f *mockClientFactory) GetRetrier() plugin.Client {
	return f.Get()
}

func TestSearchTool_Search(t *testing.T) {
	t.Parallel()

	// Create a mock response with flat structure (actual API format)
	body := []byte(`{"results":[{"id":"123","type":"page","status":"current","title":"Test Page","position":0,"_links":{"webui":"/spaces/TEST/pages/123/Test+Page","tinyui":"/x/abc","self":"https://confluence.example.com/rest/api/content/123"},"_expandable":{"space":"/rest/api/space/TEST"}}],"start":0,"limit":25,"size":1,"totalSize":1,"cqlQuery":"text ~ \"test\"","searchDuration":5}`)
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     map[string][]string{"Content-Type": {"application/json"}},
		Body:       &mockReadCloser{data: body, pos: 0},
	}

	// Create mock client
	mockClient := &mockClient{resp: resp, err: nil}

	// Create mock client factory
	clientFactory := &mockClientFactory{client: mockClient}

	// Create config using temp file
	tmpDir := t.TempDir()
	configPath := tmpDir + "/config.yml"
	configContent := `version: "1.0"
profile: default
confluence:
  enable: true
  base_url: "https://confluence.example.com"
  api_key: test-token
`
	err := os.WriteFile(configPath, []byte(configContent), 0o644)
	assert.NoError(t, err)

	// Debug: print file content
	content, err := os.ReadFile(configPath)
	assert.NoError(t, err)
	t.Logf("Config file content:\n%s", string(content))

	// Load config
	cfg, err := config.Load(configPath)
	assert.NoError(t, err)

	// Debug: print profile and base_url
	t.Logf("Profile: %s", cfg.Profile())
	t.Logf("confluence.base_url: %s", cfg.String("confluence.base_url"))
	t.Logf("confluence.api_key: %s", cfg.String("confluence.api_key"))

	// Create printer
	p := printer.GetDefault()

	// Create search tool
	tool := NewSearchTool(cfg, p, clientFactory)

	// Execute search
	params := &SearchParams{
		Query: "test query",
		Limit: 25,
	}

	ctx := context.Background()
	result, err := tool.Search(ctx, params)

	assert.NoError(t, err)

	// Verify result is a Response
	respType, ok := result.(*tools.Response)
	assert.True(t, ok, "result should be *tools.Response")

	// Verify response status
	assert.Equal(t, tools.StatusOK, respType.Status)

	// Verify response contains expected content
	assert.Contains(t, respType.Result, "Confluence Search Results")
	assert.Contains(t, respType.Result, "Total Results")
	assert.Contains(t, respType.Result, "Test Page")
	assert.Contains(t, respType.Result, "https://confluence.example.com/x/abc")
	assert.Contains(t, respType.Result, "123")
	assert.Contains(t, respType.Result, "/rest/api/space/TEST")
	assert.Contains(t, respType.Result, "page")
	assert.Contains(t, respType.Result, "current")
}

func TestSearchTool_SearchEncodesCQLAndSpecialCharacters(t *testing.T) {
	t.Parallel()

	body := []byte(`{"results":[],"start":0,"limit":10,"size":0,"totalSize":0,"cqlQuery":"text ~ \"a&b=c#1\" and type=page order by favorite desc","searchDuration":0}`)
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     map[string][]string{"Content-Type": {"application/json"}},
		Body:       &mockReadCloser{data: body, pos: 0},
	}

	client := &mockClient{resp: resp}
	clientFactory := &mockClientFactory{client: client}

	configPath := t.TempDir() + "/config.yml"
	configContent := `version: "1.0"
profile: default
confluence:
  enable: true
  base_url: "https://confluence.example.com/"
  api_key: test-token
`
	assert.NoError(t, os.WriteFile(configPath, []byte(configContent), 0o600))

	cfg, err := config.Load(configPath)
	assert.NoError(t, err)

	tool := NewSearchTool(cfg, printer.GetDefault(), clientFactory)
	query := `text ~ "a&b=c#1"`
	_, err = tool.Search(context.Background(), &SearchParams{
		Query: query,
		Limit: 10,
	})
	assert.NoError(t, err)
	assert.NotNil(t, client.lastReq)
	assert.Equal(t, "/rest/api/content/search", client.lastReq.URL.Path)
	assert.Equal(t, query+" and type=page order by favorite desc", client.lastReq.URL.Query().Get("cql"))
	assert.Equal(t, "10", client.lastReq.URL.Query().Get("limit"))
	assert.NotContains(t, client.lastReq.URL.RawQuery, "a&b")
	assert.NotContains(t, client.lastReq.URL.RawQuery, "#")
}

func TestSearchTool_SearchFallsBackToWebUI(t *testing.T) {
	t.Parallel()

	// Comment-type results have no tinyui link; webui must be used instead.
	body := []byte(`{"results":[{"id":"456","type":"comment","status":"current","title":"Test Comment","position":0,"_links":{"webui":"/spaces/TEST/pages/123/Test+Page?focusCommentId=456","self":"https://confluence.example.com/rest/api/content/456"},"_expandable":{"space":"/rest/api/space/TEST"}}],"start":0,"limit":25,"size":1,"totalSize":1,"cqlQuery":"text ~ \"test\"","searchDuration":5}`)
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     map[string][]string{"Content-Type": {"application/json"}},
		Body:       &mockReadCloser{data: body, pos: 0},
	}

	client := &mockClient{resp: resp}
	clientFactory := &mockClientFactory{client: client}

	configPath := t.TempDir() + "/config.yml"
	configContent := `version: "1.0"
profile: default
confluence:
  enable: true
  base_url: "https://confluence.example.com"
  api_key: test-token
`
	assert.NoError(t, os.WriteFile(configPath, []byte(configContent), 0o600))

	cfg, err := config.Load(configPath)
	assert.NoError(t, err)

	tool := NewSearchTool(cfg, printer.GetDefault(), clientFactory)
	result, err := tool.Search(context.Background(), &SearchParams{Query: "test", Limit: 25})
	assert.NoError(t, err)

	respType, ok := result.(*tools.Response)
	assert.True(t, ok, "result should be *tools.Response")
	assert.Contains(t, respType.Result,
		"https://confluence.example.com/spaces/TEST/pages/123/Test+Page?focusCommentId=456")
}

func TestSearchTool_NameAndDescription(t *testing.T) {
	t.Parallel()

	// Create config using temp file
	tmpDir := t.TempDir()
	configPath := tmpDir + "/config.yml"
	configContent := `version: "1.0"
profile: default
confluence:
  enable: true
  base_url: "https://confluence.example.com"
  api_key: test-token
`
	err := os.WriteFile(configPath, []byte(configContent), 0o644)
	assert.NoError(t, err)

	// Load config
	cfg, err := config.Load(configPath)
	assert.NoError(t, err)

	// Create printer
	p := printer.GetDefault()

	// Create client factory
	clientFactory := requester.NewFactory(cfg, p)

	// Create search tool
	tool := NewSearchTool(cfg, p, clientFactory)

	// Verify name and description
	assert.Equal(t, "confluence_search", tool.Name())
	desc := tool.Description()
	assert.Contains(t, desc, "Confluence")
	assert.Contains(t, desc, "search")
}

// TestSearchTool_SearchNegativeLimitUsesDefault verifies a negative limit
// falls back to the default page size instead of reaching the API.
func TestSearchTool_SearchNegativeLimitUsesDefault(t *testing.T) {
	t.Parallel()

	body := []byte(`{"results":[],"start":0,"limit":25,"size":0,"totalSize":0,"cqlQuery":"text ~ \"test\" and type=page order by favorite desc","searchDuration":0}`)
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     map[string][]string{"Content-Type": {"application/json"}},
		Body:       &mockReadCloser{data: body, pos: 0},
	}

	client := &mockClient{resp: resp}
	clientFactory := &mockClientFactory{client: client}

	configPath := t.TempDir() + "/config.yml"
	configContent := `version: "1.0"
profile: default
confluence:
  enable: true
  base_url: "https://confluence.example.com"
  api_key: test-token
`
	assert.NoError(t, os.WriteFile(configPath, []byte(configContent), 0o600))

	cfg, err := config.Load(configPath)
	assert.NoError(t, err)

	tool := NewSearchTool(cfg, printer.GetDefault(), clientFactory)
	_, err = tool.Search(context.Background(), &SearchParams{Query: "test", Limit: -1})
	assert.NoError(t, err)
	assert.NotNil(t, client.lastReq)
	assert.Equal(t, "25", client.lastReq.URL.Query().Get("limit"))
}

// mockReadCloser implements io.ReadCloser
type mockReadCloser struct {
	data []byte
	pos  int
}

func (m *mockReadCloser) Read(p []byte) (n int, err error) {
	if m.pos >= len(m.data) {
		return 0, io.EOF
	}
	n = copy(p, m.data[m.pos:])
	m.pos += n
	return n, nil
}

func (m *mockReadCloser) Close() error {
	return nil
}
