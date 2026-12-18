// Package multi provides a composite printer that delegates every method call
// to a slice of underlying printer.Printer instances.
package multi

import "github.com/wmentor/go-magnetar/internal/printer"

// Compile-time check that *Multi satisfies printer.Printer.
var _ printer.Printer = (*Multi)(nil)

// Multi is a composite printer that forwards every call to all contained printers.
type Multi struct {
	printers []printer.Printer
}

// New creates a new Multi printer from the given printers. Nil entries are
// filtered out to avoid nil-pointer panics at call time.
func New(printers ...printer.Printer) *Multi {
	out := make([]printer.Printer, 0, len(printers))
	for _, p := range printers {
		if p != nil {
			out = append(out, p)
		}
	}
	return &Multi{printers: out}
}

// Verbose delegates to all printers.
func (m *Multi) Verbose(enable bool) {
	for _, p := range m.printers {
		p.Verbose(enable)
	}
}

// Debug delegates to all printers.
func (m *Multi) Debug(message string, params ...any) {
	for _, p := range m.printers {
		p.Debug(message, params...)
	}
}

// Info delegates to all printers.
func (m *Multi) Info(message string, params ...any) {
	for _, p := range m.printers {
		p.Info(message, params...)
	}
}

// Warn delegates to all printers.
func (m *Multi) Warn(message string, params ...any) {
	for _, p := range m.printers {
		p.Warn(message, params...)
	}
}

// Error delegates to all printers.
func (m *Multi) Error(message string, params ...any) {
	for _, p := range m.printers {
		p.Error(message, params...)
	}
}

// ToolCall delegates to all printers.
func (m *Multi) ToolCall(typeIcon string, message string, params ...any) {
	for _, p := range m.printers {
		p.ToolCall(typeIcon, message, params...)
	}
}

// Print delegates to all printers.
func (m *Multi) Print(typeIcon string, message string, params ...any) {
	for _, p := range m.printers {
		p.Print(typeIcon, message, params...)
	}
}

// PrintRaw delegates to all printers.
func (m *Multi) PrintRaw(data string) {
	for _, p := range m.printers {
		p.PrintRaw(data)
	}
}

// StreamOutput delegates to all printers.
func (m *Multi) StreamOutput(label string, data string) {
	for _, p := range m.printers {
		p.StreamOutput(label, data)
	}
}

// Ask delegates to the first printer only, since only one printer can provide
// interactive input. After getting the answer, it logs the Q&A pair to all
// remaining printers via their Print method. Returns an empty string when no
// printers are available.
func (m *Multi) Ask(question string) string {
	if len(m.printers) == 0 {
		return ""
	}
	answer := m.printers[0].Ask(question)
	// Log the Q&A pair to all remaining printers
	for i := 1; i < len(m.printers); i++ {
		m.printers[i].Print(printer.IconAsk, question, "answer", answer)
	}
	return answer
}

// ToolEmptyLine delegates to all printers.
func (m *Multi) ToolEmptyLine() {
	for _, p := range m.printers {
		p.ToolEmptyLine()
	}
}

// EmptyLine delegates to all printers.
func (m *Multi) EmptyLine() {
	for _, p := range m.printers {
		p.EmptyLine()
	}
}

// SetActivity delegates to all printers.
func (m *Multi) SetActivity(name string) {
	for _, p := range m.printers {
		p.SetActivity(name)
	}
}

// SetFlowProgress delegates to all printers.
func (m *Multi) SetFlowProgress(done, total int) {
	for _, p := range m.printers {
		p.SetFlowProgress(done, total)
	}
}
