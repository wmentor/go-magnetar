package cmd

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestReadFileInput(t *testing.T) {
	t.Parallel()

	t.Run("reads stdin when filename is dash", func(t *testing.T) {
		got, err := readFileInput("-", strings.NewReader("from stdin"))
		if err != nil {
			t.Fatalf("readFileInput returned error: %v", err)
		}
		if string(got) != "from stdin" {
			t.Fatalf("readFileInput = %q, want %q", got, "from stdin")
		}
	})

	t.Run("reads named file", func(t *testing.T) {
		path := filepath.Join("testdata", "prompt.txt")

		got, err := readFileInput(path, strings.NewReader("ignored stdin"))
		if err != nil {
			t.Fatalf("readFileInput returned error: %v", err)
		}
		if string(got) != "from file\n" {
			t.Fatalf("readFileInput = %q, want %q", got, "from file\n")
		}
	})
}

func TestVersionString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		wantPrefix string
		wantExtra  bool
	}{
		{
			name:       "has application name prefix and a version",
			wantPrefix: "go-magnetar ",
			wantExtra:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := versionString()
			if !strings.HasPrefix(got, tt.wantPrefix) {
				t.Fatalf("versionString() = %q, want prefix %q", got, tt.wantPrefix)
			}
			if tt.wantExtra && strings.TrimSpace(strings.TrimPrefix(got, tt.wantPrefix)) == "" {
				t.Fatalf("versionString() = %q, want a non-empty version", got)
			}
		})
	}
}
