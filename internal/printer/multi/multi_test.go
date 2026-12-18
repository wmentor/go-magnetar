package multi

import (
	"slices"
	"testing"

	"github.com/wmentor/go-magnetar/internal/printer"
)

// mockPrinter records every method call for later inspection.
type mockPrinter struct {
	calls []string
	// printCalls records the parameters passed to Print for detailed assertions
	printCalls []printCall
}

// printCall records the parameters of a Print call
type printCall struct {
	icon    string
	message string
	params  []any
}

func newMock() *mockPrinter { return &mockPrinter{} }

func (m *mockPrinter) record(call string) { m.calls = append(m.calls, call) }

func (m *mockPrinter) Verbose(bool)                    { m.record("Verbose") }
func (m *mockPrinter) Debug(string, ...any)            { m.record("Debug") }
func (m *mockPrinter) Info(string, ...any)             { m.record("Info") }
func (m *mockPrinter) Warn(string, ...any)             { m.record("Warn") }
func (m *mockPrinter) Error(string, ...any)            { m.record("Error") }
func (m *mockPrinter) ToolCall(string, string, ...any) { m.record("ToolCall") }
func (m *mockPrinter) Print(icon string, message string, params ...any) {
	m.record("Print")
	m.printCalls = append(m.printCalls, printCall{icon: icon, message: message, params: params})
}
func (m *mockPrinter) PrintRaw(string)             { m.record("PrintRaw") }
func (m *mockPrinter) StreamOutput(string, string) { m.record("StreamOutput") }
func (m *mockPrinter) Ask(string) string           { m.record("Ask"); return "mock-answer" }
func (m *mockPrinter) ToolEmptyLine()              { m.record("ToolEmptyLine") }
func (m *mockPrinter) EmptyLine()                  { m.record("EmptyLine") }
func (m *mockPrinter) SetActivity(string)          { m.record("SetActivity") }
func (m *mockPrinter) SetFlowProgress(int, int)    { m.record("SetFlowProgress") }

// assertCalls verifies that each expected call appears in the mock's recorded calls.
func assertCalls(t *testing.T, m *mockPrinter, expected []string) {
	t.Helper()
	if len(m.calls) != len(expected) {
		t.Fatalf("expected %d calls, got %d: %v", len(expected), len(m.calls), m.calls)
	}
	for i, want := range expected {
		if m.calls[i] != want {
			t.Errorf("call[%d]: expected %q, got %q", i, want, m.calls[i])
		}
	}
}

// --- Constructor tests ---

func TestNew(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   []printer.Printer
		wantLen int
	}{
		{
			name:    "no printers",
			input:   nil,
			wantLen: 0,
		},
		{
			name:    "single printer",
			input:   []printer.Printer{newMock()},
			wantLen: 1,
		},
		{
			name:    "multiple printers",
			input:   []printer.Printer{newMock(), newMock(), newMock()},
			wantLen: 3,
		},
		{
			name:    "nil entries filtered",
			input:   []printer.Printer{nil, newMock(), nil, newMock(), nil},
			wantLen: 2,
		},
		{
			name:    "all nil entries",
			input:   []printer.Printer{nil, nil, nil},
			wantLen: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			m := New(tt.input...)
			if len(m.printers) != tt.wantLen {
				t.Errorf("expected %d printers, got %d", tt.wantLen, len(m.printers))
			}
		})
	}
}

// --- Delegation tests ---

func TestVerbose(t *testing.T) {
	t.Parallel()

	m1, m2 := newMock(), newMock()
	m := New(m1, m2)

	m.Verbose(true)

	assertCalls(t, m1, []string{"Verbose"})
	assertCalls(t, m2, []string{"Verbose"})
}

func TestDebug(t *testing.T) {
	t.Parallel()

	m1, m2 := newMock(), newMock()
	m := New(m1, m2)

	m.Debug("msg", "k", "v")

	assertCalls(t, m1, []string{"Debug"})
	assertCalls(t, m2, []string{"Debug"})
}

func TestInfo(t *testing.T) {
	t.Parallel()

	m1, m2 := newMock(), newMock()
	m := New(m1, m2)

	m.Info("msg", "k", "v")

	assertCalls(t, m1, []string{"Info"})
	assertCalls(t, m2, []string{"Info"})
}

func TestWarn(t *testing.T) {
	t.Parallel()

	m1, m2 := newMock(), newMock()
	m := New(m1, m2)

	m.Warn("msg", "k", "v")

	assertCalls(t, m1, []string{"Warn"})
	assertCalls(t, m2, []string{"Warn"})
}

func TestError(t *testing.T) {
	t.Parallel()

	m1, m2 := newMock(), newMock()
	m := New(m1, m2)

	m.Error("msg", "k", "v")

	assertCalls(t, m1, []string{"Error"})
	assertCalls(t, m2, []string{"Error"})
}

func TestToolCall(t *testing.T) {
	t.Parallel()

	m1, m2 := newMock(), newMock()
	m := New(m1, m2)

	m.ToolCall("icon", "msg", "k", "v")

	assertCalls(t, m1, []string{"ToolCall"})
	assertCalls(t, m2, []string{"ToolCall"})
}

func TestPrint(t *testing.T) {
	t.Parallel()

	m1, m2 := newMock(), newMock()
	m := New(m1, m2)

	m.Print("icon", "msg", "k", "v")

	assertCalls(t, m1, []string{"Print"})
	assertCalls(t, m2, []string{"Print"})
}

func TestPrintRaw(t *testing.T) {
	t.Parallel()

	m1, m2 := newMock(), newMock()
	m := New(m1, m2)

	m.PrintRaw("raw data")

	assertCalls(t, m1, []string{"PrintRaw"})
	assertCalls(t, m2, []string{"PrintRaw"})
}

func TestAsk(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name              string
		printers          []*mockPrinter
		wantAns           string
		wantFirstCalls    []string // calls recorded on the first mock
		wantRemainingCall bool     // whether remaining printers should receive Print
	}{
		{
			name:              "delegates to first printer and logs to remaining",
			printers:          []*mockPrinter{newMock(), newMock(), newMock()},
			wantAns:           "mock-answer",
			wantFirstCalls:    []string{"Ask"},
			wantRemainingCall: true,
		},
		{
			name:              "single printer",
			printers:          []*mockPrinter{newMock()},
			wantAns:           "mock-answer",
			wantFirstCalls:    []string{"Ask"},
			wantRemainingCall: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			printers := make([]printer.Printer, len(tt.printers))
			for i, p := range tt.printers {
				printers[i] = p
			}
			m := New(printers...)

			ans := m.Ask("question?")

			if ans != tt.wantAns {
				t.Errorf("expected answer %q, got %q", tt.wantAns, ans)
			}

			// First printer should have been called with Ask
			assertCalls(t, tt.printers[0], tt.wantFirstCalls)

			// Remaining printers should receive Print with question and answer
			for i := 1; i < len(tt.printers); i++ {
				if tt.wantRemainingCall {
					assertCalls(t, tt.printers[i], []string{"Print"})
					// Verify the Print call parameters
					if len(tt.printers[i].printCalls) != 1 {
						t.Errorf("printer[%d] expected 1 Print call, got %d", i, len(tt.printers[i].printCalls))
						continue
					}
					pc := tt.printers[i].printCalls[0]
					if pc.icon != printer.IconAsk {
						t.Errorf("printer[%d] expected icon %q, got %q", i, printer.IconAsk, pc.icon)
					}
					if pc.message != "question?" {
						t.Errorf("printer[%d] expected message %q, got %q", i, "question?", pc.message)
					}
					if len(pc.params) != 2 {
						t.Errorf("printer[%d] expected 2 params, got %d", i, len(pc.params))
						continue
					}
					if pc.params[0] != "answer" {
						t.Errorf("printer[%d] expected param[0] %q, got %v", i, "answer", pc.params[0])
					}
					if pc.params[1] != tt.wantAns {
						t.Errorf("printer[%d] expected param[1] %q, got %v", i, tt.wantAns, pc.params[1])
					}
				} else {
					if len(tt.printers[i].calls) != 0 {
						t.Errorf("printer[%d] should not have been called, got: %v", i, tt.printers[i].calls)
					}
				}
			}
		})
	}
}

func TestToolEmptyLine(t *testing.T) {
	t.Parallel()

	m1, m2 := newMock(), newMock()
	m := New(m1, m2)

	m.ToolEmptyLine()

	assertCalls(t, m1, []string{"ToolEmptyLine"})
	assertCalls(t, m2, []string{"ToolEmptyLine"})
}

func TestEmptyLine(t *testing.T) {
	t.Parallel()

	m1, m2 := newMock(), newMock()
	m := New(m1, m2)

	m.EmptyLine()

	assertCalls(t, m1, []string{"EmptyLine"})
	assertCalls(t, m2, []string{"EmptyLine"})
}

func TestSetActivity(t *testing.T) {
	t.Parallel()

	m1, m2 := newMock(), newMock()
	m := New(m1, m2)

	m.SetActivity("subagent")

	assertCalls(t, m1, []string{"SetActivity"})
	assertCalls(t, m2, []string{"SetActivity"})
}

func TestSetFlowProgress(t *testing.T) {
	t.Parallel()

	m1, m2 := newMock(), newMock()
	m := New(m1, m2)

	m.SetFlowProgress(3, 7)

	assertCalls(t, m1, []string{"SetFlowProgress"})
	assertCalls(t, m2, []string{"SetFlowProgress"})
}

func TestEmptyMulti(t *testing.T) {
	t.Parallel()

	m := New()

	// None of these should panic.
	m.Verbose(true)
	m.Debug("msg")
	m.Info("msg")
	m.Warn("msg")
	m.Error("msg")
	m.ToolCall("icon", "msg")
	m.Print("icon", "msg")
	m.PrintRaw("data")
	m.ToolEmptyLine()
	m.EmptyLine()
	m.SetActivity("name")
	m.SetFlowProgress(1, 3)

	// Ask on empty should return empty string.
	ans := m.Ask("question?")
	if ans != "" {
		t.Errorf("expected empty string from Ask on empty Multi, got %q", ans)
	}
}

// TestAllMethodsDelegated verifies that every method is forwarded to all printers
// in a single pass.
func TestAllMethodsDelegated(t *testing.T) {
	t.Parallel()

	m1, m2, m3 := newMock(), newMock(), newMock()
	m := New(m1, m2, m3)

	m.Verbose(true)
	m.Debug("d")
	m.Info("i")
	m.Warn("w")
	m.Error("e")
	m.ToolCall("ic", "tc")
	m.Print("ic", "p")
	m.PrintRaw("raw")
	m.ToolEmptyLine()
	m.EmptyLine()
	m.SetActivity("act")
	m.SetFlowProgress(2, 5)

	want := []string{"Verbose", "Debug", "Info", "Warn", "Error", "ToolCall", "Print", "PrintRaw", "ToolEmptyLine", "EmptyLine", "SetActivity", "SetFlowProgress"}

	for i, mock := range []*mockPrinter{m1, m2, m3} {
		if !slices.Equal(mock.calls, want) {
			t.Errorf("printer[%d] calls mismatch:\n  got:  %v\n  want: %v", i, mock.calls, want)
		}
	}
}
