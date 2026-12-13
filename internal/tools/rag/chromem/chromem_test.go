package chromem_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/wmentor/go-magnetar/internal/tools/rag/chromem"
)

func TestParseDataDir(t *testing.T) {
	t.Parallel()

	homeDir, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("Failed to get home dir: %v", err)
	}

	absolute := filepath.Join(t.TempDir(), "chromem-data")

	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{
			name:    "empty data dir",
			input:   "",
			wantErr: true,
		},
		{
			name:  "leading tilde",
			input: "~/.go-magnetar/store",
			want:  filepath.Join(homeDir, ".go-magnetar/store"),
		},
		{
			name:  "bare tilde",
			input: "~",
			want:  homeDir,
		},
		{
			name:  "absolute path",
			input: absolute,
			want:  absolute,
		},
		{
			name:  "tilde in the middle is not expanded",
			input: "/var/~/data",
			want:  "/var/~/data",
		},
		{
			name:  "relative path without tilde",
			input: "data/chromem",
			want:  "data/chromem",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := chromem.ParseDataDir(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseDataDir(%q) expected error, got nil", tt.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseDataDir(%q) error = %v", tt.input, err)
			}
			if got != tt.want {
				t.Errorf("ParseDataDir(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestParseDataDirHomeUnset(t *testing.T) {
	t.Setenv("HOME", "")

	if _, err := chromem.ParseDataDir("~/data"); err == nil {
		t.Error("ParseDataDir() should return error when the home directory cannot be resolved")
	}
}

func TestPreview(t *testing.T) {
	t.Parallel()

	t.Run("short string", func(t *testing.T) {
		t.Parallel()
		result := chromem.Preview("hello", 10)
		if result != "hello" {
			t.Errorf("Preview() = %q, want %q", result, "hello")
		}
	})

	t.Run("exact length", func(t *testing.T) {
		t.Parallel()
		result := chromem.Preview("hello", 5)
		if result != "hello" {
			t.Errorf("Preview() = %q, want %q", result, "hello")
		}
	})

	t.Run("truncated", func(t *testing.T) {
		t.Parallel()
		result := chromem.Preview("hello world", 5)
		if result != "hello…" {
			t.Errorf("Preview() = %q, want %q", result, "hello…")
		}
	})

	t.Run("unicode string", func(t *testing.T) {
		t.Parallel()
		result := chromem.Preview("Привет мир", 6)
		expected := "Привет…"
		if result != expected {
			t.Errorf("Preview() = %q, want %q", result, expected)
		}
	})
}

func TestCosineSimilarity(t *testing.T) {
	t.Parallel()

	t.Run("parallel vectors", func(t *testing.T) {
		t.Parallel()
		a := []float32{1, 0}
		b := []float32{1, 0}
		result := chromem.CosineSimilarity(a, b)
		if result != 1.0 {
			t.Errorf("CosineSimilarity() = %v, want 1.0", result)
		}
	})

	t.Run("orthogonal vectors", func(t *testing.T) {
		t.Parallel()
		a := []float32{1, 0}
		b := []float32{0, 1}
		result := chromem.CosineSimilarity(a, b)
		if result != 0 {
			t.Errorf("CosineSimilarity() = %v, want 0", result)
		}
	})

	t.Run("opposite vectors", func(t *testing.T) {
		t.Parallel()
		a := []float32{1, 0}
		b := []float32{-1, 0}
		result := chromem.CosineSimilarity(a, b)
		if result != -1 {
			t.Errorf("CosineSimilarity() = %v, want -1", result)
		}
	})

	t.Run("different lengths", func(t *testing.T) {
		t.Parallel()
		a := []float32{1, 0}
		b := []float32{1}
		result := chromem.CosineSimilarity(a, b)
		if result != 0 {
			t.Errorf("CosineSimilarity() = %v, want 0", result)
		}
	})

	t.Run("empty vectors", func(t *testing.T) {
		t.Parallel()
		a := []float32{}
		b := []float32{}
		result := chromem.CosineSimilarity(a, b)
		if result != 0 {
			t.Errorf("CosineSimilarity() = %v, want 0", result)
		}
	})

	t.Run("zero vectors", func(t *testing.T) {
		t.Parallel()
		a := []float32{0, 0}
		b := []float32{0, 0}
		result := chromem.CosineSimilarity(a, b)
		if result != 0 {
			t.Errorf("CosineSimilarity() = %v, want 0", result)
		}
	})

	t.Run("3D vectors", func(t *testing.T) {
		t.Parallel()
		a := []float32{1, 1, 1}
		b := []float32{1, 1, 1}
		result := chromem.CosineSimilarity(a, b)
		expected := float32(1.0)
		if result != expected {
			t.Errorf("CosineSimilarity() = %v, want %v", result, expected)
		}
	})

	t.Run("unit vectors", func(t *testing.T) {
		t.Parallel()
		a := []float32{1, 0}
		b := []float32{0.70710677, 0.70710677}
		result := chromem.CosineSimilarity(a, b)
		expected := float32(0.70710677)
		if result != expected {
			t.Errorf("CosineSimilarity() = %v, want %v", result, expected)
		}
	})
}
