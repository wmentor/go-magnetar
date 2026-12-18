package tui

import (
	"fmt"
	"sync"
	"testing"
)

func TestTUIPrinter_BufferingBeforeProgram(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		setup    func(p *tuiPrinter)
		wantLen  int
		wantType bufferedMsgType
		wantMsg  string
	}{
		{
			name: "Info message buffered",
			setup: func(p *tuiPrinter) {
				p.Info("test info", "key", "value")
			},
			wantLen:  1,
			wantType: bufInfo,
			wantMsg:  "test info",
		},
		{
			name: "Error message buffered",
			setup: func(p *tuiPrinter) {
				p.Error("test error", "err", "something failed")
			},
			wantLen:  1,
			wantType: bufError,
			wantMsg:  "test error",
		},
		{
			name: "Warn message buffered",
			setup: func(p *tuiPrinter) {
				p.Warn("test warning")
			},
			wantLen:  1,
			wantType: bufInfo, // Warn uses sendInfo with prefix
			wantMsg:  "⚠️ test warning",
		},
		{
			name: "Debug message buffered",
			setup: func(p *tuiPrinter) {
				p.Debug("test debug")
			},
			wantLen:  1,
			wantType: bufDebug,
			wantMsg:  "test debug",
		},
		{
			name: "ToolCall message buffered",
			setup: func(p *tuiPrinter) {
				p.ToolCall("🔧", "test tool", "param", "value")
			},
			wantLen:  1,
			wantType: bufToolCall,
			wantMsg:  "test tool",
		},
		{
			name: "PrintRaw message buffered",
			setup: func(p *tuiPrinter) {
				p.PrintRaw("raw data")
			},
			wantLen:  1,
			wantType: bufPrintRaw,
			wantMsg:  "",
		},
		{
			name: "Multiple messages buffered",
			setup: func(p *tuiPrinter) {
				p.Info("first")
				p.Error("second")
				p.Warn("third")
			},
			wantLen:  3,
			wantType: bufInfo,
			wantMsg:  "first",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			t.Parallel()

			// Create printer with nil program
			p := NewTUIPrinter(nil, nil, true)
			tt.setup(p)

			p.mu.Lock()
			defer p.mu.Unlock()

			if len(p.buffer) != tt.wantLen {
				t.Errorf("buffer length = %d, want %d", len(p.buffer), tt.wantLen)
			}

			if tt.wantLen > 0 {
				msg := p.buffer[0]
				if msg.msgType != tt.wantType {
					t.Errorf("message type = %v, want %v", msg.msgType, tt.wantType)
				}
				if msg.message != tt.wantMsg {
					t.Errorf("message = %q, want %q", msg.message, tt.wantMsg)
				}
			}
		})
	}
}

func TestTUIPrinter_BufferOverflow(t *testing.T) {
	t.Parallel()

	p := NewTUIPrinter(nil, nil, false)

	// Add more than maxBufferSize messages
	for i := range maxBufferSize + 100 {
		p.Info(fmt.Sprintf("message %d", i))
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if len(p.buffer) != maxBufferSize {
		t.Errorf("buffer length = %d, want %d (maxBufferSize)", len(p.buffer), maxBufferSize)
	}

	// Verify oldest messages were dropped (should start from message 100)
	firstMsg := p.buffer[0]
	want := "message 100"
	if firstMsg.message != want {
		t.Errorf("first buffered message = %q, want %q", firstMsg.message, want)
	}
}

func TestTUIPrinter_DrainBuffer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		setup    func(p *tuiPrinter)
		wantLen  int
		wantType string
	}{
		{
			name: "Drain info and error messages",
			setup: func(p *tuiPrinter) {
				p.Info("test message 1")
				p.Error("test error")
			},
			wantLen:  2,
			wantType: "infoMsg",
		},
		{
			name: "Drain multiple message types",
			setup: func(p *tuiPrinter) {
				p.Info("info")
				p.Error("error")
				p.Warn("warning")
				p.PrintRaw("raw data")
			},
			wantLen:  4,
			wantType: "infoMsg",
		},
		{
			name: "Drain empty buffer",
			setup: func(p *tuiPrinter) {
				// No messages
			},
			wantLen:  0,
			wantType: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			t.Parallel()

			p := NewTUIPrinter(nil, nil, true)
			tt.setup(p)

			msgs := p.drainBuffer()

			if len(msgs) != tt.wantLen {
				t.Errorf("drainBuffer() returned %d messages, want %d", len(msgs), tt.wantLen)
			}

			// Verify buffer is cleared
			p.mu.Lock()
			if len(p.buffer) != 0 {
				t.Errorf("buffer should be empty after drainBuffer()")
			}
			p.mu.Unlock()

			// Verify message types for non-empty results
			if tt.wantLen > 0 {
				if tt.wantType == "infoMsg" {
					if _, ok := msgs[0].(infoMsg); !ok {
						t.Errorf("first message should be infoMsg, got %T", msgs[0])
					}
				}
			}
		})
	}
}

func TestTUIPrinter_DrainBufferMessageTypes(t *testing.T) {
	t.Parallel()

	p := NewTUIPrinter(nil, nil, true)

	// Add different message types
	p.Info("info message")
	p.Error("error message")
	p.ToolCall("🔧", "tool call")
	p.Debug("debug message")
	p.PrintRaw("raw data")

	msgs := p.drainBuffer()

	if len(msgs) != 5 {
		t.Fatalf("expected 5 messages, got %d", len(msgs))
	}

	// Verify each message type
	if _, ok := msgs[0].(infoMsg); !ok {
		t.Errorf("msgs[0] should be infoMsg, got %T", msgs[0])
	}
	if _, ok := msgs[1].(errorMsg); !ok {
		t.Errorf("msgs[1] should be errorMsg, got %T", msgs[1])
	}
	if _, ok := msgs[2].(toolCallMsg); !ok {
		t.Errorf("msgs[2] should be toolCallMsg, got %T", msgs[2])
	}
	if _, ok := msgs[3].(infoMsg); !ok {
		t.Errorf("msgs[3] should be infoMsg (debug converts to info), got %T", msgs[3])
	}
	if _, ok := msgs[4].(rawOutputMsg); !ok {
		t.Errorf("msgs[4] should be rawOutputMsg, got %T", msgs[4])
	}
}

func TestTUIPrinter_VerboseAffectsToolCallAndDebug(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		verbose        bool
		callFunc       func(p *tuiPrinter)
		expectBuffered bool
	}{
		{
			name:    "Debug buffered when verbose",
			verbose: true,
			callFunc: func(p *tuiPrinter) {
				p.Debug("debug message")
			},
			expectBuffered: true,
		},
		{
			name:    "Debug not buffered when not verbose",
			verbose: false,
			callFunc: func(p *tuiPrinter) {
				p.Debug("debug message")
			},
			expectBuffered: false, // Not buffered when verbose=false
		},
		{
			name:    "ToolCall buffered when verbose",
			verbose: true,
			callFunc: func(p *tuiPrinter) {
				p.ToolCall("🔧", "tool call")
			},
			expectBuffered: true,
		},
		{
			name:    "ToolCall not buffered when not verbose",
			verbose: false,
			callFunc: func(p *tuiPrinter) {
				p.ToolCall("🔧", "tool call")
			},
			expectBuffered: false, // Not buffered when verbose=false
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			t.Parallel()

			p := NewTUIPrinter(nil, nil, tt.verbose)
			tt.callFunc(p)

			p.mu.Lock()
			defer p.mu.Unlock()

			hasBuffer := len(p.buffer) > 0
			if hasBuffer != tt.expectBuffered {
				t.Errorf("buffered = %v, want %v", hasBuffer, tt.expectBuffered)
			}
		})
	}
}

func TestTUIPrinter_PrintRawData(t *testing.T) {
	t.Parallel()

	p := NewTUIPrinter(nil, nil, false)
	rawData := "line1\nline2\nline3"
	p.PrintRaw(rawData)

	p.mu.Lock()
	defer p.mu.Unlock()

	if len(p.buffer) != 1 {
		t.Fatalf("expected 1 buffered message, got %d", len(p.buffer))
	}

	msg := p.buffer[0]
	if msg.msgType != bufPrintRaw {
		t.Errorf("message type = %v, want %v", msg.msgType, bufPrintRaw)
	}
	if msg.data != rawData {
		t.Errorf("data = %q, want %q", msg.data, rawData)
	}
}

func TestTUIPrinter_ToolCallBuffering(t *testing.T) {
	t.Parallel()

	p := NewTUIPrinter(nil, nil, true)
	p.ToolCall("🔍", "search query", "q", "test")

	p.mu.Lock()
	defer p.mu.Unlock()

	if len(p.buffer) != 1 {
		t.Fatalf("expected 1 buffered message, got %d", len(p.buffer))
	}

	msg := p.buffer[0]
	if msg.msgType != bufToolCall {
		t.Errorf("msgType = %v, want %v", msg.msgType, bufToolCall)
	}
	if msg.message != "search query" {
		t.Errorf("message = %q, want %q", msg.message, "search query")
	}
}

func TestAppendBuffer_Eviction(t *testing.T) {
	t.Parallel()

	p := NewTUIPrinter(nil, nil, false)

	// Fill buffer to capacity
	for range maxBufferSize {
		p.mu.Lock()
		p.appendBuffer(bufferedMessage{msgType: bufInfo, message: "msg"})
		p.mu.Unlock()
	}

	p.mu.Lock()
	initialLen := len(p.buffer)
	p.mu.Unlock()

	if initialLen != maxBufferSize {
		t.Fatalf("expected buffer to be full (%d), got %d", maxBufferSize, initialLen)
	}

	// Add one more - should evict oldest
	p.mu.Lock()
	p.appendBuffer(bufferedMessage{msgType: bufInfo, message: "newest"})
	p.mu.Unlock()

	p.mu.Lock()
	defer p.mu.Unlock()

	if len(p.buffer) != maxBufferSize {
		t.Errorf("buffer length should remain at %d, got %d", maxBufferSize, len(p.buffer))
	}

	// Last message should be the newest
	lastMsg := p.buffer[len(p.buffer)-1]
	if lastMsg.message != "newest" {
		t.Errorf("last message = %q, want %q", lastMsg.message, "newest")
	}
}

func TestTUIPrinter_AskFallsBackToNil(t *testing.T) {
	t.Parallel()

	// Ask with nil program and nil fallback should return empty string
	p := NewTUIPrinter(nil, nil, false)
	result := p.Ask("question?")
	if result != "" {
		t.Errorf("Ask() = %q, want empty string", result)
	}
}

func TestTUIPrinter_NoOps(t *testing.T) {
	t.Parallel()

	// ToolEmptyLine and EmptyLine should not panic
	p := NewTUIPrinter(nil, nil, false)
	p.ToolEmptyLine()
	p.EmptyLine()
}

func TestTUIPrinter_SetActivityBeforeProgram(t *testing.T) {
	t.Parallel()

	p := NewTUIPrinter(nil, nil, false)

	// SetActivity should not panic when program is nil
	p.SetActivity("agent1")
	p.SetActivity("agent2")

	p.mu.Lock()
	if len(p.activity) != 2 {
		t.Errorf("activity stack length = %d, want 2", len(p.activity))
	}
	p.mu.Unlock()

	// Pop one
	p.SetActivity("")

	p.mu.Lock()
	if len(p.activity) != 1 {
		t.Errorf("activity stack length = %d, want 1", len(p.activity))
	}
	p.mu.Unlock()
}

func TestTUIPrinter_PrintBuffering(t *testing.T) {
	t.Parallel()

	p := NewTUIPrinter(nil, nil, false)
	p.Print("📝", "test print message", "key", "value")

	p.mu.Lock()
	defer p.mu.Unlock()

	if len(p.buffer) != 1 {
		t.Fatalf("expected 1 buffered message, got %d", len(p.buffer))
	}

	msg := p.buffer[0]
	if msg.msgType != bufInfo {
		t.Errorf("msgType = %v, want %v (Print uses sendInfo)", msg.msgType, bufInfo)
	}
	if msg.message != "test print message" {
		t.Errorf("message = %q, want %q", msg.message, "test print message")
	}
}

func TestTUIPrinter_ConcurrentBuffering(t *testing.T) {
	t.Parallel()

	p := NewTUIPrinter(nil, nil, true)

	const numGoroutines = 100
	var wg sync.WaitGroup
	wg.Add(numGoroutines)

	// Launch 100 goroutines that concurrently buffer messages
	for i := range numGoroutines {
		go func(id int) {
			defer wg.Done()
			p.Info(fmt.Sprintf("message from goroutine %d", id))
		}(i)
	}

	wg.Wait()

	p.mu.Lock()
	defer p.mu.Unlock()

	// All messages should be buffered (no race conditions)
	if len(p.buffer) != numGoroutines {
		t.Errorf("buffer length = %d, want %d", len(p.buffer), numGoroutines)
	}
}

func TestTUIPrinter_SetProgramDoesNotClearBuffer(t *testing.T) {
	t.Parallel()

	p := NewTUIPrinter(nil, nil, false)

	// Buffer some messages
	p.Info("first batch")

	// Call setProgram with nil (should NOT clear buffer anymore)
	p.setProgram(nil)

	p.mu.Lock()
	if len(p.buffer) != 1 {
		t.Errorf("buffer should still have 1 message after setProgram(nil), got %d", len(p.buffer))
	}
	p.mu.Unlock()

	// Buffer more messages
	p.Info("second batch")

	// Call setProgram with nil again
	p.setProgram(nil)

	p.mu.Lock()
	defer p.mu.Unlock()

	// Buffer should still have both messages
	if len(p.buffer) != 2 {
		t.Errorf("buffer should have 2 messages after setProgram(nil), got %d", len(p.buffer))
	}
}

func TestTUIPrinter_DrainBufferClearsBuffer(t *testing.T) {
	t.Parallel()

	p := NewTUIPrinter(nil, nil, false)

	// Buffer some messages
	p.Info("first")
	p.Error("second")

	// Drain should clear the buffer
	msgs := p.drainBuffer()
	if len(msgs) != 2 {
		t.Errorf("expected 2 messages from drainBuffer, got %d", len(msgs))
	}

	p.mu.Lock()
	if len(p.buffer) != 0 {
		t.Errorf("buffer should be empty after drainBuffer, got %d", len(p.buffer))
	}
	p.mu.Unlock()

	// Second drain should return nil
	msgs2 := p.drainBuffer()
	if msgs2 != nil {
		t.Errorf("second drainBuffer should return nil, got %v", msgs2)
	}
}

func TestTUIPrinter_SetFlowProgress(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		done  int
		total int
	}{
		{
			name:  "progress 0 of 3",
			done:  0,
			total: 3,
		},
		{
			name:  "progress 2 of 5",
			done:  2,
			total: 5,
		},
		{
			name:  "progress 7 of 7 (complete)",
			done:  7,
			total: 7,
		},
		{
			name:  "zero total (non-flow context)",
			done:  0,
			total: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			t.Parallel()

			// SetFlowProgress should not panic when program is nil
			p := NewTUIPrinter(nil, nil, false)
			p.SetFlowProgress(tt.done, tt.total)
		})
	}
}
