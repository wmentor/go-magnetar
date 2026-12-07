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

// askRequestMsg is sent when user input is needed.
type askRequestMsg struct {
	question string
	result   chan string
}

// tuiPrinter implements printer.Printer for TUI mode.
// It sends messages to the Bubble Tea model via a program.
type tuiPrinter struct {
	mu       sync.Mutex
	program  *tea.Program
	verbose  bool
	fallback printer.Printer
	activity []string // stack of active agent names
}

// NewTUIPrinter creates a new TUI printer.
func NewTUIPrinter(program *tea.Program, fallback printer.Printer, verbose bool) *tuiPrinter {
	return &tuiPrinter{
		program:  program,
		fallback: fallback,
		verbose:  verbose,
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
	p.mu.Unlock()

	if verbose {
		p.sendInfo(message, params...)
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
	p.mu.Unlock()

	if prog != nil {
		prog.Send(errorMsg{message: message, params: params})
	} else if p.fallback != nil {
		p.fallback.Error(message, params...)
	}
}

func (p *tuiPrinter) ToolCall(typeIcon string, message string, params ...any) {
	p.mu.Lock()
	verbose := p.verbose
	prog := p.program
	p.mu.Unlock()

	if verbose && prog != nil {
		prog.Send(toolCallMsg{message: message, params: params})
	} else if p.fallback != nil {
		p.fallback.ToolCall(typeIcon, message, params...)
	}
}

func (p *tuiPrinter) Print(typeIcon string, message string, params ...any) {
	p.sendInfo(message, params...)
}

func (p *tuiPrinter) PrintRaw(data string) {
	p.mu.Lock()
	prog := p.program
	p.mu.Unlock()

	if prog != nil {
		prog.Send(rawOutputMsg{data: data})
	} else if p.fallback != nil {
		p.fallback.PrintRaw(data)
	}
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
	p.mu.Unlock()

	if prog != nil {
		prog.Send(infoMsg{message: message, params: params})
	} else if p.fallback != nil {
		p.fallback.Info(message, params...)
	}
}

// setProgram sets the tea.Program for sending messages.
func (p *tuiPrinter) setProgram(prog *tea.Program) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.program = prog
}

// activityMsg is sent when the current activity changes (e.g., subagent starts/stops).
type activityMsg struct {
	name string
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
