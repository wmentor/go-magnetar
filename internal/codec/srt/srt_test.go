package srt_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wmentor/go-magnetar/internal/codec/srt"
)

func TestReadFile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name: "single cue",
			input: "1\n" +
				"00:00:01,000 --> 00:00:04,120\n" +
				"Hello, world.\n",
			want: "Hello, world.",
		},
		{
			name: "three-digit hours",
			input: "1\n" +
				"100:00:00,000 --> 100:00:04,000\n" +
				"Long film.\n",
			want: "Long film.",
		},
		{
			name: "arrow in subtitle text",
			input: "1\n" +
				"00:00:01,000 --> 00:00:04,000\n" +
				"Go --> there\n",
			want: "Go --> there",
		},
		{
			name: "multiple cues omit indices and timecodes",
			input: "1\n" +
				"00:00:01,000 --> 00:00:04,120\n" +
				"First cue.\n\n" +
				"2\n" +
				"00:00:05,000 --> 00:00:07,000\n" +
				"Second cue.\n",
			want: "First cue.\n\nSecond cue.",
		},
		{
			name: "blank lines within subtitle text",
			input: "1\n" +
				"00:00:01,000 --> 00:00:04,000\n" +
				"Hello\n\nWorld\n\n" +
				"2\n" +
				"00:00:05,000 --> 00:00:07,000\n" +
				"Second cue.\n",
			want: "Hello\n\nWorld\n\nSecond cue.",
		},
		{
			name: "multiline cue",
			input: "1\n" +
				"00:00:01,000 --> 00:00:04,120\n" +
				"Hello, world.\n" +
				"This is a second line.\n",
			want: "Hello, world.\nThis is a second line.",
		},
		{
			name:  "numeric subtitle text",
			input: "1\n00:00:01,000 --> 00:00:04,120\n2\n",
			want:  "2",
		},
		{
			name: "UTF-8 BOM",
			input: "\xef\xbb\xbf1\n" +
				"00:00:01,000 --> 00:00:04,120\n" +
				"Subtitle text.\n",
			want: "Subtitle text.",
		},
		{
			name: "missing index",
			input: "00:00:01,000 --> 00:00:04,120\n" +
				"Subtitle without an index.\n",
			want: "Subtitle without an index.",
		},
		{
			name: "malformed index",
			input: "cue-one\n" +
				"00:00:01,000 --> 00:00:04,120\n" +
				"Subtitle with a malformed index.\n",
			want: "Subtitle with a malformed index.",
		},
		{
			name: "malformed index between cues",
			input: "1\n" +
				"00:00:01,000 --> 00:00:04,120\n" +
				"First cue.\n\n" +
				"cue-two\n" +
				"00:00:05,000 --> 00:00:07,000\n" +
				"Second cue.\n",
			want: "First cue.\n\nSecond cue.",
		},
		{
			name: "CRLF line endings",
			input: "1\r\n" +
				"00:00:01,000 --> 00:00:04,120\r\n" +
				"First line.\r\nSecond line.\r\n\r\n" +
				"2\r\n" +
				"00:00:05,000 --> 00:00:07,000\r\n" +
				"Second cue.\r\n",
			want: "First line.\nSecond line.\n\nSecond cue.",
		},
		{
			name:  "empty input",
			input: "",
			want:  "",
		},
		{
			name:  "whitespace input",
			input: "\r\n \n\t",
			want:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			filename := filepath.Join(t.TempDir(), "captions.srt")
			if err := os.WriteFile(filename, []byte(tt.input), 0o600); err != nil {
				t.Fatal(err)
			}

			got, err := (&srt.Codec{}).ReadFile(filename)
			if err != nil {
				t.Fatalf("ReadFile() error: %v", err)
			}
			if got != tt.want {
				t.Errorf("ReadFile() = %q, want %q", got, tt.want)
			}

			if strings.Contains(got, "00:00:") {
				t.Errorf("ReadFile() included timing metadata: %q", got)
			}
		})
	}
}

func TestReadFilePreservesNumericSubtitleTextBeforeNextCue(t *testing.T) {
	t.Parallel()

	input := "1\n" +
		"00:00:01,000 --> 00:00:04,000\n" +
		"The answer is:\n" +
		"42\n\n" +
		"2\n" +
		"00:00:05,000 --> 00:00:07,000\n" +
		"Next subtitle.\n"
	want := "The answer is:\n42\n\nNext subtitle."

	filename := filepath.Join(t.TempDir(), "numeric-subtitle.srt")
	if err := os.WriteFile(filename, []byte(input), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := (&srt.Codec{}).ReadFile(filename)
	if err != nil {
		t.Fatalf("ReadFile() error: %v", err)
	}
	if got != want {
		t.Errorf("ReadFile() = %q, want %q", got, want)
	}
}

func TestReadFilePreservesNumericSubtitleTextImmediatelyBeforeNextTimecode(t *testing.T) {
	t.Parallel()

	input := "1\n" +
		"00:00:01,000 --> 00:00:04,000\n" +
		"The answer is:\n" +
		"42\n" +
		"00:00:05,000 --> 00:00:07,000\n" +
		"Next subtitle.\n"
	want := "The answer is:\n42\n\nNext subtitle."

	filename := filepath.Join(t.TempDir(), "numeric-subtitle-before-timecode.srt")
	if err := os.WriteFile(filename, []byte(input), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := (&srt.Codec{}).ReadFile(filename)
	if err != nil {
		t.Fatalf("ReadFile() error: %v", err)
	}
	if got != want {
		t.Errorf("ReadFile() = %q, want %q", got, want)
	}
}

func TestReadFileMalformedInput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
	}{
		{
			name: "malformed timecode",
			input: "1\n" +
				"00:00:01.000 --> 00:00:04.120\n" +
				"Subtitle text.\n",
		},
		{
			name:  "missing timecode",
			input: "1\nSubtitle text.\n",
		},
		{
			name: "missing subtitle text",
			input: "1\n" +
				"00:00:01,000 --> 00:00:04,120\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			filename := filepath.Join(t.TempDir(), "malformed.srt")
			if err := os.WriteFile(filename, []byte(tt.input), 0o600); err != nil {
				t.Fatal(err)
			}

			_, err := (&srt.Codec{}).ReadFile(filename)
			if err == nil {
				t.Fatal("ReadFile() expected an error")
			}
			if !strings.HasPrefix(err.Error(), "unable to parse file "+filename+":") {
				t.Errorf("ReadFile() error = %q, want wrapped parse error for %q", err, filename)
			}
			if errors.Unwrap(err) == nil {
				t.Errorf("ReadFile() error = %q, want wrapped parse error", err)
			}
		})
	}
}

func TestReadFileUnreadable(t *testing.T) {
	t.Parallel()

	filename := filepath.Join(t.TempDir(), "missing.srt")
	_, err := (&srt.Codec{}).ReadFile(filename)
	if err == nil {
		t.Fatal("ReadFile() expected an error for an unreadable file")
	}
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("ReadFile() error = %v, want an error wrapping os.ErrNotExist", err)
	}
	if !strings.HasPrefix(err.Error(), "unable to read file "+filename+":") {
		t.Errorf("ReadFile() error = %q, want wrapped error for %q", err, filename)
	}
}

func TestReadFileLargeLine(t *testing.T) {
	t.Parallel()

	largeText := strings.Repeat("subtitle text ", 10_000)
	input := "1\n00:00:01,000 --> 00:00:04,120\n" + largeText + "\n"
	filename := filepath.Join(t.TempDir(), "large.srt")
	if err := os.WriteFile(filename, []byte(input), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := (&srt.Codec{}).ReadFile(filename)
	if err != nil {
		t.Fatalf("ReadFile() error: %v", err)
	}
	if got != largeText {
		t.Errorf("ReadFile() returned text with length %d, want %d", len(got), len(largeText))
	}
}
