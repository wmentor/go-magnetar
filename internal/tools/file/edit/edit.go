package edit

import (
	"context"
	"fmt"
	"os"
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

var editStat atomic.Int64

// FileEditParams represents parameters for the edit tool.
type FileEditParams struct {
	Filename string `json:"filename" jsonschema_description:"Path to the file to edit"`
	OldText  string `json:"old_text" jsonschema_description:"Text to search for and replace (case-sensitive, must appear exactly once)"`
	NewText  string `json:"new_text" jsonschema_description:"Text to replace with"`
}

// Tool provides file editing operations as LLM tools.
type Tool struct {
	cfg     *config.Config
	printer printer.Printer
	state   *plugin.State
}

// NewTool creates a new Tool instance.
func NewTool(cfg *config.Config, p printer.Printer, state *plugin.State) *Tool {
	return &Tool{
		cfg:     cfg,
		state:   state,
		printer: p,
	}
}

func GetEditStat() int64 {
	return editStat.Load()
}

// Name returns the tool name.
func (t *Tool) Name() string {
	return "edit"
}

// Description returns the tool description.
func (t *Tool) Description() string {
	return "Edit a plain-text file by replacing text. " +
		"Requires old_text to appear EXACTLY ONCE in the file. CASE-SENSITIVE search. " +
		"NOT supported for binary/structured formats: .docx, .pdf, .odt, .xlsx, .pptx — " +
		"use file_write or a dedicated tool for those."
}

// FileEdit reads a file, replaces occurrences of oldText with newText, and writes the result back.
// Returns a tools.Response with the result string and success flag.
// Note: Uses exact string replacement.
// If oldText appears multiple times, returns an error asking for more context.
func (t *Tool) FileEdit(ctx context.Context, params *FileEditParams) (any, error) {
	if params == nil {
		return nil, errors.New("invalid params")
	}

	editStat.Add(1)

	t.printer.ToolCall(printer.IconSave, "edit", "file", params.Filename, "replacements", 1)

	if t.state.ReadOnly {
		t.printer.Error("edit: blocked by read-only mode", "file", params.Filename)
		return nil, errors.New("edit is disabled in read-only mode")
	}

	// Check security
	if !security.IsSafePath(ctx, t.state, params.Filename) {
		t.printer.Error("edit: blocked unsafe path", "file", params.Filename)
		return nil, errors.New("file path is not allowed")
	}

	// Read the file
	content, err := t.readFileContent(ctx, params.Filename)
	if err != nil {
		t.printer.Error("edit: failed to read file", "file", params.Filename, "err", err)
		return nil, err
	}

	// Check if oldText exists
	if !strings.Contains(content, params.OldText) {
		t.printer.Print(printer.IconTool, "edit: old_text not found in file", "file", params.Filename)
		return &tools.Response{
			Status: tools.StatusOK,
			Result: "warning: old_text not found in file, no changes made",
		}, nil
	}

	// Count occurrences - requires exact match and unique occurrence
	count := strings.Count(content, params.OldText)
	if count > 1 {
		t.printer.Error("edit: old_text appears multiple times", "file", params.Filename, "count", count)
		return nil, fmt.Errorf("edit: old_text appears %d times in the file", count)
	}

	t.outputDiff(params.OldText, params.NewText)

	// Perform replacement (single occurrence)
	newContent := strings.Replace(content, params.OldText, params.NewText, 1)

	// Write the file back
	err = t.writeFileContent(ctx, params.Filename, newContent)
	if err != nil {
		t.printer.Error("edit: failed to write file", "file", params.Filename, "err", err)
		return nil, fmt.Errorf("edit: failed to write file: %w", err)
	}

	t.printer.ToolCall(printer.IconDone, "edit: file edited successfully", "file", params.Filename)
	return &tools.Response{
		Status: tools.StatusOK,
		Result: "File edited successfully. Changes have been saved.",
	}, nil
}

// readFileContent reads file content as raw bytes.
// Returns an error for formats handled by a codec (.docx, .pdf, .odt, .xlsx, .pptx, .csv, .tsv, .html, .htm)
// because those are binary or structured formats that cannot be round-tripped through text replacement.
// Use file_write or a dedicated tool for such formats.
func (t *Tool) readFileContent(ctx context.Context, filename string) (string, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	if _, err := codec.GetCodec(ext); err == nil {
		return "", fmt.Errorf(
			"edit cannot edit %s files: use file_write or a dedicated tool for this format", ext,
		)
	}

	var data []byte
	var err error

	readPath, err := security.NormalizePath(ctx, t.state, filename)
	if err != nil {
		return "", fmt.Errorf("edit: failed to normalize path: %w", err)
	}

	root := t.state.RootFor(ctx)
	if root == nil {
		data, err = os.ReadFile(readPath)
	} else {
		data, err = root.ReadFile(readPath)
	}
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// writeFileContent writes content to file.
func (t *Tool) writeFileContent(ctx context.Context, filename string, content string) error {
	// Normalize absolute paths to relative paths for the sandboxed root
	writePath, err := security.NormalizePath(ctx, t.state, filename)
	if err != nil {
		return fmt.Errorf("edit: failed to normalize path: %w", err)
	}

	// Create directories if they don't exist
	dir := filepath.Dir(writePath)
	root := t.state.RootFor(ctx)
	if root == nil {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}

		return os.WriteFile(writePath, []byte(content), 0o644)
	}

	if err := root.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	return root.WriteFile(writePath, []byte(content), 0o644)
}

func (t *Tool) outputDiff(oldText string, newText string) {
	lines := computeDiff(oldText, newText)
	t.printer.PrintRaw(formatDiff(lines))
}
