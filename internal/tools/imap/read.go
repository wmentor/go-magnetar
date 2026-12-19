package imap

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	imaplib "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-message/mail"

	htmlcodec "github.com/wmentor/go-magnetar/internal/codec/html"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/tools"
)

type ReadParams struct {
	Folder   *string `json:"folder,omitempty" jsonschema_description:"Mailbox to read; defaults to the configured folder or INBOX."`
	Sequence *uint32 `json:"sequence,omitempty" jsonschema_description:"Message sequence number; supply this or uid."`
	UID      *uint32 `json:"uid,omitempty" jsonschema_description:"Stable IMAP message UID; supply this or sequence."`
}

type ReadTool struct{ *tool }

func NewReadTool(s *plugin.State) *ReadTool { return &ReadTool{newTool(s)} }

func (t *ReadTool) Name() string { return "imap_read" }

func (t *ReadTool) Description() string {
	return "Read one IMAP message by sequence number or UID, including its Markdown body and attachment names."
}

type messageResult struct {
	Sequence    uint32   `json:"sequence"`
	UID         uint32   `json:"uid"`
	From        string   `json:"from"`
	To          string   `json:"to"`
	Subject     string   `json:"subject"`
	Date        string   `json:"date"`
	Body        string   `json:"body"`
	Attachments []string `json:"attachments,omitempty"`
}

func parseMessage(raw []byte) (*messageResult, error) {
	r, err := mail.CreateReader(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("imap: parse message: %w", err)
	}
	defer r.Close()
	result := &messageResult{}
	result.From = r.Header.Get("From")
	result.To = r.Header.Get("To")
	result.Subject, _ = r.Header.Subject()
	if date, err := r.Header.Date(); err == nil {
		result.Date = date.Format("2006-01-02T15:04:05Z07:00")
	}
	var plain, html string
	for {
		part, err := r.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("imap: parse message part: %w", err)
		}
		switch h := part.Header.(type) {
		case *mail.AttachmentHeader:
			name, err := h.Filename()
			if err == nil && name != "" {
				result.Attachments = append(result.Attachments, name)
			}
		case *mail.InlineHeader:
			kind, _, err := h.ContentType()
			if err != nil {
				return nil, fmt.Errorf("imap: content type: %w", err)
			}
			body, err := io.ReadAll(io.LimitReader(part.Body, 10<<20+1))
			if err != nil {
				return nil, fmt.Errorf("imap: read body: %w", err)
			}
			if len(body) > 10<<20 {
				return nil, errors.New("imap: message body exceeds 10 MiB")
			}
			if kind == "text/plain" && plain == "" {
				plain = string(body)
			}
			if kind == "text/html" && html == "" {
				html = string(body)
			}
		}
	}
	result.Body = plain
	if result.Body == "" && html != "" {
		result.Body, err = (&htmlcodec.Codec{}).ProcessContent(html, "")
		if err != nil {
			return nil, fmt.Errorf("imap: convert HTML body: %w", err)
		}
	}
	return result, nil
}

func (t *ReadTool) Exec(ctx context.Context, p *ReadParams) (any, error) {
	if p == nil || (p.Sequence == nil) == (p.UID == nil) ||
		(p.Sequence != nil && *p.Sequence == 0) || (p.UID != nil && *p.UID == 0) {
		return nil, errors.New("imap: provide exactly one of sequence or uid")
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
	section := &imaplib.FetchItemBodySection{Peek: true}
	var nums imaplib.NumSet
	if p.UID != nil {
		nums = imaplib.UIDSetNum(imaplib.UID(*p.UID))
	} else {
		nums = imaplib.SeqSetNum(*p.Sequence)
	}
	messages, err := client.Fetch(nums, &imaplib.FetchOptions{UID: true, BodySection: []*imaplib.FetchItemBodySection{section}}).Collect()
	if err != nil {
		return nil, fmt.Errorf("imap: read message: %w", err)
	}
	if len(messages) == 0 {
		return nil, errors.New("imap: message not found")
	}
	result, err := parseMessage(messages[0].FindBodySection(section))
	if err != nil {
		return nil, err
	}
	result.Sequence, result.UID = messages[0].SeqNum, uint32(messages[0].UID)
	encoded, err := json.Marshal(result)
	if err != nil {
		return nil, fmt.Errorf("imap: encode message: %w", err)
	}
	return &tools.Response{Status: tools.StatusOK, Result: string(encoded)}, nil
}
