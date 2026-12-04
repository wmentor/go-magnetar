package readplugin

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/wmentor/go-magnetar/internal/common"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/tools"
	"github.com/wmentor/go-magnetar/internal/tools/file/read"
)

func init() {
	plugin.Register("chatcmd.read", &Plugin{})
}

const (
	timeout = time.Second * 30
)

var fromTest = false //nolint:unused // used in tests.

type Plugin struct {
	state *plugin.State
}

func (p *Plugin) Init(s *plugin.State, hub plugin.Hub) error {
	p.state = s

	hub.RegisterChatCommand(plugin.ChatCommand{
		Name:    "read",
		Help:    "Read the contents of a file. Usage: /read <filename>",
		Execute: p.execute,
	})

	return nil
}

func (p *Plugin) execute(ctx context.Context, params *plugin.ChatCommandInput) (*plugin.ChatCommandResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	args := params.Args
	if args == "" {
		return &plugin.ChatCommandResponse{Stdout: "Usage: /read <filename>"}, nil
	}

	filename := common.ExpandHome(filepath.Clean(args))

	// Create a new tool instance with nil root for unrestricted file access
	st := p.state.Clone()
	st.Root = nil
	tool := read.New(p.state.ConcreteConfig(), p.state.Printer, st)

	content, err := tool.Exec(ctx, &read.FileReadParams{Filename: filename})
	if err != nil {
		return &plugin.ChatCommandResponse{Stdout: fmt.Sprintf("Error reading file %s: %v\n", filename, err)}, nil
	}

	// Extract the result from the tools.Response struct if needed
	var text string
	switch v := content.(type) {
	case string:
		text = v
	case *tools.Response:
		text = v.Result
	default:
		return &plugin.ChatCommandResponse{Stdout: "Error: unexpected response type from file_read tool\n"}, nil
	}

	p.state.ResponseStore.Push(text)

	// Detect language for syntax highlighting
	language := detectLanguage(filename)

	return &plugin.ChatCommandResponse{
		Stdout:   text,
		Raw:      true, // Render as raw text to preserve line breaks
		Language: language,
	}, nil
}

// detectLanguage detects the programming language from a file extension.
// This is a local copy to avoid circular dependency with tui package.
func detectLanguage(filename string) string {
	ext := filepath.Ext(filename)
	if len(ext) > 0 {
		ext = ext[1:] // Remove the dot
	}

	ext = strings.ToLower(ext)

	// Map file extensions to language names.
	languageMap := map[string]string{
		"go":     "go",
		"py":     "python",
		"js":     "javascript",
		"ts":     "typescript",
		"jsx":    "javascript",
		"tsx":    "typescript",
		"rs":     "rust",
		"c":      "c",
		"cpp":    "cpp",
		"cc":     "cpp",
		"h":      "c",
		"hpp":    "cpp",
		"java":   "java",
		"rb":     "ruby",
		"php":    "php",
		"swift":  "swift",
		"kt":     "kotlin",
		"scala":  "scala",
		"sh":     "bash",
		"bash":   "bash",
		"zsh":    "bash",
		"yaml":   "yaml",
		"yml":    "yaml",
		"json":   "json",
		"xml":    "xml",
		"html":   "html",
		"htm":    "html",
		"css":    "css",
		"sql":    "sql",
		"md":     "markdown",
		"toml":   "toml",
		"ini":    "ini",
		"cfg":    "ini",
		"lua":    "lua",
		"r":      "r",
		"dart":   "dart",
		"ex":     "elixir",
		"exs":    "elixir",
		"erl":    "erlang",
		"hs":     "haskell",
		"ml":     "ocaml",
		"pl":     "perl",
		"pm":     "perl",
		"groovy": "groovy",
		"gradle": "groovy",
	}

	if lang, ok := languageMap[ext]; ok {
		return lang
	}
	return ""
}
