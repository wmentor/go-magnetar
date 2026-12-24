package agent

import (
	"reflect"
	"testing"

	"github.com/sashabaranov/go-openai"
)

// TestFullLogSurvivesCompactionAndTrim verifies that the archival full log
// keeps every appended message even when the working context is replaced
// (compaction) or trimmed, and that SetMessages resets both histories.
func TestFullLogSurvivesCompactionAndTrim(t *testing.T) {
	t.Parallel()

	sys := trimTestText(openai.ChatMessageRoleSystem, "sys")
	u1 := trimTestText(openai.ChatMessageRoleUser, "u1")
	a1 := trimTestAssistantCalls("call-1")
	t1 := trimTestToolMsg("call-1", "t1")
	u2 := trimTestText(openai.ChatMessageRoleUser, "u2")

	tests := []struct {
		name        string
		initial     []openai.ChatCompletionMessage
		appendMsgs  []openai.ChatCompletionMessage
		compactTo   []openai.ChatCompletionMessage // working context replacement; nil = no compaction
		wantFull    []openai.ChatCompletionMessage
		wantWorking []openai.ChatCompletionMessage
	}{
		{
			name:       "appends accumulate in full log",
			initial:    []openai.ChatCompletionMessage{sys},
			appendMsgs: []openai.ChatCompletionMessage{u1, a1, t1, u2},
			wantFull:   []openai.ChatCompletionMessage{sys, u1, a1, t1, u2},
			wantWorking: []openai.ChatCompletionMessage{
				sys, u1, a1, t1, u2,
			},
		},
		{
			name:        "compaction replaces working context only",
			initial:     []openai.ChatCompletionMessage{sys, u1, a1, t1},
			appendMsgs:  []openai.ChatCompletionMessage{u2},
			compactTo:   []openai.ChatCompletionMessage{sys, trimTestText(openai.ChatMessageRoleAssistant, "summary")},
			wantFull:    []openai.ChatCompletionMessage{sys, u1, a1, t1, u2},
			wantWorking: []openai.ChatCompletionMessage{sys, trimTestText(openai.ChatMessageRoleAssistant, "summary")},
		},
		{
			name:       "no appends falls back to working context",
			initial:    []openai.ChatCompletionMessage{sys, u1},
			appendMsgs: nil,
			wantFull:   []openai.ChatCompletionMessage{sys, u1},
			wantWorking: []openai.ChatCompletionMessage{
				sys, u1,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := NewBaseAgent(&AgentConfig{
				Messages:  append([]openai.ChatCompletionMessage(nil), tt.initial...),
				Printer:   trimTestPrinter{},
				LogPrefix: "agent",
			})

			for _, m := range tt.appendMsgs {
				a.appendMessage(m)
			}

			if tt.compactTo != nil {
				// Simulate compaction: only the working context is replaced.
				a.messages = tt.compactTo
			}

			if got := a.FullMessages(); !reflect.DeepEqual(got, tt.wantFull) {
				t.Errorf("FullMessages() mismatch\n got: %+v\nwant: %+v", got, tt.wantFull)
			}
			if got := a.Messages(); !reflect.DeepEqual(got, tt.wantWorking) {
				t.Errorf("Messages() mismatch\n got: %+v\nwant: %+v", got, tt.wantWorking)
			}
		})
	}
}

// TestSetMessagesResetsFullLog verifies that SetMessages resets the archival
// log to the new history (session restore semantics).
func TestSetMessagesResetsFullLog(t *testing.T) {
	t.Parallel()

	sys := trimTestText(openai.ChatMessageRoleSystem, "sys")
	u1 := trimTestText(openai.ChatMessageRoleUser, "u1")
	u2 := trimTestText(openai.ChatMessageRoleUser, "u2")

	tests := []struct {
		name    string
		restore []openai.ChatCompletionMessage
		append  []openai.ChatCompletionMessage
		want    []openai.ChatCompletionMessage
	}{
		{
			name:    "restore then append",
			restore: []openai.ChatCompletionMessage{sys, u1},
			append:  []openai.ChatCompletionMessage{u2},
			want:    []openai.ChatCompletionMessage{sys, u1, u2},
		},
		{
			name:    "restore only",
			restore: []openai.ChatCompletionMessage{sys},
			append:  nil,
			want:    []openai.ChatCompletionMessage{sys},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := NewBaseAgent(&AgentConfig{
				Messages:  []openai.ChatCompletionMessage{sys, u1, u2},
				Printer:   trimTestPrinter{},
				LogPrefix: "agent",
			})
			a.appendMessage(trimTestText(openai.ChatMessageRoleAssistant, "old"))

			a.SetMessages(tt.restore)
			for _, m := range tt.append {
				a.appendMessage(m)
			}

			if got := a.FullMessages(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("FullMessages() after SetMessages mismatch\n got: %+v\nwant: %+v", got, tt.want)
			}
		})
	}
}

// TestOnCompactionCallback verifies that the compaction callback receives the
// working-context message counts before and after compaction.
func TestOnCompactionCallback(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		install    bool
		wantCalled bool
	}{
		{name: "callback installed", install: true, wantCalled: true},
		{name: "no callback", install: false, wantCalled: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := NewBaseAgent(&AgentConfig{
				Messages: []openai.ChatCompletionMessage{
					trimTestText(openai.ChatMessageRoleSystem, "sys"),
				},
				Printer:   trimTestPrinter{},
				LogPrefix: "agent",
			})

			called := false
			if tt.install {
				a.SetOnCompaction(func(before, after int) {
					called = true
					if before != 3 || after != 2 {
						t.Errorf("callback counts = (%d, %d), want (3, 2)", before, after)
					}
				})
			}

			// Simulate the CompactIfNeeded tail: replace working context and
			// invoke the callback exactly like the real code path does.
			a.appendMessage(trimTestText(openai.ChatMessageRoleUser, "u1"))
			a.appendMessage(trimTestText(openai.ChatMessageRoleAssistant, "a1"))
			before := len(a.messages)
			a.messages = a.messages[:2]
			if a.onCompaction != nil {
				a.onCompaction(before, len(a.messages))
			}

			if called != tt.wantCalled {
				t.Errorf("callback called = %v, want %v", called, tt.wantCalled)
			}
		})
	}
}
