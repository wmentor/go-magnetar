package tui

import (
	"testing"
)

// TestCyrillicCompletion tests tab completion with Cyrillic text.
func TestCyrillicCompletion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		text          string
		cursorPos     int // rune position
		expectedWord  string
		expectedStart int
		expectedEnd   int
	}{
		{
			name:          "cursor on latin word after cyrillic",
			text:          "привет text1 как дела",
			cursorPos:     10, // cursor at end of "text1"
			expectedWord:  "text1",
			expectedStart: 7,
			expectedEnd:   12,
		},
		{
			name:          "cursor on latin word at end",
			text:          "привет text1 как дела text2",
			cursorPos:     27, // cursor at end of "text2"
			expectedWord:  "text2",
			expectedStart: 22,
			expectedEnd:   27,
		},
		{
			name:          "cursor on cyrillic word",
			text:          "привет text1 как дела",
			cursorPos:     6, // cursor at end of "привет"
			expectedWord:  "привет",
			expectedStart: 0,
			expectedEnd:   6,
		},
		{
			name:          "cursor in middle of cyrillic text",
			text:          "привет text1 как дела",
			cursorPos:     15, // cursor at end of "как"
			expectedWord:  "как",
			expectedStart: 13,
			expectedEnd:   16,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			wordStart, wordEnd := findWordAtCursor(tt.text, tt.cursorPos)
			word := string([]rune(tt.text)[wordStart:wordEnd])

			if word != tt.expectedWord {
				t.Errorf("word = %q, want %q", word, tt.expectedWord)
			}
			if wordStart != tt.expectedStart {
				t.Errorf("wordStart = %d, want %d", wordStart, tt.expectedStart)
			}
			if wordEnd != tt.expectedEnd {
				t.Errorf("wordEnd = %d, want %d", wordEnd, tt.expectedEnd)
			}
		})
	}
}

// TestWordIndexWithCyrillic tests word index calculation with Cyrillic text.
func TestWordIndexWithCyrillic(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		text          string
		cursorPos     int
		expectedIndex int
	}{
		{
			name:          "first cyrillic word",
			text:          "привет text1 как дела",
			cursorPos:     3, // in "привет"
			expectedIndex: 0,
		},
		{
			name:          "second word (latin after cyrillic)",
			text:          "привет text1 как дела",
			cursorPos:     10, // in "text1"
			expectedIndex: 1,
		},
		{
			name:          "third word (cyrillic)",
			text:          "привет text1 как дела",
			cursorPos:     15, // in "как"
			expectedIndex: 2,
		},
		{
			name:          "fourth word (cyrillic)",
			text:          "привет text1 как дела",
			cursorPos:     20, // in "дела"
			expectedIndex: 3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			wordIdx := wordIndexAtPosition(tt.text, tt.cursorPos)

			if wordIdx != tt.expectedIndex {
				t.Errorf("wordIdx = %d, want %d", wordIdx, tt.expectedIndex)
			}
		})
	}
}
