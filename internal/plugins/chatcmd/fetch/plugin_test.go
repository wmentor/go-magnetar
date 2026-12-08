package fetchplugin

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/plugin/testdata"
	printerdata "github.com/wmentor/go-magnetar/internal/printer/testdata"
)

func TestOutputPath(t *testing.T) {
	t.Parallel()

	usr, err := user.Current()
	if err != nil {
		t.Skipf("cannot determine current user: %v", err)
	}
	home := usr.HomeDir

	tests := []struct {
		name string
		arg  string
		want string
	}{
		{
			name: "tilde with path",
			arg:  "~/Downloads/article.md",
			want: filepath.Join(home, "Downloads", "article.md"),
		},
		{
			name: "tilde alone",
			arg:  "~",
			want: home,
		},
		{
			name: "tilde path is cleaned",
			arg:  "~/Downloads/../article.md",
			want: filepath.Join(home, "article.md"),
		},
		{
			name: "relative path",
			arg:  "./article.md",
			want: "article.md",
		},
		{
			name: "absolute path is cleaned",
			arg:  "/tmp/../tmp/article.md",
			want: "/tmp/article.md",
		},
		{
			name: "tilde in the middle is kept",
			arg:  "dir/~/article.md",
			want: "dir/~/article.md",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := outputPath(tt.arg); got != tt.want {
				t.Errorf("outputPath(%q) = %q, want %q", tt.arg, got, tt.want)
			}
		})
	}
}

const (
	testURL  = "https://example.com/page"
	testPage = "Hello from the page."
)

// fetchMocks holds the mocks behind the plugin.State that newFetchCommand hands to Init.
type fetchMocks struct {
	webProc *testdata.WebProcessorStore
	factory *testdata.ClientFactory
	client  *testdata.Client
	store   *testdata.ResponseStore
	printer *printerdata.Printer
}

// newFetchCommand runs Init on mocks and returns the command it registered with the Hub,
// with the mocks, so a test can set expectations and run the command.
func newFetchCommand(t *testing.T) (plugin.ChatCommand, fetchMocks) {
	t.Helper()

	m := fetchMocks{
		webProc: testdata.NewWebProcessorStore(t),
		factory: testdata.NewClientFactory(t),
		client:  testdata.NewClient(t),
		store:   testdata.NewResponseStore(t),
		printer: printerdata.NewPrinter(t),
	}
	state := &plugin.State{
		Config:           testdata.NewConfig(t),
		Printer:          m.printer,
		ResponseStore:    m.store,
		RequesterFactory: m.factory,
		WebProcStore:     m.webProc,
	}

	var cmd plugin.ChatCommand
	hub := testdata.NewHub(t)
	hub.EXPECT().RegisterChatCommand(mock.Anything).Run(func(c plugin.ChatCommand) { cmd = c }).Once()
	require.NoError(t, (&Plugin{}).Init(state, hub))

	return cmd, m
}

// expectHTTP makes the web processors skip url and the client answer one GET for it,
// with status and testPage as plain text, or with err when err is set.
func (m fetchMocks) expectHTTP(t *testing.T, url string, status int, err error) {
	t.Helper()

	m.webProc.EXPECT().Process(mock.Anything, url).Return("", plugin.ErrNoWebProcessor).Once()
	m.factory.EXPECT().Get().Return(m.client).Once()
	m.factory.EXPECT().Put(m.client).Return().Once()
	m.client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, url, req.URL.String())
		if err != nil {
			return nil, err
		}
		return &http.Response{
			StatusCode: status,
			Header:     http.Header{"Content-Type": []string{"text/plain; charset=utf-8"}},
			Body:       io.NopCloser(strings.NewReader(testPage)),
		}, nil
	}).Once()
}

// messageResponse is what /fetch returns for a usage or error message: the text in Stdout,
// marked NoLog.
func messageResponse(text string) *plugin.ChatCommandResponse {
	return &plugin.ChatCommandResponse{Stdout: text, NoLog: true}
}

func TestInitRegistersFetchCommand(t *testing.T) {
	t.Parallel()

	cmd, _ := newFetchCommand(t)

	assert.Equal(t, "fetch", cmd.Name)
	assert.Equal(t, []string{"f"}, cmd.Aliases)
	assert.Contains(t, cmd.Help, "/fetch <url> [file]")
	assert.NotNil(t, cmd.Execute)
}

func TestFetchCommandWithoutURL(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		args string
	}{
		{name: "no arguments", args: ""},
		{name: "only spaces", args: "   "},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cmd, _ := newFetchCommand(t)

			got, err := cmd.Execute(context.Background(), &plugin.ChatCommandInput{Args: tt.args})

			require.NoError(t, err)
			assert.Equal(t, messageResponse("Usage: `/fetch <url> [file]`"), got)
		})
	}
}

func TestFetchCommandReturnsPage(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		args string
		url  string
	}{
		{name: "https URL", args: testURL, url: testURL},
		{name: "http URL keeps its scheme", args: "http://example.com/page", url: "http://example.com/page"},
		{name: "URL without a scheme is fetched over https", args: "example.com/page", url: testURL},
		{name: "spaces around the URL", args: "  example.com/page  ", url: testURL},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cmd, m := newFetchCommand(t)
			m.expectHTTP(t, tt.url, http.StatusOK, nil)
			m.store.EXPECT().Push(testPage).Return().Once()

			got, err := cmd.Execute(context.Background(), &plugin.ChatCommandInput{Args: tt.args})

			require.NoError(t, err)
			require.NotNil(t, got)
			assert.Equal(t, testPage, got.Stdout)
		})
	}
}

func TestFetchCommandSavesToFile(t *testing.T) {
	t.Parallel()

	cmd, m := newFetchCommand(t)
	m.expectHTTP(t, testURL, http.StatusOK, nil)
	file := filepath.Join(t.TempDir(), "page.md")

	got, err := cmd.Execute(context.Background(), &plugin.ChatCommandInput{Args: testURL + " " + file})

	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "Content saved to "+file, got.Stdout)
	saved, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Equal(t, testPage, string(saved))
}

func TestFetchCommandUsesWebProcessor(t *testing.T) {
	t.Parallel()

	const processed = "# example/page\n\nRendered by a web processor."
	cmd, m := newFetchCommand(t)
	m.webProc.EXPECT().Process(mock.Anything, testURL).Return(processed, nil).Once()
	m.store.EXPECT().Push(processed).Return().Once()

	got, err := cmd.Execute(context.Background(), &plugin.ChatCommandInput{Args: testURL})

	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, processed, got.Stdout)
}

// A failed fetch neither writes the file nor pushes anything to the ResponseStore.
func TestFetchCommandFetchErrors(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name   string
		status int
		err    error
	}{
		{name: "not found", status: http.StatusNotFound},
		{name: "server error", status: http.StatusInternalServerError},
		{name: "connection refused", err: errors.New("connection refused")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cmd, m := newFetchCommand(t)
			m.expectHTTP(t, testURL, tt.status, tt.err)
			m.printer.EXPECT().Error("web_fetch: failed to fetch URL", "url", testURL, "err", mock.Anything).Return().Once()
			file := filepath.Join(t.TempDir(), "page.md")

			got, err := cmd.Execute(context.Background(), &plugin.ChatCommandInput{Args: testURL + " " + file})

			require.NoError(t, err)
			assert.Equal(t, messageResponse(`Error fetching URL: web_fetch: failed to fetch URL "`+testURL+`"`), got)
			assert.NoFileExists(t, file)
		})
	}
}

func TestFetchCommandWebProcessorError(t *testing.T) {
	t.Parallel()

	cmd, m := newFetchCommand(t)
	m.webProc.EXPECT().Process(mock.Anything, testURL).Return("", errors.New("processor failed")).Once()
	file := filepath.Join(t.TempDir(), "page.md")

	got, err := cmd.Execute(context.Background(), &plugin.ChatCommandInput{Args: testURL + " " + file})

	require.NoError(t, err)
	assert.Equal(t, messageResponse("Error fetching URL: web fetch enigine: processor failed"), got)
	assert.NoFileExists(t, file)
}

func TestFetchCommandFileWriteError(t *testing.T) {
	t.Parallel()

	cmd, m := newFetchCommand(t)
	m.expectHTTP(t, testURL, http.StatusOK, nil)
	file := filepath.Join(t.TempDir(), "missing", "page.md")

	got, err := cmd.Execute(context.Background(), &plugin.ChatCommandInput{Args: testURL + " " + file})

	require.NoError(t, err)
	// The same write fails here the same way, which keeps the expected text right on every OS.
	writeErr := os.WriteFile(file, []byte(testPage), 0o644)
	require.Error(t, writeErr)
	assert.Equal(t, messageResponse("Error saving file: "+writeErr.Error()), got)
	assert.NoFileExists(t, file)
}
