package imap

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/tools"
)

type ListFoldersParams struct{}

type ListFoldersTool struct{ *tool }

func NewListFoldersTool(s *plugin.State) *ListFoldersTool { return &ListFoldersTool{newTool(s)} }

func (t *ListFoldersTool) Name() string { return "imap_list_folders" }

func (t *ListFoldersTool) Description() string { return "List folders in the configured IMAP account." }

func (t *ListFoldersTool) Exec(ctx context.Context, _ *ListFoldersParams) (any, error) {
	t.state.Printer.ToolCall(printer.IconMail, t.Name())
	client, err := t.connect(ctx)
	if err != nil {
		return nil, err
	}
	defer client.Close()
	boxes, err := client.List("", "*", nil).Collect()
	if err != nil {
		return nil, fmt.Errorf("imap: list folders: %w", err)
	}
	names := make([]string, 0, len(boxes))
	for _, box := range boxes {
		names = append(names, box.Mailbox)
	}
	encoded, err := json.Marshal(names)
	if err != nil {
		return nil, fmt.Errorf("imap: encode folders: %w", err)
	}
	return &tools.Response{Status: tools.StatusOK, Result: string(encoded)}, nil
}
