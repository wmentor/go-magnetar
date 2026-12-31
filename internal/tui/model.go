package tui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/config"
	hstore "github.com/wmentor/go-magnetar/internal/history"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/shell"
	"github.com/wmentor/go-magnetar/internal/version"
)

// Agent is the interface the TUI needs from the chat agent.
type Agent interface {
	// Ask sends user input and returns the answer.
	Ask(ctx context.Context, state *plugin.State, input string) (string, error)
	// AskWithMessages injects pre-built messages into agent history and returns the answer.
	AskWithMessages(ctx context.Context, state *plugin.State, messages []openai.ChatCompletionMessage) (string, error)
	// HandleCommand processes a slash command.
	HandleCommand(ctx context.Context, line string, commands []plugin.ChatCommand, state *plugin.State) (*plugin.ChatCommandResponse, error)
	// FormatTokenUsage returns a human-readable string with token usage info (e.g., "52.5K (25%)").
	FormatTokenUsage() string
	// FormatTotalGeneratedTokens returns a human-readable string of total generated tokens (e.g., "15.2K", "3.2M").
	FormatTotalGeneratedTokens() string
}

// maxBlocks is the maximum number of blocks to keep in memory.
// When this limit is reached, the oldest blocks are removed.
const maxBlocks = 10000

// Options configures the TUI.
type Options struct {
	Config    *config.Config
	State     *plugin.State
	Cwd       string
	Agent     Agent
	SkillName string
}

// model is the main bubbletea model for the TUI.
type model struct {
	cfg       *config.Config
	state     *plugin.State
	agent     Agent
	program   *tea.Program
	version   string
	cwd       string
	gitBranch string

	width, height int

	viewport         viewport.Model
	input            textarea.Model
	spin             spinner.Model
	picker           commandPicker
	completionPicker completionPicker
	history          *hstore.Storage
	pluginsPanel     *pluginsPanel

	// lastInputHeight tracks textarea height for layout updates.
	lastInputHeight int

	blocks []block
	md     *glamour.TermRenderer
	// mdWidth is the wrap width m.md was built for.
	mdWidth int
	// rendered caches each block's output, index-aligned with blocks.
	rendered      []string
	renderedWidth int

	busy      bool
	busySince time.Time
	spinning  bool

	// currentActivity tracks the name of the currently running agent/subagent
	currentActivity string

	// flowDone and flowTotal track task progress in flow execution
	flowDone  int
	flowTotal int

	// cancelMu protects cancelFunc from concurrent access
	cancelMu   sync.Mutex
	cancelFunc context.CancelFunc

	// Selection state for mouse text selection
	selecting bool
	selStart  struct{ x, y int }
	selEnd    struct{ x, y int }

	// Paste buffer for placeholder-based paste handling
	pasteBuffer []string // stores pasted text contents (index 0 = PASTE-1)
	pasteCount  int      // counter for current input session

	quitting bool

	// skillName is applied on first input if non-empty.
	skillName string

	// askState tracks pending user input requests
	askPending  bool
	askQuestion string
	askResult   chan string

	// initialMessages holds messages buffered during startup before the program was set.
	// These are sent via tea.Batch() in Init() to avoid deadlock.
	initialMessages []tea.Msg
}

// statusSpinner is the spinner animation used during busy states.
var statusSpinner = spinner.Spinner{
	Frames: []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"},
	FPS:    time.Second / 10,
}

const defaultPlaceholder = "Ask anything, run a shell command, or type /… ↩ send"

// transcriptProgressGapHeight reserves breathing room between scrollable
// output and the fixed status area below it.
const transcriptProgressGapHeight = 1

const minimumTranscriptHeight = 1

// Run starts the TUI. It returns when the user quits.
func Run(opts Options) error {
	// The TUI printer should already be set in opts.State.Printer by cmd.go
	// We just need to set the program so it can send messages

	m, err := newModel(opts)
	if err != nil {
		return err
	}

	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())

	// Set the program in the model for streaming support
	m.setProgram(p)

	// Set the program in the printer so it can send messages
	if tuiPrinter, ok := opts.State.Printer.(*tuiPrinter); ok {
		tuiPrinter.setProgram(p)
	}

	// Set the stream handler in state if streaming is enabled
	if opts.State.Stream {
		opts.State.StreamHandler = newTUIStreamHandler(p)
	}

	_, err = p.Run()
	return err
}

func newModel(opts Options) (*model, error) { //nolint:unparam // it's ok.
	// Detect dark/light background once before entering raw mode.
	styleName := "dark"
	if !hasDarkBackground() {
		styleName = "light"
	}

	md, err := glamour.NewTermRenderer(
		glamour.WithStandardStyle(styleName),
		glamour.WithWordWrap(0),
	)
	if err != nil {
		md = nil
	}

	ta := textarea.New()
	ta.Placeholder = defaultPlaceholder
	ta.Prompt = "› "
	ta.CharLimit = 0
	ta.SetHeight(1)
	ta.ShowLineNumbers = false
	ta.Focus()

	vp := viewport.New(80, 20)
	vp.Width = 80
	vp.Height = 20
	vp.Style = lipgloss.NewStyle().Padding(0).Margin(0)

	sp := spinner.New()
	sp.Spinner = statusSpinner
	sp.Style = lipgloss.NewStyle().Foreground(colDotThinking)

	absCWD := opts.Cwd
	if absCWD == "" {
		absCWD, _ = os.Getwd()
	}
	cwd := absCWD
	if home, err := os.UserHomeDir(); err == nil {
		if rel, err := filepath.Rel(home, cwd); err == nil && !strings.HasPrefix(rel, "..") {
			cwd = "~/" + rel
		}
	}

	gitBranch := detectGitBranch(absCWD)

	versionStr := version.GetVersion()

	modelTag := opts.Config.ProfileParamString("llm.model")

	// Initialize history storage
	home, _ := os.UserHomeDir()
	historyFile := filepath.Join(home, ".go-magnetar-history.json")
	history := hstore.New(historyFile, 200)

	// Get enabled MCP server names with connection status
	var mcpServers []mcpServerInfo
	if opts.State.MCPStorage != nil {
		// Build a set of failed server names for O(1) lookup
		failedSet := make(map[string]bool)
		if opts.State.MCPStatus != nil {
			for _, name := range opts.State.MCPStatus.FailedServers() {
				failedSet[name] = true
			}
		}

		enabledServers := opts.State.MCPStorage.Enabled()
		entries := make([]mcpServerInfo, 0, len(enabledServers))
		for _, mcp := range enabledServers {
			entries = append(entries, mcpServerInfo{
				name:      mcp.Name,
				connected: !failedSet[mcp.Name],
			})
		}
		// Sort by name for consistent display
		sort.Slice(entries, func(i, j int) bool {
			return entries[i].name < entries[j].name
		})
		mcpServers = entries
	}

	// Drain buffered messages from the TUI printer before the program starts.
	// This avoids deadlock because prog.Send() blocks until p.Run() is called.
	var initialMessages []tea.Msg
	if tuiPrinter, ok := opts.State.Printer.(*tuiPrinter); ok {
		initialMessages = tuiPrinter.drainBuffer()
	}

	m := &model{
		cfg:             opts.Config,
		state:           opts.State,
		agent:           opts.Agent,
		version:         versionStr,
		cwd:             cwd,
		gitBranch:       gitBranch,
		viewport:        vp,
		input:           ta,
		spin:            sp,
		picker:          commandPicker{},
		history:         history,
		md:              md,
		skillName:       opts.SkillName,
		pluginsPanel:    newPluginsPanel(opts.Config, mcpServers),
		initialMessages: initialMessages,
	}

	// Welcome banner.
	m.blocks = append(m.blocks, splashBlock{
		version:   versionStr,
		isStable:  version.IsStable(versionStr),
		model:     modelTag,
		cwd:       cwd,
		gitBranch: gitBranch,
	})

	return m, nil
}

// hasDarkBackground attempts to detect whether the terminal has a dark background.
func hasDarkBackground() bool { //nolint:unparam // it's ok.
	// Simple heuristic: check COLORFGBG or default to dark.
	colorfgbg := os.Getenv("COLORFGBG")
	if strings.Contains(colorfgbg, ";0") || strings.Contains(colorfgbg, ";1") || strings.Contains(colorfgbg, ";2") ||
		strings.Contains(colorfgbg, ";3") || strings.Contains(colorfgbg, ";4") {
		return true
	}
	// Default to dark.
	return true
}

// setProgram sets the tea.Program for streaming support.
func (m *model) setProgram(p *tea.Program) {
	m.program = p
}

// Init returns the initial command. If there are buffered startup messages,
// they are sent via tea.Batch() to avoid deadlock (prog.Send() blocks until
// p.Run() is called, but the buffer was drained before the program started).
func (m *model) Init() tea.Cmd {
	if len(m.initialMessages) == 0 {
		return nil
	}

	// Create commands that return each buffered message
	cmds := make([]tea.Cmd, 0, len(m.initialMessages))
	for _, msg := range m.initialMessages {
		capturedMsg := msg // Capture for closure
		cmds = append(cmds, func() tea.Msg {
			return capturedMsg
		})
	}

	// Clear initial messages after creating commands
	m.initialMessages = nil

	return tea.Batch(cmds...)
}

// sendResultMsg is sent when an agent turn completes.
type sendResultMsg struct {
	answer        string
	err           error
	isShellOutput bool
	clear         bool
	content       string                         // Content to send to the agent
	streamed      bool                           // Response was already streamed via StreamHandler
	raw           bool                           // Render as raw text (no markdown processing)
	language      string                         // Programming language for syntax highlighting
	messages      []openai.ChatCompletionMessage // Pre-built messages to inject
}

// Update handles messages.
func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	wasBusy := m.busy

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.layout()
		m.refreshViewport()

	case tea.KeyMsg:
		cmds = append(cmds, m.handleKey(msg)...)

	case tea.MouseMsg:
		cmds = append(cmds, m.handleMouse(msg)...)

	case sendResultMsg:
		// Refresh cwd and git branch after command execution
		m.refreshCwdAndBranch()

		elapsed := time.Since(m.busySince)
		m.busy = false
		m.currentActivity = ""
		if msg.clear {
			m.blocks = nil
			m.rendered = nil
			m.refreshViewport()
		}
		if msg.err != nil {
			m.appendBlock(errorBlock{err: msg.err})
		} else {
			m.handleSendResult(msg, elapsed)
		}
		m.layout()

		// If there are pre-built messages to inject, do it now
		if len(msg.messages) > 0 {
			if msg.content != "" {
				// Messages takes precedence; warn that Content is ignored
				m.appendBlock(noticeBlock{text: "Warning: command returned both Content and Messages; Messages takes precedence, Content is ignored"})
			}
			m.busy = true
			m.busySince = time.Now()
			m.spin.Style = lipgloss.NewStyle().Foreground(colDotThinking)
			return m, m.startSendWithMessages(msg.messages)
		}

		// If there's content to send to the agent, do it now
		if msg.content != "" {
			m.busy = true
			m.busySince = time.Now()
			m.spin.Style = lipgloss.NewStyle().Foreground(colDotThinking)
			return m, m.startSend(msg.content)
		}

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		if m.busy {
			cmds = append(cmds, cmd)
		} else {
			m.spinning = false
		}

	case toolCallMsg:
		// appendBlock finalizes active streaming blocks: a tool execution
		// starts a new segment, so subsequent streamed chunks (including
		// ones produced by a subagent) must start fresh blocks.
		m.appendBlock(&toolCallBlock{
			message: msg.message,
			params:  msg.params,
		})

	case activityMsg:
		m.currentActivity = msg.name

	case flowProgressMsg:
		m.flowDone = msg.done
		m.flowTotal = msg.total

	case streamContentMsg:
		// Handle streaming content - merge into existing text block or create new one.
		// First, finalize any active reasoning blocks (the reasoning phase is over).
		m.finalizeReasoningBlocks()

		if len(m.blocks) == 0 {
			// Skip whitespace-only content when there's no existing text block.
			// This prevents creating empty blocks from reasoning newlines.
			if strings.TrimSpace(msg.content) == "" {
				return m, tea.Batch(cmds...)
			}
			m.appendBlock(&streamingTextBlock{text: msg.content, streaming: true})
		} else if idx, existing := m.findLastStreamingTextBlock(); existing != nil {
			// Append to the last streaming text block (merges fragmented blocks).
			existing.text += msg.content
			if idx < len(m.rendered) {
				m.rendered[idx] = ""
			}
		} else {
			// Skip whitespace-only content when creating a new text block.
			// This prevents creating empty blocks from reasoning newlines.
			if strings.TrimSpace(msg.content) == "" {
				return m, tea.Batch(cmds...)
			}
			m.appendBlock(&streamingTextBlock{text: msg.content, streaming: true})
		}
		m.refreshViewport()

	case streamReasoningMsg:
		// Handle reasoning content - merge into existing reasoning block or create new one.
		// First, finalize any active text blocks (a new reasoning phase started).
		m.finalizeTextBlocks()

		// Only process non-empty content
		if strings.TrimSpace(msg.content) == "" {
			return m, tea.Batch(cmds...)
		}

		if len(m.blocks) == 0 {
			m.appendBlock(&streamingReasoningBlock{text: msg.content, streaming: true})
		} else if idx, existing := m.findLastStreamingReasoningBlock(); existing != nil {
			// Append to the last streaming reasoning block (merges fragmented blocks).
			existing.text += msg.content
			if idx < len(m.rendered) {
				m.rendered[idx] = ""
			}
		} else {
			m.appendBlock(&streamingReasoningBlock{text: msg.content, streaming: true})
		}
		m.refreshViewport()

	case streamToolCallMsg:
		// Finalize all active streaming blocks when a tool call is received.
		// The response segment is over: tool execution (and possibly a subagent
		// run) follows, so later chunks must never append to these blocks.
		m.finalizeStreamingBlocks()

	case streamCompleteMsg:
		// Streaming completed - finalize all active streaming blocks.
		// This also covers nested agent runs where the last block belongs
		// to an inner segment while an outer text block is still streaming.
		m.finalizeStreamingBlocks()

	case streamErrorMsg:
		// Handle streaming error
		m.appendBlock(errorBlock(msg))

	case rawOutputMsg:
		// Handle raw output - append as diff block to preserve ANSI colors
		if msg.data != "" {
			m.appendBlock(diffBlock{text: msg.data})
			m.refreshViewport()
		}

	case shellOutputMsg:
		// Handle streaming shell output - append as diff block to preserve ANSI colors
		if msg.data != "" {
			// Check if last block is a diff block, append to it
			if len(m.blocks) > 0 {
				if last, ok := m.blocks[len(m.blocks)-1].(diffBlock); ok {
					last.text += msg.data
					m.blocks[len(m.blocks)-1] = last
					m.rendered[len(m.rendered)-1] = "" // Mark for re-render
					m.refreshViewport()
					return m, tea.Batch(cmds...)
				}
			}
			// Otherwise create new diff block
			m.appendBlock(diffBlock{text: msg.data})
			m.refreshViewport()
		}

	case shellCompleteMsg:
		// Shell command completed - finalize and reset busy state
		m.refreshCwdAndBranch()
		m.busy = false
		m.currentActivity = ""
		m.layout()

	case streamOutputMsg:
		// Handle streaming output - update existing block or create new one
		if msg.data == "" {
			return m, tea.Batch(cmds...)
		}

		// Split data into lines
		newLines := strings.Split(msg.data, "\n")

		// Check if last block is a streamOutputBlock with same label
		if len(m.blocks) > 0 {
			if last, ok := m.blocks[len(m.blocks)-1].(*streamOutputBlock); ok && last.label == msg.label {
				last.lines = append(last.lines, newLines...)
				// Keep only last maxLines
				if len(last.lines) > last.maxLines {
					last.lines = last.lines[len(last.lines)-last.maxLines:]
				}
				// Mark for re-render
				if len(m.rendered) == len(m.blocks) {
					m.rendered[len(m.blocks)-1] = ""
				}
				m.refreshViewport()
				return m, tea.Batch(cmds...)
			}
		}

		// Create new block
		block := &streamOutputBlock{
			label:    msg.label,
			lines:    newLines,
			maxLines: 10,
		}
		if len(block.lines) > block.maxLines {
			block.lines = block.lines[len(block.lines)-block.maxLines:]
		}
		m.appendBlock(block)
		m.viewport.GotoBottom()

	case infoMsg:
		m.appendBlock(noticeBlock{text: formatInfoMessage(msg.message, msg.params)})

	case errorMsg:
		m.appendBlock(errorBlock{err: fmt.Errorf("%s", formatInfoMessage(msg.message, msg.params))})

	case askRequestMsg:
		// Handle user input request
		m.askPending = true
		m.askQuestion = msg.question
		m.askResult = msg.result

		// Show the question in the UI
		m.appendBlock(noticeBlock{text: "❓ " + msg.question})
		m.layout()

	case pasteMsg:
		// Handle clipboard paste result (from Ctrl+V async read)
		if cmd := m.processPasteContent(msg.text); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}

	// Start spinner when becoming busy.
	if m.busy && !wasBusy && !m.spinning {
		m.spinning = true
		cmds = append(cmds, m.spin.Tick)
	}

	return m, tea.Batch(cmds...)
}

// View renders the TUI.
func (m *model) View() string {
	if m.quitting {
		return ""
	}
	if m.width == 0 {
		return "loading…"
	}

	status := m.statusLine()
	footer := m.footerLine()
	picker := m.pickerView()
	completionPicker := m.completionPickerView()

	bottom := styInputBar.Width(m.width).Render(m.input.View())

	// Render plugins panel
	pluginsWidth := m.pluginsWidth()
	pluginsHeight := m.viewport.Height
	pluginsView := m.pluginsPanel.render(pluginsWidth, pluginsHeight, m.state.ReadOnly)

	// Create main content area (left column)
	mainContent := m.viewport.View()

	// Join left and right columns with 2 spaces separator
	columns := lipgloss.JoinHorizontal(
		lipgloss.Top,
		mainContent,
		"  ",
		pluginsView,
	)

	parts := []string{columns, "", status, "", bottom}
	if picker != "" {
		parts = append(parts, picker)
	}
	if completionPicker != "" {
		parts = append(parts, completionPicker)
	}
	parts = append(parts, "", footer)

	return strings.Join(parts, "\n")
}

// layout recalculates component sizes based on current dimensions.
func (m *model) layout() {
	followOutput := m.viewport.AtBottom()
	previousOffset := m.viewport.YOffset

	vpH := max(m.height-m.fixedChromeHeight(), minimumTranscriptHeight)

	// Calculate widths for left and right columns
	pluginsWidth := m.pluginsWidth()
	mainWidth := m.width - pluginsWidth - 2 // -2 for separator ("  ")

	m.viewport.Width = mainWidth
	m.viewport.Height = vpH

	if followOutput {
		m.viewport.GotoBottom()
	} else {
		m.viewport.SetYOffset(previousOffset)
	}

	m.input.SetWidth(m.width - 2)

	if m.md != nil && m.mdWidth != mainWidth-2 {
		if r, err := glamour.NewTermRenderer(
			glamour.WithStandardStyle("dark"),
			glamour.WithWordWrap(mainWidth-2),
		); err == nil {
			m.md = r
			m.mdWidth = mainWidth - 2
		}
	}
}

// pluginsWidth returns the width of the plugins panel.
func (m *model) pluginsWidth() int {
	// Fixed width for plugins panel, or 20% of screen width, whichever is larger
	minWidth := 25
	percentWidth := m.width / 5
	if percentWidth > minWidth {
		return percentWidth
	}
	return minWidth
}

func (m *model) statusLineHeight() int {
	return 1
}

func (m *model) fixedChromeHeight() int {
	return m.baseChromeHeight() + m.pickerHeight() + m.completionPickerHeight()
}

func (m *model) baseChromeHeight() int {
	inputHeight := m.input.Height() + 2 // textarea body + top/bottom padding
	return inputHeight + transcriptProgressGapHeight + 3 + m.statusLineHeight()
}

func (m *model) pickerHeight() int {
	return lipgloss.Height(m.pickerView())
}

func (m *model) maxPickerRows() int {
	return max(m.height-m.baseChromeHeight()-minimumTranscriptHeight, 0)
}

// appendBlock adds a block and refreshes the viewport.
// If the number of blocks exceeds maxBlocks, the oldest blocks are removed.
// Any non-streaming block acts as a boundary: active streaming text/reasoning
// blocks are finalized so later chunks cannot mutate stale response segments.
func (m *model) appendBlock(b block) {
	switch b.(type) {
	case *streamingTextBlock, *streamingReasoningBlock:
		// Streaming blocks extend the current segment; keep them active.
	default:
		m.finalizeStreamingBlocks()
	}

	m.blocks = append(m.blocks, b)

	// Remove oldest blocks if limit is exceeded
	if len(m.blocks) > maxBlocks {
		excess := len(m.blocks) - maxBlocks
		m.blocks = m.blocks[excess:]
		// Also trim rendered cache to match
		if len(m.rendered) > maxBlocks {
			m.rendered = m.rendered[excess:]
		}
	}

	m.refreshViewport()
}

// refreshViewport re-renders all blocks into the viewport.
func (m *model) refreshViewport() {
	if m.width == 0 {
		return
	}
	followOutput := m.viewport.AtBottom()
	previousOffset := m.viewport.YOffset

	mainWidth := m.viewport.Width

	if m.renderedWidth != mainWidth {
		m.rendered = m.rendered[:0]
		m.renderedWidth = mainWidth
	}
	if len(m.rendered) > len(m.blocks) {
		m.rendered = m.rendered[:len(m.blocks)]
	}

	var sb strings.Builder
	for i, b := range m.blocks {
		if i > 0 {
			sb.WriteString("\n")
		}
		// Render block if not already rendered or if marked for re-render (empty string)
		if i >= len(m.rendered) || m.rendered[i] == "" {
			out := b.render(mainWidth, m.md)
			if i < len(m.rendered) {
				m.rendered[i] = out
			} else {
				m.rendered = append(m.rendered, out)
			}
			sb.WriteString(out)
		} else {
			sb.WriteString(m.rendered[i])
		}
	}

	content := sb.String()

	// Apply selection highlighting only during active selection
	// Apply to full content, but with viewport-adjusted coordinates
	if m.selecting {
		content = m.applySelectionHighlight(content)
	}

	m.viewport.SetContent(content)

	if followOutput {
		m.viewport.GotoBottom()
	} else {
		m.viewport.SetYOffset(previousOffset)
	}
}

// handleSendResult processes a successful command result.
func (m *model) handleSendResult(msg sendResultMsg, elapsed time.Duration) {
	// Check if we have a streaming block - if so, don't duplicate the content
	hasStreamingBlock := m.hasStreamingBlock()

	if msg.answer != "" && !hasStreamingBlock && !msg.streamed {
		m.state.ResponseStore.Push(msg.answer)
		m.appendAnswerBlock(msg)
	} else if msg.answer != "" && (hasStreamingBlock || msg.streamed) {
		// Store the response even if we streamed it
		m.state.ResponseStore.Push(msg.answer)
	}

	// Always show completion time for commands
	m.appendBlock(resultSummaryBlock{
		label:   "Done",
		elapsed: elapsed,
	})
}

// hasStreamingBlock checks if the last block is a streaming block.
func (m *model) hasStreamingBlock() bool {
	if len(m.blocks) == 0 {
		return false
	}
	switch m.blocks[len(m.blocks)-1].(type) {
	case *streamingTextBlock, *streamingReasoningBlock:
		return true
	}
	return false
}

// finalizeReasoningBlocks marks all active streaming reasoning blocks as finished.
func (m *model) finalizeReasoningBlocks() {
	for i, b := range m.blocks {
		if rb, ok := b.(*streamingReasoningBlock); ok && rb.streaming {
			rb.streaming = false
			if i < len(m.rendered) {
				m.rendered[i] = ""
			}
		}
	}
}

// finalizeTextBlocks marks all active streaming text blocks as finished.
func (m *model) finalizeTextBlocks() {
	for i, b := range m.blocks {
		if tb, ok := b.(*streamingTextBlock); ok && tb.streaming {
			tb.streaming = false
			if i < len(m.rendered) {
				m.rendered[i] = ""
			}
		}
	}
}

// finalizeStreamingBlocks marks every active streaming text/reasoning block as
// finished and schedules it for re-render (to drop the cursor). It is called on
// streamToolCallMsg and streamCompleteMsg so that later chunks (e.g. from a
// subagent run or the next LLM iteration) can never append to a stale block
// that sits below tool output, notices or reasoning in the transcript.
func (m *model) finalizeStreamingBlocks() {
	changed := false
	for i, b := range m.blocks {
		switch tb := b.(type) {
		case *streamingTextBlock:
			if tb.streaming {
				tb.streaming = false
				changed = true
				if i < len(m.rendered) {
					m.rendered[i] = ""
				}
			}
		case *streamingReasoningBlock:
			if tb.streaming {
				tb.streaming = false
				changed = true
				if i < len(m.rendered) {
					m.rendered[i] = ""
				}
			}
		}
	}
	if changed {
		m.refreshViewport()
	}
}

// findLastStreamingTextBlock searches backwards through m.blocks for the last
// streamingTextBlock with streaming=true. Returns the index and a pointer to the block,
// or (-1, nil) if no active streaming text block is found. Stops at boundary blocks
// (userBlock, shellCommandBlock, slashCommandBlock, toolCallBlock, resultSummaryBlock)
// to prevent appending to blocks from previous responses. This enables merging
// fragmented text chunks into a single block when reasoning and content alternate.
func (m *model) findLastStreamingTextBlock() (int, *streamingTextBlock) {
	for i, v := range slices.Backward(m.blocks) {
		// Stop at boundary blocks (user messages, commands, tool calls, result
		// summaries, notices, errors, raw/stream output). Anything printed after
		// a text block means that response segment is over.
		switch v.(type) {
		case userBlock, shellCommandBlock, slashCommandBlock, toolCallBlock, resultSummaryBlock,
			noticeBlock, errorBlock, diffBlock, rawTextBlock, *streamOutputBlock:
			return -1, nil
		}

		// Only match if streaming flag is true
		if tb, ok := v.(*streamingTextBlock); ok && tb.streaming {
			return i, tb
		}
	}
	return -1, nil
}

// findLastStreamingReasoningBlock searches backwards through m.blocks for the last
// streamingReasoningBlock with streaming=true. Returns the index and a pointer to the block,
// or (-1, nil) if no active streaming reasoning block is found. Stops at boundary blocks
// (userBlock, shellCommandBlock, slashCommandBlock, toolCallBlock, resultSummaryBlock)
// to prevent appending to blocks from previous responses. This enables merging
// fragmented reasoning chunks into a single block when reasoning and content alternate.
func (m *model) findLastStreamingReasoningBlock() (int, *streamingReasoningBlock) {
	for i, v := range slices.Backward(m.blocks) {
		// Stop at boundary blocks (user messages, commands, tool calls, result
		// summaries, notices, errors, raw/stream output). Anything printed after
		// a reasoning block means that response segment is over.
		switch v.(type) {
		case userBlock, shellCommandBlock, slashCommandBlock, toolCallBlock, resultSummaryBlock,
			noticeBlock, errorBlock, diffBlock, rawTextBlock, *streamOutputBlock:
			return -1, nil
		}

		// Only match if streaming flag is true
		if rb, ok := v.(*streamingReasoningBlock); ok && rb.streaming {
			return i, rb
		}
	}
	return -1, nil
}

// appendAnswerBlock appends the appropriate block based on the message type.
func (m *model) appendAnswerBlock(msg sendResultMsg) {
	if msg.isShellOutput {
		m.appendBlock(shellOutputBlock{text: msg.answer})
	} else if msg.raw {
		if msg.language != "" {
			m.appendBlock(codeBlock{text: msg.answer, language: msg.language})
		} else {
			m.appendBlock(rawTextBlock{text: msg.answer})
		}
	} else {
		m.appendBlock(textBlock{text: msg.answer})
	}
}

// hasSelection returns true if there's an active text selection.
func (m *model) hasSelection() bool { //nolint:unused // skip.
	return m.selStart.x != m.selEnd.x || m.selStart.y != m.selEnd.y
}

// applySelectionHighlight applies visual highlighting to the selected text.
// selStart and selEnd are in content coordinates (already include viewport.YOffset).
// content is the full content (all blocks), not just the visible part.
func (m *model) applySelectionHighlight(content string) string {
	// Normalize coordinates (selStart and selEnd are in content coordinates)
	startX, startY := m.selStart.x, m.selStart.y
	endX, endY := m.selEnd.x, m.selEnd.y

	if startY > endY || (startY == endY && startX > endX) {
		startX, startY, endX, endY = endX, endY, startX, startY
	}

	// Split content into lines
	lines := strings.Split(content, "\n")

	// If selection is completely outside content, return content as-is
	if endY < 0 || startY >= len(lines) {
		return content
	}

	// Clamp to content bounds
	if startY < 0 {
		startY = 0
		startX = 0
	}
	if endY >= len(lines) {
		endY = len(lines) - 1
	}

	var result strings.Builder
	for y, line := range lines {
		if y > 0 {
			result.WriteString("\n")
		}

		// Check if this line is in the selection
		if y < startY || y > endY {
			// Not in selection
			result.WriteString(line)
			continue
		}

		// This line is (at least partially) in selection
		// For first and last line, we need to determine the correct startX and endX
		lineStartX := 0
		lineEndX := len(ansi.Strip(line)) - 1

		if y == startY {
			lineStartX = startX
		}
		if y == endY {
			lineEndX = endX
		}

		result.WriteString(applyLineHighlight(line, lineStartX, lineEndX, y == startY, y == endY, stySelect))
	}

	return result.String()
}

// applyLineHighlight applies highlighting to a single line while preserving ANSI codes.
func applyLineHighlight(line string, startX, endX int, isFirstLine, isLastLine bool, style lipgloss.Style) string {
	// Strip ANSI codes for character counting
	plainText := ansi.Strip(line)
	runes := []rune(plainText)

	if len(runes) == 0 {
		return line
	}

	// Determine selection range for this line
	selStart := 0
	selEnd := len(runes) - 1

	if isFirstLine {
		selStart = startX
	}
	if isLastLine {
		selEnd = endX
	}

	if selStart > len(runes)-1 {
		return line
	}
	if selEnd > len(runes)-1 {
		selEnd = len(runes) - 1
	}
	if selStart > selEnd {
		return line
	}

	// Build highlighted version
	// Split into three parts: before selection, selection, after selection
	var result strings.Builder

	// Before selection
	if selStart > 0 {
		before := string(runes[:selStart])
		result.WriteString(before)
	}

	// Selection (highlighted)
	selected := string(runes[selStart : selEnd+1])
	result.WriteString(style.Render(selected))

	// After selection
	if selEnd < len(runes)-1 {
		after := string(runes[selEnd+1:])
		result.WriteString(after)
	}

	return result.String()
}

// statusLine renders the status bar.
func (m *model) statusLine() string {
	if !m.busy {
		dotColor := colDotReady
		label := styMuted.Render("ready")
		if m.state.ReadOnly {
			dotColor = colDotReadOnly
			label = styReadOnly.Render("ready [readonly]")
		}
		dot := lipgloss.NewStyle().Foreground(dotColor).Render("●")
		return truncate(" "+dot+" "+label, max(m.width, 1))
	}

	elapsed := time.Since(m.busySince)
	hint := "esc interrupt"
	activity := "Processing request"
	if m.currentActivity != "" {
		activity = m.currentActivity
	}
	// Append flow progress if available
	if m.flowTotal > 0 {
		activity = fmt.Sprintf("%s (%d/%d)", activity, m.flowDone, m.flowTotal)
	}
	prefix := " " + m.spin.View() + " "
	timing := " · " + formatElapsedCompact(elapsed)
	suffix := timing + "   " + hint
	line := prefix + styLabel.Render(activity) + styDim.Render(suffix)
	return truncate(line, max(m.width, 1))
}

func formatElapsedCompact(d time.Duration) string {
	seconds := int(d.Seconds())
	if seconds < 60 {
		return fmt.Sprintf("%ds", seconds)
	}
	return fmt.Sprintf("%dm %02ds", seconds/60, seconds%60)
}

// getSelectedText extracts the selected text from the viewport.
// It returns the plain text (without ANSI codes) from the selection.
func (m *model) getSelectedText() string {
	// Normalize coordinates (selStart and selEnd are in content coordinates)
	startX, startY := m.selStart.x, m.selStart.y
	endX, endY := m.selEnd.x, m.selEnd.y

	if startY > endY || (startY == endY && startX > endX) {
		startX, startY, endX, endY = endX, endY, startX, startY
	}

	// Get viewport content (with ANSI codes)
	content := m.viewport.View()
	if content == "" {
		return ""
	}

	// Convert content coordinates to viewport coordinates for extraction
	viewportOffset := m.viewport.YOffset
	startY -= viewportOffset
	endY -= viewportOffset

	// Split into lines
	lines := strings.Split(content, "\n")

	// If selection is completely outside viewport, return empty string
	if endY < 0 || startY >= len(lines) {
		return ""
	}

	// Clamp to viewport bounds
	if startY < 0 {
		startY = 0
		startX = 0
	}
	if endY >= len(lines) {
		endY = len(lines) - 1
	}

	// Extract plain text from each line (remove ANSI codes)
	plainLines := make([]string, len(lines))
	for i, line := range lines {
		plainLines[i] = ansi.Strip(line)
	}

	// Extract selected text
	var result strings.Builder
	for y := startY; y <= endY && y < len(plainLines); y++ {
		line := plainLines[y]
		runes := []rune(line)

		if y == startY && y == endY {
			// Single line selection
			if startX < len(runes) && endX < len(runes) {
				result.WriteString(string(runes[startX : endX+1]))
			} else if startX < len(runes) {
				result.WriteString(string(runes[startX:]))
			}
		} else if y == startY {
			// First line of multi-line selection
			if startX < len(runes) {
				result.WriteString(string(runes[startX:]))
			}
			result.WriteString("\n")
		} else if y == endY {
			// Last line of multi-line selection
			if endX < len(runes) {
				result.WriteString(string(runes[:endX+1]))
			} else {
				result.WriteString(line)
			}
		} else {
			// Middle lines
			result.WriteString(line)
			result.WriteString("\n")
		}
	}

	return result.String()
}

// refreshCwdAndBranch updates the current working directory and git branch.
func (m *model) refreshCwdAndBranch() {
	absCWD, err := os.Getwd()
	if err != nil {
		return
	}
	cwd := absCWD
	if home, err := os.UserHomeDir(); err == nil {
		if rel, err := filepath.Rel(home, cwd); err == nil && !strings.HasPrefix(rel, "..") {
			cwd = "~/" + rel
		}
	}
	m.cwd = cwd
	m.gitBranch = detectGitBranch(absCWD)
}

// detectGitBranch returns the current git branch name if git is available
// and the directory is inside a git repository. Returns empty string otherwise.
func detectGitBranch(dir string) string {
	if _, err := exec.LookPath("git"); err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	branch := strings.TrimSpace(string(out))
	if branch == "" || branch == "HEAD" {
		return ""
	}
	return branch
}

// footerLine renders the footer with cwd, git branch, and model info.
func (m *model) footerLine() string {
	left := m.cwd
	if m.gitBranch != "" {
		left += " (" + m.gitBranch + ")"
	}
	right := ""

	// Build right side: Context: 15.3K (9%)  Tokens: 2.1M  Model: chat-gpt
	var parts []string

	if tokenUsage := m.agent.FormatTokenUsage(); tokenUsage != "" {
		parts = append(parts, "Context: "+tokenUsage)
	}
	if totalTokens := m.agent.FormatTotalGeneratedTokens(); totalTokens != "" {
		parts = append(parts, "Tokens: "+totalTokens)
	}
	if model := m.cfg.ProfileParamString("llm.model"); model != "" {
		parts = append(parts, "Model: "+model)
	}
	right = strings.Join(parts, "  ")

	line := left
	if right != "" {
		gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
		if gap > 0 {
			line += strings.Repeat(" ", gap) + right
		} else {
			line += "  " + right
		}
	}
	return styFooter.Render(truncate(line, max(m.width, 1)))
}

// syncInputHeight re-runs layout when textarea height changes.
func (m *model) syncInputHeight() {
	if m.input.Height() != m.lastInputHeight {
		m.lastInputHeight = m.input.Height()
		m.layout()
	}
}

// resetInput clears the input field.
func (m *model) resetInput() {
	m.input.Reset()
	m.hidePicker()
	m.layout()
	m.syncInputHeight()
}

// startSend begins an agent turn with streaming enabled.
func (m *model) startSend(text string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithCancel(context.Background())
		m.cancelMu.Lock()
		m.cancelFunc = cancel
		m.cancelMu.Unlock()

		// Stream handler is already set in state by tui.Run
		answer, err := m.agent.Ask(ctx, m.state, text)

		m.cancelMu.Lock()
		m.cancelFunc = nil
		m.cancelMu.Unlock()
		cancel()

		return sendResultMsg{answer: answer, err: err}
	}
}

// startSendWithMessages begins an agent turn with pre-built messages injected.
func (m *model) startSendWithMessages(messages []openai.ChatCompletionMessage) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithCancel(context.Background())
		m.cancelMu.Lock()
		m.cancelFunc = cancel
		m.cancelMu.Unlock()

		answer, err := m.agent.AskWithMessages(ctx, m.state, messages)

		m.cancelMu.Lock()
		m.cancelFunc = nil
		m.cancelMu.Unlock()
		cancel()

		return sendResultMsg{answer: answer, err: err}
	}
}

// handleCommand processes a slash command.
func (m *model) handleCommand(line string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithCancel(context.Background())
		m.cancelMu.Lock()
		m.cancelFunc = cancel
		m.cancelMu.Unlock()

		resp, err := m.agent.HandleCommand(ctx, line, plugin.ChatCommands(), m.state)

		m.cancelMu.Lock()
		m.cancelFunc = nil
		m.cancelMu.Unlock()
		cancel()

		if err != nil {
			return sendResultMsg{err: err}
		}
		if resp != nil {
			return sendResultMsg{
				answer:   resp.Stdout,
				clear:    resp.Clear,
				content:  resp.Content,
				streamed: resp.Streamed,
				raw:      resp.Raw,
				language: resp.Language,
				messages: resp.Messages,
			}
		}
		return sendResultMsg{}
	}
}

// isShellCommand checks if the given command name is a valid shell command.
func (m *model) isShellCommand(name string) bool {
	if _, err := exec.LookPath(name); err != nil {
		return false
	}
	return true
}

// shellOutputMsg is sent when shell command produces output.
type shellOutputMsg struct {
	data string
}

// shellCompleteMsg is sent when shell command completes.
type shellCompleteMsg struct {
	result string
}

// handleShellCommand executes a shell command and streams output in real-time.
func (m *model) handleShellCommand(line string) tea.Cmd {
	return func() tea.Msg {
		if !shell.CheckCommand(line) {
			return sendResultMsg{err: fmt.Errorf("command not allowed: %s", line)}
		}

		ctx, cancel := context.WithCancel(context.Background())
		m.cancelMu.Lock()
		m.cancelFunc = cancel
		m.cancelMu.Unlock()

		cmd := exec.CommandContext(ctx, "/bin/sh", "-c", line)

		// Use pipes for streaming output
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			m.cancelMu.Lock()
			m.cancelFunc = nil
			m.cancelMu.Unlock()
			cancel()
			return sendResultMsg{err: fmt.Errorf("failed to create stdout pipe: %w", err)}
		}

		stderr, err := cmd.StderrPipe()
		if err != nil {
			m.cancelMu.Lock()
			m.cancelFunc = nil
			m.cancelMu.Unlock()
			cancel()
			return sendResultMsg{err: fmt.Errorf("failed to create stderr pipe: %w", err)}
		}

		SetProcOpts(cmd)

		if err := cmd.Start(); err != nil {
			m.cancelMu.Lock()
			m.cancelFunc = nil
			m.cancelMu.Unlock()
			cancel()
			return sendResultMsg{err: fmt.Errorf("failed to start command: %w", err)}
		}

		// Buffer to collect full output for history
		buffer := bytes.NewBuffer(nil)

		// Read stdout and stderr in separate goroutines
		done := make(chan struct{})
		go func() {
			defer close(done)
			buf := make([]byte, 4096)
			for {
				n, err := stdout.Read(buf)
				if n > 0 {
					chunk := string(buf[:n])
					buffer.WriteString(chunk)
					if m.program != nil {
						m.program.Send(shellOutputMsg{data: chunk})
					}
				}
				if err != nil {
					break
				}
			}
		}()

		go func() {
			buf := make([]byte, 4096)
			for {
				n, err := stderr.Read(buf)
				if n > 0 {
					chunk := string(buf[:n])
					buffer.WriteString(chunk)
					if m.program != nil {
						m.program.Send(shellOutputMsg{data: chunk})
					}
				}
				if err != nil {
					break
				}
			}
		}()

		// Wait for stdout to finish
		<-done

		// Wait for command to complete
		err = cmd.Wait()

		m.cancelMu.Lock()
		m.cancelFunc = nil
		m.cancelMu.Unlock()
		cancel()

		if err != nil {
			if ctx.Err() != nil {
				return sendResultMsg{err: fmt.Errorf("command cancelled")}
			}
			if exitErr := (*exec.ExitError)(nil); errors.As(err, &exitErr) {
				fmt.Fprintf(buffer, "\n[Exit code: %d]\n", exitErr.ExitCode())
			} else {
				fmt.Fprintf(buffer, "\n[Error: %v]\n", err)
			}
		}

		result := buffer.String()
		m.state.ResponseStore.Push(result)

		return shellCompleteMsg{result: result}
	}
}
