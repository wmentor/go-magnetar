package session

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/acp"
)

func TestDeriveTitle(t *testing.T) {
	t.Parallel()

	longText := strings.Repeat("word ", 30) // 150 chars, many words

	tests := []struct {
		name string
		msgs []openai.ChatCompletionMessage
		want string
	}{
		{
			name: "first user message",
			msgs: []openai.ChatCompletionMessage{
				{Role: openai.ChatMessageRoleSystem, Content: "system prompt"},
				{Role: openai.ChatMessageRoleUser, Content: "fix the login bug"},
				{Role: openai.ChatMessageRoleAssistant, Content: "done"},
				{Role: openai.ChatMessageRoleUser, Content: "second question"},
			},
			want: "fix the login bug",
		},
		{
			name: "whitespace collapsed",
			msgs: []openai.ChatCompletionMessage{
				{Role: openai.ChatMessageRoleUser, Content: "  fix\n\tthe   login\n bug  "},
			},
			want: "fix the login bug",
		},
		{
			name: "command-like input skipped",
			msgs: []openai.ChatCompletionMessage{
				{Role: openai.ChatMessageRoleUser, Content: "/index docs/guide.md"},
				{Role: openai.ChatMessageRoleUser, Content: "what does it do?"},
			},
			want: "what does it do?",
		},
		{
			name: "empty user content skipped",
			msgs: []openai.ChatCompletionMessage{
				{Role: openai.ChatMessageRoleUser, Content: "   "},
				{Role: openai.ChatMessageRoleUser, Content: "real question"},
			},
			want: "real question",
		},
		{
			name: "multi-part content flattened",
			msgs: []openai.ChatCompletionMessage{
				{Role: openai.ChatMessageRoleUser, MultiContent: []openai.ChatMessagePart{
					{Type: openai.ChatMessagePartTypeText, Text: "part one"},
					{Type: openai.ChatMessagePartTypeImageURL},
					{Type: openai.ChatMessagePartTypeText, Text: "part two"},
				}},
			},
			want: "part one part two",
		},
		{
			name: "long text truncated at word boundary",
			msgs: []openai.ChatCompletionMessage{
				{Role: openai.ChatMessageRoleUser, Content: longText},
			},
			want: strings.Repeat("word ", 15) + "word…",
		},
		{
			name: "no user text yields empty title",
			msgs: []openai.ChatCompletionMessage{
				{Role: openai.ChatMessageRoleSystem, Content: "system"},
				{Role: openai.ChatMessageRoleAssistant, Content: "answer"},
			},
			want: "",
		},
		{
			name: "empty history",
			msgs: nil,
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := deriveTitle(tt.msgs); got != tt.want {
				t.Errorf("deriveTitle() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTruncateTitle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		text  string
		limit int
		want  string
	}{
		{name: "within limit unchanged", text: "short text", limit: 80, want: "short text"},
		{name: "exact limit unchanged", text: "abcde", limit: 5, want: "abcde"},
		{name: "cut at word boundary", text: "aaa bbb ccc", limit: 8, want: "aaa bbb…"},
		{name: "single long word hard cut", text: "abcdefghij", limit: 5, want: "abcde…"},
		{name: "unicode runes counted", text: "привет мир пока", limit: 11, want: "привет мир…"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := truncateTitle(tt.text, tt.limit); got != tt.want {
				t.Errorf("truncateTitle(%q, %d) = %q, want %q", tt.text, tt.limit, got, tt.want)
			}
		})
	}
}

func TestPromptAutoTitle(t *testing.T) {
	t.Parallel()

	m, _, dir := newStoreTestManager(t)
	cwd := canonicalTempDir(t)

	id, err := m.NewSession(context.Background(), cwd)
	if err != nil {
		t.Fatalf("NewSession error: %v", err)
	}

	var events []acp.NotifyEvent
	notify := func(ev acp.NotifyEvent) { events = append(events, ev) }

	if reason, perr := m.Prompt(context.Background(), id, "fix the login bug", notify); perr != nil || reason != StopEndTurn {
		t.Fatalf("Prompt = (%q, %v), want (%q, nil)", reason, perr, StopEndTurn)
	}

	// The title is persisted in the envelope.
	env := readEnvelope(t, sessionFilePath(dir, id))
	if env.Title != "fix the login bug" {
		t.Errorf("persisted title = %q, want %q", env.Title, "fix the login bug")
	}

	// A session_info_update event announces the new title exactly once.
	var infoEvents []acp.NotifyEvent
	for _, ev := range events {
		if ev.Kind == acp.KindSessionInfoUpdate {
			infoEvents = append(infoEvents, ev)
		}
	}
	if len(infoEvents) != 1 || infoEvents[0].Title != "fix the login bug" {
		t.Fatalf("session_info_update events = %+v, want one with the title", infoEvents)
	}

	// The listing carries the title.
	infos, lerr := m.ListSessions()
	if lerr != nil {
		t.Fatalf("ListSessions error: %v", lerr)
	}
	if info := findInfo(t, infos, id); info.Title != "fix the login bug" {
		t.Errorf("listed title = %q, want %q", info.Title, "fix the login bug")
	}

	// The second prompt must not re-derive or re-announce the title.
	events = nil
	if reason, perr := m.Prompt(context.Background(), id, "another question entirely", notify); perr != nil || reason != StopEndTurn {
		t.Fatalf("second Prompt = (%q, %v), want (%q, nil)", reason, perr, StopEndTurn)
	}
	for _, ev := range events {
		if ev.Kind == acp.KindSessionInfoUpdate {
			t.Errorf("unexpected second session_info_update: %+v", ev)
		}
	}

	env = readEnvelope(t, sessionFilePath(dir, id))
	if env.Title != "fix the login bug" {
		t.Errorf("title changed on second save: %q", env.Title)
	}
}

func TestSetTitle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		setup     string // "saved", "fresh", "unknown", "invalid-id"
		title     string
		want      string
		wantErrIs []error
	}{
		{name: "manual title overrides auto", setup: "saved", title: "My custom title", want: "My custom title"},
		{name: "whitespace collapsed and truncated", setup: "saved", title: "  my\n  title  ", want: "my title"},
		{name: "empty title clears override", setup: "saved", title: "", want: "fix the login bug"},
		{name: "fresh session without history file", setup: "fresh", title: "Named early", want: "Named early"},
		{
			name:      "unknown session",
			setup:     "unknown",
			title:     "x",
			wantErrIs: []error{ErrUnknownSession, acp.ErrUnknownSession},
		},
		{
			name:      "invalid id",
			setup:     "invalid-id",
			title:     "x",
			wantErrIs: []error{ErrInvalidSessionID, acp.ErrInvalidSessionID},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, _, dir := newStoreTestManager(t)
			cwd := canonicalTempDir(t)

			var id string

			switch tt.setup {
			case "unknown":
				id = uuid.NewString()
			case "invalid-id":
				id = "../escape"
			default:
				var err error
				id, err = m.NewSession(context.Background(), cwd)
				if err != nil {
					t.Fatalf("NewSession error: %v", err)
				}
				if tt.setup == "saved" {
					if reason, perr := m.Prompt(context.Background(), id, "fix the login bug", nil); perr != nil || reason != StopEndTurn {
						t.Fatalf("Prompt = (%q, %v), want (%q, nil)", reason, perr, StopEndTurn)
					}
				}
			}

			err := m.SetTitle(id, tt.title)

			for _, want := range tt.wantErrIs {
				if !errors.Is(err, want) {
					t.Errorf("SetTitle error = %v, want %v", err, want)
				}
			}
			if len(tt.wantErrIs) > 0 {
				return
			}
			if err != nil {
				t.Fatalf("SetTitle error: %v", err)
			}

			infos, lerr := m.ListSessions()
			if lerr != nil {
				t.Fatalf("ListSessions error: %v", lerr)
			}
			if info := findInfo(t, infos, id); info.Title != tt.want {
				t.Errorf("listed title = %q, want %q", info.Title, tt.want)
			}

			if tt.setup == "saved" {
				// The manual title is persisted immediately.
				env := readEnvelope(t, sessionFilePath(dir, id))
				if env.Title != tt.want {
					t.Errorf("persisted title = %q, want %q", env.Title, tt.want)
				}
			}
		})
	}
}

func TestTitleSurvivesLoad(t *testing.T) {
	t.Parallel()

	m, _, dir := newStoreTestManager(t)
	cwd := canonicalTempDir(t)

	id, err := m.NewSession(context.Background(), cwd)
	if err != nil {
		t.Fatalf("NewSession error: %v", err)
	}
	if reason, perr := m.Prompt(context.Background(), id, "fix the login bug", nil); perr != nil || reason != StopEndTurn {
		t.Fatalf("Prompt = (%q, %v), want (%q, nil)", reason, perr, StopEndTurn)
	}
	if serr := m.SetTitle(id, "Manual name"); serr != nil {
		t.Fatalf("SetTitle error: %v", serr)
	}

	if cerr := m.CloseSession(id); cerr != nil {
		t.Fatalf("CloseSession error: %v", cerr)
	}

	// Persisted-only listing carries the stored title.
	infos, lerr := m.ListSessions()
	if lerr != nil {
		t.Fatalf("ListSessions error: %v", lerr)
	}
	if info := findInfo(t, infos, id); info.Title != "Manual name" {
		t.Errorf("persisted-only title = %q, want %q", info.Title, "Manual name")
	}

	// Loading restores the title; the next save keeps it.
	if lerr := m.LoadSession(context.Background(), id, cwd); lerr != nil {
		t.Fatalf("LoadSession error: %v", lerr)
	}
	if reason, perr := m.Prompt(context.Background(), id, "next question", nil); perr != nil || reason != StopEndTurn {
		t.Fatalf("Prompt after load = (%q, %v), want (%q, nil)", reason, perr, StopEndTurn)
	}

	env := readEnvelope(t, sessionFilePath(dir, id))
	if env.Title != "Manual name" {
		t.Errorf("title after load+save = %q, want %q", env.Title, "Manual name")
	}
}

func TestLegacyFileDerivesTitleOnSave(t *testing.T) {
	t.Parallel()

	m, _, dir := newStoreTestManager(t)
	cwd := canonicalTempDir(t)
	id := uuid.NewString()

	writePersisted(t, m.store, id, cwd) // envelope without title

	if lerr := m.LoadSession(context.Background(), id, cwd); lerr != nil {
		t.Fatalf("LoadSession error: %v", lerr)
	}

	// The legacy file has no title: the first save derives it from history.
	if reason, perr := m.Prompt(context.Background(), id, "next question", nil); perr != nil || reason != StopEndTurn {
		t.Fatalf("Prompt = (%q, %v), want (%q, nil)", reason, perr, StopEndTurn)
	}

	env := readEnvelope(t, sessionFilePath(dir, id))
	if env.Title != "hello" { // first user message of the persisted history
		t.Errorf("derived title = %q, want %q", env.Title, "hello")
	}
}
