package write

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/pkg/errors"

	"github.com/wmentor/go-magnetar/internal/codec"
	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/security"
	"github.com/wmentor/go-magnetar/internal/tools"
)

var writeStat atomic.Int64

// FileWriteParams represents parameters for the file_write tool.
type FileWriteParams struct {
	Filename string `json:"filename" jsonschema_description:"File path. For .docx, markdown is auto-converted to Word."`
	Content  string `json:"content" jsonschema_description:"Content to write. For .docx, use markdown - auto-converted to Word format."`
}

// Tool provides file_write operation as LLM tool.
type Tool struct {
	cfg     *config.Config
	printer printer.Printer
	state   *plugin.State
}

// New creates a new Tool instance.
func New(cfg *config.Config, p printer.Printer, state *plugin.State) *Tool {
	return &Tool{
		cfg:     cfg,
		printer: p,
		state:   state,
	}
}

func GetWriteStat() int64 {
	return writeStat.Load()
}

// Name returns the tool name.
func (t *Tool) Name() string {
	return "file_write"
}

// Description returns the tool description.
func (t *Tool) Description() string {
	return "Write content to a file. Supports creating directories recursively if they don't exist. " +
		"For .docx files, you can provide markdown content (headings, lists, tables, code blocks, inline code) " +
		"and it will be automatically converted to a proper Word document format."
}

// Exec executes the file_write tool and returns the result.
func (t *Tool) Exec(ctx context.Context, params *FileWriteParams) (any, error) {
	if params == nil {
		return nil, errors.New("invalid params")
	}

	writeStat.Add(1)

	t.printer.ToolCall(printer.IconSave, "file_write", "file", params.Filename)

	if t.state.Root == nil {
		t.printer.Error("file_write: root filesystem is not set", "file", params.Filename)
		return nil, errors.New("root filesystem is not set")
	}

	if t.state.ReadOnly {
		t.printer.Error("file_write: blocked by read-only mode", "file", params.Filename)
		return &tools.Response{
			Status: tools.StatusOK,
			Result: "error: read-only mode is enabled",
		}, nil
	}

	// Create directories if they don't exist
	var writeDir string
	if t.state.Root == nil {
		writeDir = filepath.Dir(params.Filename)
	} else {
		writePath, err := security.NormalizePath(t.state, params.Filename)
		if err != nil {
			t.printer.Error("file_write: failed to normalize path", "file", params.Filename, "err", err)
			return nil, fmt.Errorf("file_write: failed to normalize path: %w", err)
		}
		writeDir = filepath.Dir(writePath)
	}

	if err := t.state.Root.MkdirAll(writeDir, 0o755); err != nil {
		t.printer.Error("file_write: failed to create directories", "file", params.Filename, "dir", writeDir, "err", err)
		return nil, fmt.Errorf("file_write: failed to create directories: %w", err)
	}

	// Check if the file extension is handled by a codec (binary/structured formats)
	writePath, err := security.NormalizePath(t.state, params.Filename)
	if err != nil {
		t.printer.Error("file_write: failed to normalize path", "file", params.Filename, "err", err)
		return nil, fmt.Errorf("file_write: failed to normalize path: %w", err)
	}

	ext := strings.ToLower(filepath.Ext(params.Filename))
	if wc, err := codec.GetWriteCodec(ext); err == nil {
		if err = t.state.Root.WriteFile(writePath, []byte{}, 0o644); err != nil {
			t.printer.Error("file_write: failed to write file", "file", params.Filename, "err", err)
			return nil, fmt.Errorf("file_write: failed to write file: %w", err)
		}
		if err = wc.WriteFile(writePath, params.Content); err != nil {
			t.printer.Error("file_write: failed to write file", "file", params.Filename, "err", err)
			return nil, fmt.Errorf("file_write: failed to write file: %w", err)
		}
		t.printer.ToolCall(printer.IconDone, "file_write: file written successfully", "file", params.Filename)
		return &tools.Response{
			Status: tools.StatusOK,
			Result: "File written successfully.",
		}, nil
	}
	if _, err := codec.GetCodec(ext); err == nil {
		// For codec-handled formats, write directly without validation
		// The codec will handle the file during read operations
		if err := t.state.Root.WriteFile(writePath, []byte(params.Content), 0o644); err != nil {
			t.printer.Error("file_write: failed to write file", "file", params.Filename, "err", err)
			return nil, fmt.Errorf("file_write: failed to write file: %w", err)
		}
	} else {
		// For plain text files, write directly
		if err := t.state.Root.WriteFile(writePath, []byte(params.Content), 0o644); err != nil {
			t.printer.Error("file_write: failed to write file", "file", params.Filename, "err", err)
			return nil, fmt.Errorf("file_write: failed to write file: %w", err)
		}
	}

	t.printer.ToolCall(printer.IconDone, "file_write: file written successfully", "file", params.Filename)
	return &tools.Response{
		Status: tools.StatusOK,
		Result: "File written successfully.",
	}, nil
}
