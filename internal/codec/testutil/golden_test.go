package testutil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalize(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		desc     string
		input    string
		expected string
	}{
		{
			desc:     "LF stays as it is",
			input:    "one\ntwo\n",
			expected: "one\ntwo\n",
		},
		{
			desc:     "CRLF becomes LF",
			input:    "one\r\ntwo\r\n",
			expected: "one\ntwo\n",
		},
		{
			desc:     "a lone CR is dropped too",
			input:    "one\rtwo",
			expected: "onetwo",
		},
		{
			desc:     "empty",
			input:    "",
			expected: "",
		},
	}

	for _, test := range testCases {
		t.Run(test.desc, func(t *testing.T) {
			t.Parallel()

			if result := Normalize(test.input); result != test.expected {
				t.Fatalf("Normalize(%q) = %q, want %q", test.input, result, test.expected)
			}
		})
	}
}

func TestReadFile_strips_crlf(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "golden.md")

	err := os.WriteFile(path, []byte("one\r\ntwo\r\n"), 0o600)
	if err != nil {
		t.Fatalf("write %q: %v", path, err)
	}

	content, err := ReadFile(path)
	if err != nil {
		t.Fatalf("read %q: %v", path, err)
	}

	if content != "one\ntwo\n" {
		t.Fatalf("ReadFile(%q) = %q, want %q", path, content, "one\ntwo\n")
	}
}

func TestReadFile_missing_file(t *testing.T) {
	t.Parallel()

	_, err := ReadFile(filepath.Join(t.TempDir(), "absent.md"))
	if err == nil {
		t.Fatal("ReadFile() error = nil, want an error")
	}
}
