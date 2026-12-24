package acp

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestServeLoadCancelledToolReplay verifies that tool calls without a stored
// result (a cancelled turn persisted in the full log) are replayed as failed
// with a cancellation notice, while answered calls stay completed.
func TestServeLoadCancelledToolReplay(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		msgs       []ReplayMessage
		wantStatus map[string]string // toolCallID -> expected status
	}{
		{
			name: "unanswered call replays as failed",
			msgs: []ReplayMessage{
				{Role: "user", Content: "run the command"},
				{
					Role: "assistant",
					ToolCalls: []ReplayToolCall{
						{ID: "call-1", Name: "exec", Arguments: `{"command":"sleep 100"}`},
					},
				},
				// No tool result: the prompt was cancelled mid-call.
			},
			wantStatus: map[string]string{"call-1": "failed"},
		},
		{
			name: "answered and unanswered calls in one assistant message",
			msgs: []ReplayMessage{
				{Role: "user", Content: "read two files"},
				{
					Role: "assistant",
					ToolCalls: []ReplayToolCall{
						{ID: "call-1", Name: "file_read", Arguments: `{"filename":"a.md"}`},
						{ID: "call-2", Name: "file_read", Arguments: `{"filename":"b.md"}`},
					},
				},
				{Role: "tool", ToolCallID: "call-1", Content: `{"status":"OK","result":"file body"}`},
				// call-2 never finished.
			},
			wantStatus: map[string]string{"call-1": "completed", "call-2": "failed"},
		},
		{
			name: "fully answered history stays completed",
			msgs: []ReplayMessage{
				{Role: "user", Content: "read the file"},
				{
					Role: "assistant",
					ToolCalls: []ReplayToolCall{
						{ID: "call-1", Name: "file_read", Arguments: `{"filename":"a.md"}`},
					},
				},
				{Role: "tool", ToolCallID: "call-1", Content: `{"status":"OK","result":"file body"}`},
				{Role: "assistant", Content: "here is the file"},
			},
			wantStatus: map[string]string{"call-1": "completed"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := newLoaderBackend()
			backend.msgs = tt.msgs

			sessionID := uuid.NewString()
			msgs := runServe(t, loadLine(t, 1, sessionID, t.TempDir())+"\n", backend)
			resp := findByID(t, msgs, 1)
			require.Nil(t, resp.Error)

			probes := probeUpdates(t, msgs, sessionID)
			require.NotEmpty(t, probes)

			// Check the terminal status of every tool call: the last
			// tool_call_update per ID wins (the result update for answered
			// calls, the cancellation update for unanswered ones).
			terminal := make(map[string]string)
			var cancelNotice string
			for _, p := range probes {
				if p.SessionUpdate != "tool_call" && p.SessionUpdate != "tool_call_update" {
					continue
				}
				terminal[p.ToolCallID] = p.Status
				if p.Status == "failed" && len(p.Content) > 0 {
					cancelNotice = string(p.Content)
				}
			}

			for id, want := range tt.wantStatus {
				assert.Equal(t, want, terminal[id], "terminal status for %s", id)
			}

			if tt.wantStatus["call-1"] == "failed" || tt.wantStatus["call-2"] == "failed" {
				assert.Contains(t, cancelNotice, "cancelled")
			}
		})
	}
}
