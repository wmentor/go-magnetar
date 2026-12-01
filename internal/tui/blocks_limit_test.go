package tui

import (
	"testing"
)

func TestBlocksLimit(t *testing.T) {
	t.Parallel()

	// Create a minimal model for testing
	m := &model{
		blocks:   make([]block, 0),
		rendered: make([]string, 0),
		width:    80,
	}

	// Add blocks directly without calling appendBlock (to avoid refreshViewport overhead)
	m.blocks = make([]block, maxBlocks)
	for i := range maxBlocks {
		m.blocks[i] = userBlock{text: "test"}
	}

	if len(m.blocks) != maxBlocks {
		t.Errorf("Expected %d blocks, got %d", maxBlocks, len(m.blocks))
	}

	// Add one more block - should trigger cleanup
	m.appendBlock(userBlock{text: "new block"})

	// Should still have maxBlocks blocks
	if len(m.blocks) != maxBlocks {
		t.Errorf("Expected %d blocks after limit, got %d", maxBlocks, len(m.blocks))
	}

	// The last block should be the new one
	lastBlock, ok := m.blocks[len(m.blocks)-1].(userBlock)
	if !ok {
		t.Error("Last block should be userBlock")
	}
	if lastBlock.text != "new block" {
		t.Errorf("Expected last block text to be 'new block', got '%s'", lastBlock.text)
	}

	// The first block should be the second original block (first was removed)
	firstBlock, ok := m.blocks[0].(userBlock)
	if !ok {
		t.Error("First block should be userBlock")
	}
	if firstBlock.text != "test" {
		t.Errorf("Expected first block text to be 'test', got '%s'", firstBlock.text)
	}
}

func TestBlocksLimitWithRendered(t *testing.T) {
	t.Parallel()

	// Create a minimal model for testing
	m := &model{
		blocks:        make([]block, 0),
		rendered:      make([]string, 0),
		renderedWidth: 80,
		width:         80,
	}

	// Add blocks directly without calling appendBlock (to avoid refreshViewport overhead)
	m.blocks = make([]block, maxBlocks)
	for i := range maxBlocks {
		m.blocks[i] = userBlock{text: "test"}
	}

	// Manually add some rendered entries to simulate rendering
	m.rendered = make([]string, maxBlocks)
	for i := range maxBlocks {
		m.rendered[i] = "rendered"
	}

	// Add one more block - should trigger cleanup
	m.appendBlock(userBlock{text: "new block"})

	// Both blocks and rendered should be trimmed
	if len(m.blocks) != maxBlocks {
		t.Errorf("Expected %d blocks after limit, got %d", maxBlocks, len(m.blocks))
	}

	if len(m.rendered) != maxBlocks {
		t.Errorf("Expected %d rendered entries after limit, got %d", maxBlocks, len(m.rendered))
	}
}
