package imap

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	imaplib "github.com/emersion/go-imap/v2"

	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/tools"
)

type SearchParams struct {
	Folder  *string `json:"folder,omitempty" jsonschema_description:"Mailbox to search; defaults to the configured folder or INBOX."`
	From    *string `json:"from,omitempty" jsonschema_description:"Match sender address or name."`
	To      *string `json:"to,omitempty" jsonschema_description:"Match recipient address or name."`
	Subject *string `json:"subject,omitempty" jsonschema_description:"Match subject text."`
	Since   *string `json:"since,omitempty" jsonschema_description:"Include messages on or after this date (YYYY-MM-DD)."`
	Before  *string `json:"before,omitempty" jsonschema_description:"Include messages before this date (YYYY-MM-DD)."`
	Unseen  *bool   `json:"unseen,omitempty" jsonschema_description:"Only messages without the Seen flag."`
	Flagged *bool   `json:"flagged,omitempty" jsonschema_description:"Only messages with the Flagged flag."`
	Query   *string `json:"query,omitempty" jsonschema_description:"Match text in message headers or body."`
}

type SearchTool struct{ *tool }

func NewSearchTool(s *plugin.State) *SearchTool { return &SearchTool{newTool(s)} }

func (t *SearchTool) Name() string { return "imap_search" }

func (t *SearchTool) Description() string {
	return "Search messages in an IMAP folder and return their UIDs."
}

func searchCriteria(p *SearchParams) (*imaplib.SearchCriteria, error) {
	if p == nil {
		return nil, fmt.Errorf("imap: invalid search parameters")
	}
	c := &imaplib.SearchCriteria{}
	for _, field := range []struct {
		key   string
		value *string
	}{{"From", p.From}, {"To", p.To}, {"Subject", p.Subject}} {
		if field.value != nil && *field.value != "" {
			c.Header = append(c.Header, imaplib.SearchCriteriaHeaderField{Key: field.key, Value: *field.value})
		}
	}
	for _, field := range []struct {
		value  *string
		target *time.Time
	}{{p.Since, &c.Since}, {p.Before, &c.Before}} {
		if field.value != nil && *field.value != "" {
			date, err := time.Parse("2006-01-02", *field.value)
			if err != nil {
				return nil, fmt.Errorf("imap: invalid date %q: %w", *field.value, err)
			}
			*field.target = date
		}
	}
	if p.Unseen != nil && *p.Unseen {
		c.NotFlag = append(c.NotFlag, imaplib.FlagSeen)
	}
	if p.Flagged != nil && *p.Flagged {
		c.Flag = append(c.Flag, imaplib.FlagFlagged)
	}
	if p.Query != nil && *p.Query != "" {
		c.Text = append(c.Text, *p.Query)
	}
	return c, nil
}

func (t *SearchTool) Exec(ctx context.Context, p *SearchParams) (any, error) {
	criteria, err := searchCriteria(p)
	if err != nil {
		return nil, err
	}
	t.state.Printer.ToolCall(printer.IconMail, t.Name(), "folder", t.folder(p.Folder))
	client, err := t.connect(ctx)
	if err != nil {
		return nil, err
	}
	defer client.Close()
	if _, err = client.Select(t.folder(p.Folder), &imaplib.SelectOptions{ReadOnly: true}).Wait(); err != nil {
		return nil, fmt.Errorf("imap: select folder: %w", err)
	}
	data, err := client.UIDSearch(criteria, nil).Wait()
	if err != nil {
		return nil, fmt.Errorf("imap: search: %w", err)
	}
	encoded, err := json.Marshal(data.AllUIDs())
	if err != nil {
		return nil, fmt.Errorf("imap: encode search results: %w", err)
	}
	return &tools.Response{Status: tools.StatusOK, Result: string(encoded)}, nil
}
