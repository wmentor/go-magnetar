package tui

import (
	"sync"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/wmentor/go-magnetar/internal/printer"
)

// toolCallMsg is sent when a tool is invoked.
type toolCallMsg struct {
	message string
	params  []any
}

// infoMsg is sent for informational messages.
type infoMsg struct {
	message string
	params  []any
}

// errorMsg is sent for error messages.
type errorMsg struct {
	message string
	params  []any
}

// rawOutputMsg is sent when raw output needs to be displayed.
type rawOutputMsg struct {
	data string
}

// streamOutputMsg is sent for real-time streaming output (e.g., exec tool).
type streamOutputMsg struct {
	label string
	data  string
}

// askRequestMsg is sent when user input is needed.
type askRequestMsg struct {
	question string
	result   chan string
}

// maxBufferSize is the maximum number of messages to buffer before the program is set.
const maxBufferSize = 1000

// bufferedMsgType identifies the kind of buffered message.
type bufferedMsgType int

const (
	bufInfo bufferedMsgType = iota
	bufError
	bufToolCall
	bufDebug
	bufPrintRaw
	bufStreamOutput
)

// bufferedMessage holds a message that was produced before the tea.Program was available.
type bufferedMessage struct {
	msgType bufferedMsgType
	message string
	params  []any
	data    string // raw output data, used only for bufPrintRaw (no formatting)
	label   string // label for stream output
}

// tuiPrinter implements printer.Printer for TUI mode.
// It sends messages to the Bubble Tea model via a program.
// Messages produced before the program is set are buffered and flushed on setProgram.
type tuiPrinter struct {
	mu       sync.Mutex
	program  *tea.Program
	verbose  bool
	fallback printer.Printer
	activity []string // stack of active agent names
	buffer   []bufferedMessage
}

// NewTUIPrinter creates a new TUI printer.
func NewTUIPrinter(program *tea.Program, fallback printer.Printer, verbose bool) *tuiPrinter {
	return &tuiPrinter{
		program:  program,
		fallback: fallback,
		verbose:  verbose,
		buffer:   make([]bufferedMessage, 0, 100), // pre-allocate for startup messages
	}
}

func (p *tuiPrinter) Verbose(enable bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.verbose = enable
}

func (p *tuiPrinter) Debug(message string, params ...any) {
	p.mu.Lock()
	verbose := p.verbose
	prog := p.program
	if prog == nil {
		if verbose { // Only buffer if verbose
			p.appendBuffer(bufferedMessage{msgType: bufDebug, message: message, params: params})
		}
		p.mu.Unlock()
		return
	}
	p.mu.Unlock()

	if verbose {
		prog.Send(infoMsg{message: message, params: params})
	}
}

func (p *tuiPrinter) Info(message string, params ...any) {
	p.sendInfo(message, params...)
}

func (p *tuiPrinter) Warn(message string, params ...any) {
	p.sendInfo("⚠️ "+message, params...)
}

func (p *tuiPrinter) Error(message string, params ...any) {
	p.mu.Lock()
	prog := p.program
	if prog == nil {
		p.appendBuffer(bufferedMessage{msgType: bufError, message: message, params: params})
		p.mu.Unlock()
		return
	}
	p.mu.Unlock()

	prog.Send(errorMsg{message: message, params: params})
}

func (p *tuiPrinter) ToolCall(typeIcon string, message string, params ...any) {
	p.mu.Lock()
	verbose := p.verbose
	prog := p.program
	if prog == nil {
		if verbose { // Only buffer if verbose
			p.appendBuffer(bufferedMessage{msgType: bufToolCall, message: message, params: params})
		}
		p.mu.Unlock()
		return
	}
	p.mu.Unlock()

	if verbose {
		prog.Send(toolCallMsg{message: message, params: params})
	}
}

func (p *tuiPrinter) Print(typeIcon string, message string, params ...any) {
	p.sendInfo(message, params...)
}

func (p *tuiPrinter) PrintRaw(data string) {
	p.mu.Lock()
	prog := p.program
	if prog == nil {
		p.appendBuffer(bufferedMessage{msgType: bufPrintRaw, data: data})
		p.mu.Unlock()
		return
	}
	p.mu.Unlock()

	prog.Send(rawOutputMsg{data: data})
}

func (p *tuiPrinter) StreamOutput(label string, data string) {
	p.mu.Lock()
	prog := p.program
	if prog == nil {
		p.appendBuffer(bufferedMessage{msgType: bufStreamOutput, label: label, data: data})
		p.mu.Unlock()
		return
	}
	p.mu.Unlock()

	prog.Send(streamOutputMsg{label: label, data: data})
}

func (p *tuiPrinter) Ask(question string) string {
	p.mu.Lock()
	prog := p.program
	p.mu.Unlock()

	if prog != nil {
		// Send ask request to the Bubble Tea model
		result := make(chan string, 1)
		prog.Send(askRequestMsg{question: question, result: result})

		// Wait for user input
		return <-result
	}

	if p.fallback != nil {
		return p.fallback.Ask(question)
	}
	return ""
}

func (p *tuiPrinter) ToolEmptyLine() {
	// No-op in TUI mode
}

func (p *tuiPrinter) EmptyLine() {
	// No-op in TUI mode
}

func (p *tuiPrinter) sendInfo(message string, params ...any) {
	p.mu.Lock()
	prog := p.program
	if prog == nil {
		p.appendBuffer(bufferedMessage{msgType: bufInfo, message: message, params: params})
		p.mu.Unlock()
		return
	}
	p.mu.Unlock()

	prog.Send(infoMsg{message: message, params: params})
}

// setProgram sets the tea.Program for sending messages.
// The buffer is not flushed here to avoid deadlock — Bubble Tea's msgs channel
// is unbuffered and p.Run() is not yet reading from it. Instead, the buffer
// is drained by model.Init() via drainBuffer().
func (p *tuiPrinter) setProgram(prog *tea.Program) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.program = prog
}

// drainBuffer returns all buffered messages as tea.Msg values and clears the buffer.
// This is called during model initialization (before p.Run()) so that startup
// messages are delivered through tea.Batch() instead of blocking prog.Send().
func (p *tuiPrinter) drainBuffer() []tea.Msg {
	p.mu.Lock()
	defer p.mu.Unlock()

	if len(p.buffer) == 0 {
		return nil
	}

	msgs := make([]tea.Msg, 0, len(p.buffer))
	for _, msg := range p.buffer {
		switch msg.msgType {
		case bufInfo:
			msgs = append(msgs, infoMsg{message: msg.message, params: msg.params})
		case bufError:
			msgs = append(msgs, errorMsg{message: msg.message, params: msg.params})
		case bufToolCall:
			msgs = append(msgs, toolCallMsg{message: msg.message, params: msg.params})
		case bufDebug:
			msgs = append(msgs, infoMsg{message: msg.message, params: msg.params})
		case bufPrintRaw:
			msgs = append(msgs, rawOutputMsg{data: msg.data})
		case bufStreamOutput:
			msgs = append(msgs, streamOutputMsg{label: msg.label, data: msg.data})
		}
	}

	p.buffer = nil
	return msgs
}

// appendBuffer adds a message to the buffer, evicting the oldest message if the buffer is full.
// Must be called with p.mu held.
func (p *tuiPrinter) appendBuffer(msg bufferedMessage) {
	if len(p.buffer) >= maxBufferSize {
		// Drop the oldest message
		p.buffer = p.buffer[1:]
	}
	p.buffer = append(p.buffer, msg)
}

// activityMsg is sent when the current activity changes (e.g., subagent starts/stops).
type activityMsg struct {
	name string
}

// flowProgressMsg is sent when the flow task progress changes.
type flowProgressMsg struct {
	done  int
	total int
}

// SetActivity sets the current activity name for the status line.
// Uses a stack to support nested agents: pushing a name adds it,
// pushing an empty string pops the top entry.
func (p *tuiPrinter) SetActivity(name string) {
	p.mu.Lock()
	prog := p.program
	if name != "" {
		p.activity = append(p.activity, name)
	} else if len(p.activity) > 0 {
		p.activity = p.activity[:len(p.activity)-1]
	}
	current := ""
	if len(p.activity) > 0 {
		current = p.activity[len(p.activity)-1]
	}
	p.mu.Unlock()

	if prog != nil {
		prog.Send(activityMsg{name: current})
	}
}

// SetFlowProgress reports the number of completed tasks and total tasks in a flow.
func (p *tuiPrinter) SetFlowProgress(done, total int) {
	p.mu.Lock()
	prog := p.program
	p.mu.Unlock()

	if prog != nil {
		prog.Send(flowProgressMsg{done: done, total: total})
	}
}
