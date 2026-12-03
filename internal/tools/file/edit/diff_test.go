package edit

import (
	"strings"
	"testing"
)

func TestComputeDiff_IdenticalTexts(t *testing.T) {
	t.Parallel()

	lines := computeDiff("hello\nworld", "hello\nworld")

	for _, line := range lines {
		if line.op != diffEqual {
			t.Errorf("expected all equal, got op=%d text=%q", line.op, line.text)
		}
	}
	if len(lines) != 2 {
		t.Errorf("expected 2 lines, got %d", len(lines))
	}
}

func TestComputeDiff_SimpleReplacement(t *testing.T) {
	t.Parallel()

	lines := computeDiff("hello", "world")

	tests := []struct {
		op   diffOp
		text string
	}{
		{diffDelete, "hello"},
		{diffInsert, "world"},
	}

	if len(lines) != len(tests) {
		t.Fatalf("expected %d lines, got %d", len(tests), len(lines))
	}
	for i, tt := range tests {
		if lines[i].op != tt.op || lines[i].text != tt.text {
			t.Errorf("line[%d] = {op=%d, text=%q}, want {op=%d, text=%q}",
				i, lines[i].op, lines[i].text, tt.op, tt.text)
		}
	}
}

func TestComputeDiff_Insertion(t *testing.T) {
	t.Parallel()

	lines := computeDiff("a\nc", "a\nb\nc")

	// Expected: equal "a", insert "b", equal "c"
	ops := make([]diffOp, len(lines))
	texts := make([]string, len(lines))
	for i, l := range lines {
		ops[i] = l.op
		texts[i] = l.text
	}

	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d: %+v", len(lines), lines)
	}
	if ops[0] != diffEqual || texts[0] != "a" {
		t.Errorf("line[0] = {op=%d, text=%q}, want {equal, a}", ops[0], texts[0])
	}
	if ops[1] != diffInsert || texts[1] != "b" {
		t.Errorf("line[1] = {op=%d, text=%q}, want {insert, b}", ops[1], texts[1])
	}
	if ops[2] != diffEqual || texts[2] != "c" {
		t.Errorf("line[2] = {op=%d, text=%q}, want {equal, c}", ops[2], texts[2])
	}
}

func TestComputeDiff_Deletion(t *testing.T) {
	t.Parallel()

	lines := computeDiff("a\nb\nc", "a\nc")

	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d: %+v", len(lines), lines)
	}
	if lines[0].op != diffEqual || lines[0].text != "a" {
		t.Errorf("line[0] = {op=%d, text=%q}, want {equal, a}", lines[0].op, lines[0].text)
	}
	if lines[1].op != diffDelete || lines[1].text != "b" {
		t.Errorf("line[1] = {op=%d, text=%q}, want {delete, b}", lines[1].op, lines[1].text)
	}
	if lines[2].op != diffEqual || lines[2].text != "c" {
		t.Errorf("line[2] = {op=%d, text=%q}, want {equal, c}", lines[2].op, lines[2].text)
	}
}

func TestComputeDiff_EmptyToText(t *testing.T) {
	t.Parallel()

	lines := computeDiff("", "hello\nworld")

	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	for _, l := range lines {
		if l.op != diffInsert {
			t.Errorf("expected insert, got op=%d text=%q", l.op, l.text)
		}
	}
}

func TestComputeDiff_TextToEmpty(t *testing.T) {
	t.Parallel()

	lines := computeDiff("hello\nworld", "")

	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	for _, l := range lines {
		if l.op != diffDelete {
			t.Errorf("expected delete, got op=%d text=%q", l.op, l.text)
		}
	}
}

func TestComputeDiff_BothEmpty(t *testing.T) {
	t.Parallel()

	lines := computeDiff("", "")

	if len(lines) != 0 {
		t.Errorf("expected 0 lines, got %d", len(lines))
	}
}

func TestFormatDiff_GitStyle(t *testing.T) {
	t.Parallel()

	lines := computeDiff("old line", "new line")
	output := formatDiff(lines)

	if !strings.Contains(output, ansiRed) {
		t.Error("expected red ANSI code for deleted line")
	}
	if !strings.Contains(output, ansiGreen) {
		t.Error("expected green ANSI code for inserted line")
	}
	if !strings.Contains(output, "- old line") {
		t.Error("expected deleted line with '- ' prefix")
	}
	if !strings.Contains(output, "+ new line") {
		t.Error("expected inserted line with '+ ' prefix")
	}
}

func TestFormatDiff_EqualLinesHaveNoColor(t *testing.T) {
	t.Parallel()

	lines := computeDiff("same", "same")
	output := formatDiff(lines)

	if strings.Contains(output, ansiRed) || strings.Contains(output, ansiGreen) {
		t.Error("equal lines should not contain color codes")
	}
	if !strings.Contains(output, "  same") {
		t.Error("expected equal line with '  ' prefix")
	}
}

func TestFormatDiff_Multiline(t *testing.T) {
	t.Parallel()

	oldText := "line1\nline2\nline3"
	newText := "line1\nmodified\nline3"
	output := formatDiff(computeDiff(oldText, newText))

	lines := strings.Split(strings.TrimRight(output, "\n"), "\n")
	// Expected: equal "line1", delete "line2", insert "modified", equal "line3" = 4 lines
	if len(lines) != 4 {
		t.Fatalf("expected 4 output lines, got %d: %q", len(lines), output)
	}

	// line1 — equal
	if !strings.Contains(lines[0], "line1") {
		t.Errorf("line[0] should contain 'line1', got %q", lines[0])
	}
	// line2 — deleted (red)
	if !strings.Contains(lines[1], "line2") || !strings.Contains(lines[1], ansiRed) {
		t.Errorf("line[1] should be red deleted 'line2', got %q", lines[1])
	}
	// modified — inserted (green)
	if !strings.Contains(lines[2], "modified") || !strings.Contains(lines[2], ansiGreen) {
		t.Errorf("line[2] should be green inserted 'modified', got %q", lines[2])
	}
	// line3 — equal
	if !strings.Contains(lines[3], "line3") {
		t.Errorf("line[3] should contain 'line3', got %q", lines[3])
	}
}

func TestSplitLines(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  int
	}{
		{"empty", "", 0},
		{"single line no newline", "hello", 1},
		{"two lines", "a\nb", 2},
		{"trailing newline", "a\n", 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			got := splitLines(tt.input)
			if len(got) != tt.want {
				t.Errorf("splitLines(%q) = %d lines, want %d", tt.input, len(got), tt.want)
			}
		})
	}
}
