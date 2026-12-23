// Package ask provides AskService implementations for human approval of
// guarded actions (e.g., shell commands flagged as "ask" by the ExecGuard).
package ask

import (
	"context"
	"strings"

	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
)

// PrinterService asks the user for confirmation via the terminal printer.
// It is used in interactive TUI / CLI modes.
type PrinterService struct {
	printer printer.Printer
}

// compile-time check that PrinterService implements plugin.AskService.
var _ plugin.AskService = (*PrinterService)(nil)

// NewPrinterService creates a printer-based AskService.
// If p is nil, Ask always returns false (fail-closed).
func NewPrinterService(p printer.Printer) *PrinterService {
	return &PrinterService{printer: p}
}

// Ask prints the message and repeatedly prompts until the user answers
// 'y' (approve) or 'n' (reject). Returns false if the printer is missing
// or the context is cancelled.
func (s *PrinterService) Ask(ctx context.Context, message string) bool {
	if s.printer == nil {
		return false
	}

	s.printer.Print(printer.IconGuard, message)

	for {
		if ctx.Err() != nil {
			return false
		}

		answer := s.printer.Ask("Type 'y' to approve or 'n' to cancel")
		answer = strings.ToLower(strings.TrimSpace(answer))

		switch answer {
		case "y":
			return true
		case "n":
			return false
		}
	}
}
