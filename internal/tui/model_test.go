package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestFindLastStreamingTextBlock(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		blocks    []block
		wantIdx   int
		wantBlock bool
	}{
		{
			name:      "empty blocks",
			blocks:    []block{},
			wantIdx:   -1,
			wantBlock: false,
		},
		{
			name: "no streaming text blocks",
			blocks: []block{
				userBlock{text: "user"},
				textBlock{text: "text"},
			},
			wantIdx:   -1,
			wantBlock: false,
		},
		{
			name: "single streaming text block at end",
			blocks: []block{
				userBlock{text: "user"},
				&streamingTextBlock{text: "streaming", streaming: true},
			},
			wantIdx:   1,
			wantBlock: true,
		},
		{
			name: "streaming text block before userBlock boundary - not found",
			blocks: []block{
				&streamingTextBlock{text: "streaming", streaming: true},
				userBlock{text: "user"},
			},
			wantIdx:   -1,
			wantBlock: false,
		},
		{
			name: "multiple streaming text blocks - returns last",
			blocks: []block{
				&streamingTextBlock{text: "first", streaming: true},
				userBlock{text: "user"},
				&streamingTextBlock{text: "second", streaming: true},
			},
			wantIdx:   2,
			wantBlock: true,
		},
		{
			name: "streaming text block after reasoning",
			blocks: []block{
				&streamingReasoningBlock{text: "reasoning", streaming: true},
				&streamingTextBlock{text: "text", streaming: true},
			},
			wantIdx:   1,
			wantBlock: true,
		},
		{
			name: "streaming text block before reasoning",
			blocks: []block{
				&streamingTextBlock{text: "text", streaming: true},
				&streamingReasoningBlock{text: "reasoning", streaming: true},
			},
			wantIdx:   0,
			wantBlock: true,
		},
		{
			name: "finds block after finalized blocks",
			blocks: []block{
				&streamingTextBlock{text: "old", streaming: false}, // finalized
				userBlock{text: "user"},
				&streamingTextBlock{text: "current", streaming: true},
			},
			wantIdx:   2,
			wantBlock: true,
		},
		{
			name: "stops at userBlock boundary",
			blocks: []block{
				&streamingTextBlock{text: "old answer", streaming: false},
				userBlock{text: "new question"},
				&streamingReasoningBlock{text: "thinking", streaming: true},
			},
			wantIdx:   -1,
			wantBlock: false,
		},
		{
			name: "stops at shellCommandBlock boundary",
			blocks: []block{
				&streamingTextBlock{text: "old answer", streaming: false},
				shellCommandBlock{text: "ls -la"},
				&streamingReasoningBlock{text: "thinking", streaming: true},
			},
			wantIdx:   -1,
			wantBlock: false,
		},
		{
			name: "stops at slashCommandBlock boundary",
			blocks: []block{
				&streamingTextBlock{text: "old answer", streaming: false},
				slashCommandBlock{text: "/help"},
				&streamingReasoningBlock{text: "thinking", streaming: true},
			},
			wantIdx:   -1,
			wantBlock: false,
		},
		{
			name: "stops at toolCallBlock boundary",
			blocks: []block{
				&streamingTextBlock{text: "old", streaming: true},
				toolCallBlock{message: "calling tool"},
				&streamingTextBlock{text: "new", streaming: true},
			},
			wantIdx:   2,
			wantBlock: true,
		},
		{
			name: "stops at resultSummaryBlock boundary",
			blocks: []block{
				&streamingTextBlock{text: "old", streaming: true},
				resultSummaryBlock{label: "Done"},
				&streamingTextBlock{text: "new", streaming: true},
			},
			wantIdx:   2,
			wantBlock: true,
		},
		{
			name: "skips finalized blocks (streaming=false)",
			blocks: []block{
				&streamingTextBlock{text: "finalized answer", streaming: false},
				&streamingReasoningBlock{text: "finalized reasoning", streaming: false},
			},
			wantIdx:   -1,
			wantBlock: false,
		},
		{
			name: "skips finalized text block but finds active reasoning",
			blocks: []block{
				&streamingTextBlock{text: "finalized", streaming: false},
				&streamingReasoningBlock{text: "active", streaming: true},
			},
			wantIdx:   -1,
			wantBlock: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			t.Parallel()

			m := &model{
				blocks:   tt.blocks,
				rendered: make([]string, len(tt.blocks)),
			}

			idx, block := m.findLastStreamingTextBlock()

			if idx != tt.wantIdx {
				t.Errorf("findLastStreamingTextBlock() index = %d, want %d", idx, tt.wantIdx)
			}

			if tt.wantBlock && block == nil {
				t.Error("findLastStreamingTextBlock() block = nil, want non-nil")
			}

			if !tt.wantBlock && block != nil {
				t.Errorf("findLastStreamingTextBlock() block = %v, want nil", block)
			}
		})
	}
}

func TestFindLastStreamingReasoningBlock(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		blocks    []block
		wantIdx   int
		wantBlock bool
	}{
		{
			name:      "empty blocks",
			blocks:    []block{},
			wantIdx:   -1,
			wantBlock: false,
		},
		{
			name: "no streaming reasoning blocks",
			blocks: []block{
				userBlock{text: "user"},
				textBlock{text: "text"},
			},
			wantIdx:   -1,
			wantBlock: false,
		},
		{
			name: "single streaming reasoning block at end",
			blocks: []block{
				userBlock{text: "user"},
				&streamingReasoningBlock{text: "reasoning", streaming: true},
			},
			wantIdx:   1,
			wantBlock: true,
		},
		{
			name: "streaming reasoning block before userBlock boundary - not found",
			blocks: []block{
				&streamingReasoningBlock{text: "reasoning", streaming: true},
				userBlock{text: "user"},
			},
			wantIdx:   -1,
			wantBlock: false,
		},
		{
			name: "multiple streaming reasoning blocks - returns last",
			blocks: []block{
				&streamingReasoningBlock{text: "first", streaming: true},
				userBlock{text: "user"},
				&streamingReasoningBlock{text: "second", streaming: true},
			},
			wantIdx:   2,
			wantBlock: true,
		},
		{
			name: "streaming reasoning block after text",
			blocks: []block{
				&streamingTextBlock{text: "text", streaming: true},
				&streamingReasoningBlock{text: "reasoning", streaming: true},
			},
			wantIdx:   1,
			wantBlock: true,
		},
		{
			name: "streaming reasoning block before text",
			blocks: []block{
				&streamingReasoningBlock{text: "reasoning", streaming: true},
				&streamingTextBlock{text: "text", streaming: true},
			},
			wantIdx:   0,
			wantBlock: true,
		},
		{
			name: "stops at userBlock boundary",
			blocks: []block{
				&streamingReasoningBlock{text: "old reasoning", streaming: false},
				userBlock{text: "new question"},
				&streamingTextBlock{text: "new answer", streaming: true},
			},
			wantIdx:   -1,
			wantBlock: false,
		},
		{
			name: "stops at shellCommandBlock boundary",
			blocks: []block{
				&streamingReasoningBlock{text: "old reasoning", streaming: false},
				shellCommandBlock{text: "ls -la"},
				&streamingTextBlock{text: "new answer", streaming: true},
			},
			wantIdx:   -1,
			wantBlock: false,
		},
		{
			name: "stops at slashCommandBlock boundary",
			blocks: []block{
				&streamingReasoningBlock{text: "old reasoning", streaming: false},
				slashCommandBlock{text: "/help"},
				&streamingTextBlock{text: "new answer", streaming: true},
			},
			wantIdx:   -1,
			wantBlock: false,
		},
		{
			name: "stops at toolCallBlock boundary",
			blocks: []block{
				&streamingReasoningBlock{text: "old", streaming: true},
				toolCallBlock{message: "calling tool"},
				&streamingReasoningBlock{text: "new", streaming: true},
			},
			wantIdx:   2,
			wantBlock: true,
		},
		{
			name: "stops at resultSummaryBlock boundary",
			blocks: []block{
				&streamingReasoningBlock{text: "old", streaming: true},
				resultSummaryBlock{label: "Done"},
				&streamingReasoningBlock{text: "new", streaming: true},
			},
			wantIdx:   2,
			wantBlock: true,
		},
		{
			name: "skips finalized blocks (streaming=false)",
			blocks: []block{
				&streamingReasoningBlock{text: "finalized reasoning", streaming: false},
				&streamingTextBlock{text: "finalized text", streaming: false},
			},
			wantIdx:   -1,
			wantBlock: false,
		},
		{
			name: "skips finalized reasoning block but finds active text",
			blocks: []block{
				&streamingReasoningBlock{text: "finalized", streaming: false},
				&streamingTextBlock{text: "active", streaming: true},
			},
			wantIdx:   -1,
			wantBlock: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			t.Parallel()

			m := &model{
				blocks:   tt.blocks,
				rendered: make([]string, len(tt.blocks)),
			}

			idx, block := m.findLastStreamingReasoningBlock()

			if idx != tt.wantIdx {
				t.Errorf("findLastStreamingReasoningBlock() index = %d, want %d", idx, tt.wantIdx)
			}

			if tt.wantBlock && block == nil {
				t.Error("findLastStreamingReasoningBlock() block = nil, want non-nil")
			}

			if !tt.wantBlock && block != nil {
				t.Errorf("findLastStreamingReasoningBlock() block = %v, want nil", block)
			}
		})
	}
}

func TestStreamContentMsgMerging(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		initialBlocks  []block
		content        string
		wantBlockCount int
		wantText       string
	}{
		{
			name:           "create new text block when empty",
			initialBlocks:  []block{},
			content:        "hello",
			wantBlockCount: 1,
			wantText:       "hello",
		},
		{
			name: "append to existing text block",
			initialBlocks: []block{
				&streamingTextBlock{text: "hello", streaming: true},
			},
			content:        " world",
			wantBlockCount: 1,
			wantText:       "hello world",
		},
		{
			name: "merge text blocks when finalized reasoning is in between",
			initialBlocks: []block{
				&streamingTextBlock{text: "first", streaming: true},
				&streamingReasoningBlock{text: "reasoning", streaming: false},
			},
			content:        " second",
			wantBlockCount: 2,
			wantText:       "first second",
		},
		{
			name: "skip whitespace when no text block exists",
			initialBlocks: []block{
				&streamingReasoningBlock{text: "reasoning", streaming: true},
			},
			content:        "   ",
			wantBlockCount: 1,
			wantText:       "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			t.Parallel()

			m := &model{
				blocks:   tt.initialBlocks,
				rendered: make([]string, len(tt.initialBlocks)),
				width:    80,
			}

			// Simulate streamContentMsg handling (matching actual logic in model.go)
			if len(m.blocks) > 0 {
				if lastBlock, ok := m.blocks[len(m.blocks)-1].(*streamingReasoningBlock); ok {
					lastBlock.streaming = false
					if len(m.rendered) == len(m.blocks) {
						m.rendered[len(m.blocks)-1] = ""
					}
				}
			}

			if len(m.blocks) == 0 {
				// Skip whitespace-only content when there's no existing text block
				if strings.TrimSpace(tt.content) != "" {
					m.blocks = append(m.blocks, &streamingTextBlock{text: tt.content, streaming: true})
					m.rendered = append(m.rendered, "")
				}
			} else if idx, existing := m.findLastStreamingTextBlock(); existing != nil {
				// Append to the last streaming text block
				existing.text += tt.content
				if idx < len(m.rendered) {
					m.rendered[idx] = ""
				}
			} else {
				// Skip whitespace-only content when creating a new text block
				if strings.TrimSpace(tt.content) != "" {
					m.blocks = append(m.blocks, &streamingTextBlock{text: tt.content, streaming: true})
					m.rendered = append(m.rendered, "")
				}
			}

			if len(m.blocks) != tt.wantBlockCount {
				t.Errorf("block count = %d, want %d", len(m.blocks), tt.wantBlockCount)
			}

			if tt.wantText != "" {
				found := false
				for _, b := range m.blocks {
					if tb, ok := b.(*streamingTextBlock); ok {
						if tb.text == tt.wantText {
							found = true
							break
						}
					}
				}
				if !found {
					t.Errorf("expected text block with text %q not found", tt.wantText)
				}
			}
		})
	}
}

func TestStreamReasoningMsgMerging(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		initialBlocks  []block
		content        string
		wantBlockCount int
		wantText       string
	}{
		{
			name:           "create new reasoning block when empty",
			initialBlocks:  []block{},
			content:        "thinking",
			wantBlockCount: 1,
			wantText:       "thinking",
		},
		{
			name: "append to existing reasoning block",
			initialBlocks: []block{
				&streamingReasoningBlock{text: "thinking", streaming: true},
			},
			content:        " more",
			wantBlockCount: 1,
			wantText:       "thinking more",
		},
		{
			name: "merge reasoning blocks when finalized text is in between",
			initialBlocks: []block{
				&streamingReasoningBlock{text: "first", streaming: true},
				&streamingTextBlock{text: "text", streaming: false},
			},
			content:        " second",
			wantBlockCount: 2,
			wantText:       "first second",
		},
		{
			name: "skip whitespace content",
			initialBlocks: []block{
				&streamingTextBlock{text: "text", streaming: true},
			},
			content:        "   ",
			wantBlockCount: 1,
			wantText:       "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			t.Parallel()

			m := &model{
				blocks:   tt.initialBlocks,
				rendered: make([]string, len(tt.initialBlocks)),
				width:    80,
			}

			// Simulate streamReasoningMsg handling
			if len(m.blocks) > 0 {
				if lastBlock, ok := m.blocks[len(m.blocks)-1].(*streamingTextBlock); ok {
					lastBlock.streaming = false
					if len(m.rendered) == len(m.blocks) {
						m.rendered[len(m.blocks)-1] = ""
					}
				}
			}

			// Only process non-whitespace content (matching actual logic)
			if strings.TrimSpace(tt.content) != "" {
				if len(m.blocks) == 0 {
					m.blocks = append(m.blocks, &streamingReasoningBlock{text: tt.content, streaming: true})
					m.rendered = append(m.rendered, "")
				} else if idx, existing := m.findLastStreamingReasoningBlock(); existing != nil {
					existing.text += tt.content
					if idx < len(m.rendered) {
						m.rendered[idx] = ""
					}
				} else {
					m.blocks = append(m.blocks, &streamingReasoningBlock{text: tt.content, streaming: true})
					m.rendered = append(m.rendered, "")
				}
			}

			if len(m.blocks) != tt.wantBlockCount {
				t.Errorf("block count = %d, want %d", len(m.blocks), tt.wantBlockCount)
			}

			if tt.wantText != "" {
				found := false
				for _, b := range m.blocks {
					if rb, ok := b.(*streamingReasoningBlock); ok {
						if rb.text == tt.wantText {
							found = true
							break
						}
					}
				}
				if !found {
					t.Errorf("expected reasoning block with text %q not found", tt.wantText)
				}
			}
		})
	}
}

func TestAlternatingChunksMerging(t *testing.T) {
	t.Parallel()

	// Test the scenario: reasoning -> content -> reasoning -> content
	// With the boundary fix, finalized blocks stop the search, so alternating
	// chunks create separate blocks (no merging across finalized blocks).
	m := &model{
		blocks:   []block{},
		rendered: []string{},
		width:    80,
	}

	// 1. First reasoning chunk
	m.blocks = append(m.blocks, &streamingReasoningBlock{text: "reasoning1", streaming: true})
	m.rendered = append(m.rendered, "")

	// 2. First content chunk - should finalize reasoning and create text block
	if lastBlock, ok := m.blocks[len(m.blocks)-1].(*streamingReasoningBlock); ok {
		lastBlock.streaming = false
	}
	m.blocks = append(m.blocks, &streamingTextBlock{text: "content1", streaming: true})
	m.rendered = append(m.rendered, "")

	// 3. Second reasoning chunk - should finalize text and create new reasoning block
	// (search stops at finalized text block boundary)
	if lastBlock, ok := m.blocks[len(m.blocks)-1].(*streamingTextBlock); ok {
		lastBlock.streaming = false
	}
	if idx, existing := m.findLastStreamingReasoningBlock(); existing != nil {
		existing.text += " reasoning2"
		if idx < len(m.rendered) {
			m.rendered[idx] = ""
		}
	} else {
		m.blocks = append(m.blocks, &streamingReasoningBlock{text: "reasoning2", streaming: true})
		m.rendered = append(m.rendered, "")
	}

	// 4. Second content chunk - should finalize reasoning and create new text block
	// (search stops at finalized reasoning block boundary)
	if lastBlock, ok := m.blocks[len(m.blocks)-1].(*streamingReasoningBlock); ok {
		lastBlock.streaming = false
	}
	if idx, existing := m.findLastStreamingTextBlock(); existing != nil {
		existing.text += " content2"
		if idx < len(m.rendered) {
			m.rendered[idx] = ""
		}
	} else {
		m.blocks = append(m.blocks, &streamingTextBlock{text: "content2", streaming: true})
		m.rendered = append(m.rendered, "")
	}

	// Verify results: 4 separate blocks (no merging across finalized blocks)
	if len(m.blocks) != 4 {
		t.Errorf("expected 4 blocks after alternating chunks, got %d", len(m.blocks))
	}

	// Check first reasoning block
	reasoningBlock1, ok := m.blocks[0].(*streamingReasoningBlock)
	if !ok {
		t.Fatal("expected first block to be streamingReasoningBlock")
	}
	if reasoningBlock1.text != "reasoning1" {
		t.Errorf("first reasoning block text = %q, want %q", reasoningBlock1.text, "reasoning1")
	}
	if reasoningBlock1.streaming {
		t.Error("first reasoning block should not be streaming")
	}

	// Check first text block
	textBlock1, ok := m.blocks[1].(*streamingTextBlock)
	if !ok {
		t.Fatal("expected second block to be streamingTextBlock")
	}
	if textBlock1.text != "content1" {
		t.Errorf("first text block text = %q, want %q", textBlock1.text, "content1")
	}
	if textBlock1.streaming {
		t.Error("first text block should not be streaming")
	}

	// Check second reasoning block
	reasoningBlock2, ok := m.blocks[2].(*streamingReasoningBlock)
	if !ok {
		t.Fatal("expected third block to be streamingReasoningBlock")
	}
	if reasoningBlock2.text != "reasoning2" {
		t.Errorf("second reasoning block text = %q, want %q", reasoningBlock2.text, "reasoning2")
	}
	if reasoningBlock2.streaming {
		t.Error("second reasoning block should not be streaming")
	}

	// Check second text block
	textBlock2, ok := m.blocks[3].(*streamingTextBlock)
	if !ok {
		t.Fatal("expected fourth block to be streamingTextBlock")
	}
	if textBlock2.text != "content2" {
		t.Errorf("second text block text = %q, want %q", textBlock2.text, "content2")
	}
	// Note: the last block remains streaming=true because it's the active block
	// that hasn't been finalized yet (no subsequent message triggered finalization)
	if !textBlock2.streaming {
		t.Error("second text block should still be streaming (active block)")
	}
}

// TestStreamingBlockMerging_Integration tests the actual Update() method with streaming messages.
// This verifies that blocks are created correctly when alternating between reasoning and content.
// With the boundary fix, alternating chunks create separate blocks (no merging across finalized blocks).
func TestStreamingBlockMerging_Integration(t *testing.T) {
	t.Parallel()

	m := &model{
		blocks:   []block{},
		rendered: []string{},
		width:    80,
	}

	// Simulate: reasoning -> content -> reasoning -> content
	msgs := []tea.Msg{
		streamReasoningMsg{content: "thinking1"},
		streamContentMsg{content: "answer1"},
		streamReasoningMsg{content: "thinking2"},
		streamContentMsg{content: "answer2"},
	}

	for _, msg := range msgs {
		updated, _ := m.Update(msg)
		m = updated.(*model)
	}

	// Verify: should have 4 blocks (alternating reasoning + text), not 2
	if len(m.blocks) != 4 {
		t.Errorf("expected 4 blocks after alternating chunks, got %d", len(m.blocks))
	}

	// Verify first reasoning block
	reasoning1, ok := m.blocks[0].(*streamingReasoningBlock)
	if !ok {
		t.Fatal("expected first block to be streamingReasoningBlock")
	}
	if reasoning1.text != "thinking1" {
		t.Errorf("first reasoning text = %q, want %q", reasoning1.text, "thinking1")
	}

	// Verify first text block
	text1, ok := m.blocks[1].(*streamingTextBlock)
	if !ok {
		t.Fatal("expected second block to be streamingTextBlock")
	}
	if text1.text != "answer1" {
		t.Errorf("first text = %q, want %q", text1.text, "answer1")
	}

	// Verify second reasoning block
	reasoning2, ok := m.blocks[2].(*streamingReasoningBlock)
	if !ok {
		t.Fatal("expected third block to be streamingReasoningBlock")
	}
	if reasoning2.text != "thinking2" {
		t.Errorf("second reasoning text = %q, want %q", reasoning2.text, "thinking2")
	}

	// Verify second text block
	text2, ok := m.blocks[3].(*streamingTextBlock)
	if !ok {
		t.Fatal("expected fourth block to be streamingTextBlock")
	}
	if text2.text != "answer2" {
		t.Errorf("second text = %q, want %q", text2.text, "answer2")
	}
}

// TestStreamContentDoesNotAppendToStaleBlock verifies that streamed chunks
// arriving after tool output / subagent activity never mutate an older answer
// block that is no longer the active response segment (agent -> subagent case).
func TestStreamContentDoesNotAppendToStaleBlock(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		middle []tea.Msg
	}{
		{
			name: "tool call block between chunks",
			middle: []tea.Msg{
				toolCallMsg{message: "agent", params: []any{"agent", "explorer"}},
			},
		},
		{
			name: "raw output (subagent prompt) between chunks",
			middle: []tea.Msg{
				rawOutputMsg{data: "subagent prompt"},
			},
		},
		{
			name: "notice (info) between chunks",
			middle: []tea.Msg{
				infoMsg{message: "run subagent explorer"},
			},
		},
		{
			name: "stream output block between chunks",
			middle: []tea.Msg{
				streamOutputMsg{label: "exec", data: "line1"},
			},
		},
		{
			name: "complete then new chunk (nested agent completion)",
			middle: []tea.Msg{
				streamCompleteMsg{},
			},
		},
		{
			name: "tool call notification finalizes stale block",
			middle: []tea.Msg{
				streamToolCallMsg{},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := &model{
				blocks:   []block{},
				rendered: []string{},
				width:    80,
			}

			// Old answer block still marked as streaming.
			updated, _ := m.Update(streamContentMsg{content: "old answer"})
			m = updated.(*model)

			for _, msg := range tt.middle {
				updated, _ := m.Update(msg)
				m = updated.(*model)
			}

			// New chunk (e.g. from subagent or next iteration).
			updated, _ = m.Update(streamContentMsg{content: "new answer"})
			m = updated.(*model)

			// The old block must remain untouched.
			old, ok := m.blocks[0].(*streamingTextBlock)
			if !ok {
				t.Fatal("expected first block to be streamingTextBlock")
			}
			if old.text != "old answer" {
				t.Errorf("old block text = %q, want %q (stale block was mutated)", old.text, "old answer")
			}
			if old.streaming {
				t.Error("old block should be finalized")
			}

			// The new chunk must land in a fresh streaming block at the end.
			last, ok := m.blocks[len(m.blocks)-1].(*streamingTextBlock)
			if !ok {
				t.Fatalf("expected last block to be streamingTextBlock, got %T", m.blocks[len(m.blocks)-1])
			}
			if last == old {
				t.Fatal("new chunk was appended to the stale block")
			}
			if last.text != "new answer" {
				t.Errorf("new block text = %q, want %q", last.text, "new answer")
			}
			if !last.streaming {
				t.Error("new block should be streaming")
			}
		})
	}
}

// TestStreamReasoningDoesNotAppendToStaleBlock verifies the same protection
// for reasoning blocks.
func TestStreamReasoningDoesNotAppendToStaleBlock(t *testing.T) {
	t.Parallel()

	m := &model{
		blocks:   []block{},
		rendered: []string{},
		width:    80,
	}

	updated, _ := m.Update(streamReasoningMsg{content: "old thinking"})
	m = updated.(*model)

	updated, _ = m.Update(toolCallMsg{message: "exec"})
	m = updated.(*model)

	updated, _ = m.Update(streamReasoningMsg{content: "new thinking"})
	m = updated.(*model)

	old, ok := m.blocks[0].(*streamingReasoningBlock)
	if !ok {
		t.Fatal("expected first block to be streamingReasoningBlock")
	}
	if old.text != "old thinking" {
		t.Errorf("old reasoning text = %q, want %q", old.text, "old thinking")
	}
	if old.streaming {
		t.Error("old reasoning block should be finalized")
	}

	last, ok := m.blocks[len(m.blocks)-1].(*streamingReasoningBlock)
	if !ok {
		t.Fatalf("expected last block to be streamingReasoningBlock, got %T", m.blocks[len(m.blocks)-1])
	}
	if last == old || last.text != "new thinking" {
		t.Errorf("new reasoning chunk landed in wrong block: %q", last.text)
	}
}
