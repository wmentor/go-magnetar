package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/textarea"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

// testHub implements plugin.Hub for testing.
type testHub struct {
	commands []plugin.ChatCommand
}

func (h *testHub) RegisterChatCommand(cmd plugin.ChatCommand) {
	h.commands = append(h.commands, cmd)
}
func (h *testHub) RegisterPreprocessor(plugin.PreprocessorFunc) {}
func (h *testHub) Go(func(ctx context.Context))                 {}
func (h *testHub) Stop()                                        {}

func TestAcceptPicker_SingleMatch(t *testing.T) {
	t.Parallel()

	ta := textarea.New()
	ta.SetValue("/h")

	m := &model{
		input: ta,
	}

	// Simulate typing "/h" with only one match
	m.picker = commandPicker{
		visible: true,
		matches: []slashCommand{
			{cmd: "/help", desc: "Show help"},
		},
		selected: 0,
	}

	// Should accept directly since there's only one match
	accepted := m.acceptPicker()
	if !accepted {
		t.Error("acceptPicker should return true for single match")
	}

	currentValue := strings.TrimSpace(m.input.Value())
	if currentValue != "/help" {
		t.Errorf("Expected input to be '/help', got '%s'", currentValue)
	}
}

func TestAcceptPicker_AlreadyComplete(t *testing.T) {
	t.Parallel()

	ta := textarea.New()
	ta.SetValue("/help")

	m := &model{
		input: ta,
	}

	// Simulate already having the complete command
	m.picker = commandPicker{
		visible: true,
		matches: []slashCommand{
			{cmd: "/help", desc: "Show help"},
		},
		selected: 0,
	}

	// Should return false when command is already complete
	accepted := m.acceptPicker()
	if accepted {
		t.Error("acceptPicker should return false when command is already complete")
	}
}

func TestAcceptPicker_NoMatches(t *testing.T) {
	t.Parallel()

	ta := textarea.New()
	ta.SetValue("/xyz")

	m := &model{
		input: ta,
	}

	m.picker = commandPicker{
		visible: false,
		matches: nil,
	}

	accepted := m.acceptPicker()
	if accepted {
		t.Error("acceptPicker should return false when no matches")
	}
}

func TestAcceptPicker_MultipleMatchesExpandPrefix(t *testing.T) {
	t.Parallel()

	ta := textarea.New()
	ta.SetValue("/f")

	m := &model{
		input: ta,
	}

	// Two commands with common prefix "/fl"
	m.picker = commandPicker{
		visible: true,
		matches: []slashCommand{
			{cmd: "/flow", desc: "Execute workflow"},
			{cmd: "/flush", desc: "Flush cache"},
		},
		selected: 0,
	}

	// Should expand to common prefix "/fl"
	accepted := m.acceptPicker()
	if !accepted {
		t.Error("acceptPicker should return true when expanding to common prefix")
	}

	currentValue := strings.TrimSpace(m.input.Value())
	if currentValue != "/fl" {
		t.Errorf("Expected input to be '/fl', got '%s'", currentValue)
	}

	// Picker should remain visible
	if !m.picker.visible {
		t.Error("Picker should remain visible after prefix expansion")
	}
}

func TestAcceptPicker_MultipleMatchesNoCommonPrefix(t *testing.T) {
	t.Parallel()

	ta := textarea.New()
	ta.SetValue("/f")

	m := &model{
		input: ta,
	}

	// Two commands with common prefix "/f" (same as current input)
	m.picker = commandPicker{
		visible: true,
		matches: []slashCommand{
			{cmd: "/flow", desc: "Execute workflow"},
			{cmd: "/fetch", desc: "Fetch URL"},
		},
		selected: 0,
	}

	// Should NOT accept automatically - let user choose
	accepted := m.acceptPicker()
	if accepted {
		t.Error("acceptPicker should return false when common prefix equals current input")
	}

	// Input should remain unchanged
	currentValue := strings.TrimSpace(m.input.Value())
	if currentValue != "/f" {
		t.Errorf("Expected input to remain '/f', got '%s'", currentValue)
	}

	// Picker should remain visible
	if !m.picker.visible {
		t.Error("Picker should remain visible for user selection")
	}
}

func TestAcceptPicker_MultipleMatchesAfterExpansion(t *testing.T) {
	t.Parallel()

	ta := textarea.New()
	ta.SetValue("/fl")

	m := &model{
		input: ta,
	}

	// After expanding to "/fl", still have multiple matches
	m.picker = commandPicker{
		visible: true,
		matches: []slashCommand{
			{cmd: "/flow", desc: "Execute workflow"},
			{cmd: "/flush", desc: "Flush cache"},
		},
		selected: 0,
	}

	// Should NOT accept - common prefix "/fl" equals current input
	accepted := m.acceptPicker()
	if accepted {
		t.Error("acceptPicker should return false when common prefix equals current input")
	}

	// Input should remain unchanged
	currentValue := strings.TrimSpace(m.input.Value())
	if currentValue != "/fl" {
		t.Errorf("Expected input to remain '/fl', got '%s'", currentValue)
	}
}
