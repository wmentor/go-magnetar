package ask

import (
	"context"
	"testing"

	"github.com/wmentor/go-magnetar/internal/printer"
)

// askMockPrinter implements printer.Printer, scripting Ask answers.
type askMockPrinter struct {
	answers []string
	calls   int
}

func (m *askMockPrinter) Ask(string) string {
	if m.calls >= len(m.answers) {
		return "n"
	}

	a := m.answers[m.calls]
	m.calls++

	return a
}

func (m *askMockPrinter) Verbose(bool)                    {}
func (m *askMockPrinter) Debug(string, ...any)            {}
func (m *askMockPrinter) Info(string, ...any)             {}
func (m *askMockPrinter) Warn(string, ...any)             {}
func (m *askMockPrinter) Error(string, ...any)            {}
func (m *askMockPrinter) ToolCall(string, string, ...any) {}
func (m *askMockPrinter) Print(string, string, ...any)    {}
func (m *askMockPrinter) PrintRaw(string)                 {}
func (m *askMockPrinter) StreamOutput(string, string)     {}
func (m *askMockPrinter) ToolEmptyLine()                  {}
func (m *askMockPrinter) EmptyLine()                      {}
func (m *askMockPrinter) SetActivity(string)              {}
func (m *askMockPrinter) SetFlowProgress(int, int)        {}

var _ printer.Printer = (*askMockPrinter)(nil)

func TestPrinterServiceAsk(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		answers   []string
		nilPrint  bool
		cancelCtx bool
		want      bool
		wantCalls int
	}{
		{
			name:      "y approves",
			answers:   []string{"y"},
			want:      true,
			wantCalls: 1,
		},
		{
			name:      "n rejects",
			answers:   []string{"n"},
			want:      false,
			wantCalls: 1,
		},
		{
			name:      "uppercase Y approves",
			answers:   []string{"Y"},
			want:      true,
			wantCalls: 1,
		},
		{
			name:      "invalid answer then y",
			answers:   []string{"maybe", " y "},
			want:      true,
			wantCalls: 2,
		},
		{
			name:     "nil printer denies",
			nilPrint: true,
			want:     false,
		},
		{
			name:      "cancelled context denies",
			answers:   []string{"y"},
			cancelCtx: true,
			want:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var p printer.Printer

			mock := &askMockPrinter{answers: tt.answers}
			if !tt.nilPrint {
				p = mock
			}

			svc := NewPrinterService(p)

			ctx := context.Background()

			if tt.cancelCtx {
				var cancel context.CancelFunc

				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}

			got := svc.Ask(ctx, "approve rm -rf build?")
			if got != tt.want {
				t.Errorf("Ask() = %v, want %v", got, tt.want)
			}

			if !tt.nilPrint && !tt.cancelCtx && mock.calls != tt.wantCalls {
				t.Errorf("Ask calls = %d, want %d", mock.calls, tt.wantCalls)
			}
		})
	}
}
