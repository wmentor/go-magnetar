package session

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/sashabaranov/go-openai"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/acp"
)

func TestSessionMessagesErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		noStore   bool
		unknownID bool
		wantErr   error
	}{
		{name: "no store configured", noStore: true, wantErr: ErrLoadNotSupported},
		{name: "unknown session", unknownID: true, wantErr: ErrUnknownSession},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, _, _ := newStoreTestManager(t)
			if tt.noStore {
				m.store = nil
			}

			id := uuid.NewString()
			if !tt.unknownID {
				var err error

				id, err = m.NewSession(t.Context(), t.TempDir())
				require.NoError(t, err)
			}

			msgs, err := m.SessionMessages(id)
			require.ErrorIs(t, err, tt.wantErr)
			assert.Nil(t, msgs)
		})
	}
}

func TestSessionMessagesAfterLoad(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: "loaded history converted to plain replay messages"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, _, dir := newStoreTestManager(t)
			id := uuid.NewString()
			cwd := t.TempDir()

			stored := []openai.ChatCompletionMessage{
				{Role: openai.ChatMessageRoleSystem, Content: "system prompt"},
				{Role: openai.ChatMessageRoleUser, Content: "question"},
				{
					Role: openai.ChatMessageRoleAssistant,
					ToolCalls: []openai.ToolCall{
						{ID: "call-1", Function: openai.FunctionCall{Name: "file_read", Arguments: `{"filename":"a.md"}`}},
					},
				},
				{Role: openai.ChatMessageRoleTool, ToolCallID: "call-1", Content: `{"status":"OK","result":"body"}`},
				{Role: openai.ChatMessageRoleAssistant, Content: "answer"},
			}
			writeEnvelopeFile(t, dir, id, cwd, stored)

			require.NoError(t, m.LoadSession(t.Context(), id, cwd))

			msgs, err := m.SessionMessages(id)
			require.NoError(t, err)
			require.Len(t, msgs, len(stored))

			assert.Equal(t, "system", msgs[0].Role)
			assert.Equal(t, "system prompt", msgs[0].Content)
			assert.Equal(t, "user", msgs[1].Role)
			assert.Equal(t, "question", msgs[1].Content)

			assert.Equal(t, "assistant", msgs[2].Role)
			require.Len(t, msgs[2].ToolCalls, 1)
			assert.Equal(t, acp.ReplayToolCall{ID: "call-1", Name: "file_read", Arguments: `{"filename":"a.md"}`}, msgs[2].ToolCalls[0])

			assert.Equal(t, "tool", msgs[3].Role)
			assert.Equal(t, "call-1", msgs[3].ToolCallID)
			assert.Equal(t, `{"status":"OK","result":"body"}`, msgs[3].Content)

			assert.Equal(t, "assistant", msgs[4].Role)
			assert.Equal(t, "answer", msgs[4].Content)
		})
	}
}

func TestReplayMessagesConversion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		msg         openai.ChatCompletionMessage
		wantContent string
		wantCalls   []acp.ReplayToolCall
	}{
		{
			name:        "plain content preserved",
			msg:         openai.ChatCompletionMessage{Role: "user", Content: "hello"},
			wantContent: "hello",
		},
		{
			name: "multi content flattened to text parts",
			msg: openai.ChatCompletionMessage{
				Role: "user",
				MultiContent: []openai.ChatMessagePart{
					{Type: openai.ChatMessagePartTypeText, Text: "first"},
					{Type: openai.ChatMessagePartTypeImageURL},
					{Type: openai.ChatMessagePartTypeText, Text: "second"},
				},
			},
			wantContent: "first\nsecond",
		},
		{
			name: "plain content wins over multi content",
			msg: openai.ChatCompletionMessage{
				Role:         "user",
				Content:      "plain",
				MultiContent: []openai.ChatMessagePart{{Type: openai.ChatMessagePartTypeText, Text: "multi"}},
			},
			wantContent: "plain",
		},
		{
			name: "tool calls converted",
			msg: openai.ChatCompletionMessage{
				Role: "assistant",
				ToolCalls: []openai.ToolCall{
					{ID: "c1", Function: openai.FunctionCall{Name: "exec", Arguments: `{"command":"ls"}`}},
					{ID: "c2", Function: openai.FunctionCall{Name: "file_list", Arguments: ""}},
				},
			},
			wantCalls: []acp.ReplayToolCall{
				{ID: "c1", Name: "exec", Arguments: `{"command":"ls"}`},
				{ID: "c2", Name: "file_list"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := replayMessages([]openai.ChatCompletionMessage{tt.msg})
			require.Len(t, got, 1)
			assert.Equal(t, tt.msg.Role, got[0].Role)
			assert.Equal(t, tt.wantContent, got[0].Content)
			assert.Equal(t, tt.msg.ToolCallID, got[0].ToolCallID)
			assert.Equal(t, tt.wantCalls, got[0].ToolCalls)
		})
	}
}

// TestLoadSessionProtocolSentinels verifies that load failures carry the
// plain-typed protocol-core sentinels alongside the package-local ones, so
// the ACP protocol layer can map them to JSON-RPC error codes.
func TestLoadSessionProtocolSentinels(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		live      bool // register a live session first and reuse its id
		wantLocal error
		wantACP   error
	}{
		{
			name:      "missing file maps to unknown session",
			wantLocal: ErrSessionNotFound,
			wantACP:   acp.ErrUnknownSession,
		},
		{
			name:      "live collision maps to session busy",
			live:      true,
			wantLocal: ErrSessionExists,
			wantACP:   acp.ErrSessionBusy,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, _, dir := newStoreTestManager(t)
			id := uuid.NewString()
			cwd := t.TempDir()

			if tt.live {
				writeEnvelopeFile(t, dir, id, cwd, sampleMessages())
				require.NoError(t, m.LoadSession(t.Context(), id, cwd))
			}

			err := m.LoadSession(t.Context(), id, cwd)
			require.Error(t, err)
			assert.True(t, errors.Is(err, tt.wantLocal), "local sentinel missing: %v", err)
			assert.True(t, errors.Is(err, tt.wantACP), "protocol sentinel missing: %v", err)
		})
	}
}
