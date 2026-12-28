package agent

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

func TestLoadProjectContextCases(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		files       map[string][]byte
		nilRoot     bool
		wantName    string
		wantContent []byte
		wantOK      bool
	}{
		{
			name:    "nil root",
			nilRoot: true,
		},
		{
			name:  "missing context files",
			files: map[string][]byte{},
		},
		{
			name: "AGENTS.md exists",
			files: map[string][]byte{
				"AGENTS.md": []byte("Project instructions\n"),
			},
			wantName:    "AGENTS.md",
			wantContent: []byte("Project instructions\n"),
			wantOK:      true,
		},
		{
			name: "CLAUDE.md fallback",
			files: map[string][]byte{
				"CLAUDE.md": []byte("Claude instructions\n"),
			},
			wantName:    "CLAUDE.md",
			wantContent: []byte("Claude instructions\n"),
			wantOK:      true,
		},
		{
			name: "GEMINI.md fallback",
			files: map[string][]byte{
				"GEMINI.md": []byte("Gemini instructions\n"),
			},
			wantName:    "GEMINI.md",
			wantContent: []byte("Gemini instructions\n"),
			wantOK:      true,
		},
		{
			name: "AGENTS.md takes priority when both files exist",
			files: map[string][]byte{
				"AGENTS.md": []byte("Preferred instructions"),
				"CLAUDE.md": []byte("Fallback instructions"),
			},
			wantName:    "AGENTS.md",
			wantContent: []byte("Preferred instructions"),
			wantOK:      true,
		},
		{
			name: "CLAUDE.md takes priority over GEMINI.md",
			files: map[string][]byte{
				"CLAUDE.md": []byte("Preferred instructions"),
				"GEMINI.md": []byte("Fallback instructions"),
			},
			wantName:    "CLAUDE.md",
			wantContent: []byte("Preferred instructions"),
			wantOK:      true,
		},
		{
			name: "empty AGENTS.md content",
			files: map[string][]byte{
				"AGENTS.md": {},
			},
			wantName:    "AGENTS.md",
			wantContent: []byte{},
			wantOK:      true,
		},
		{
			name: "non-empty content is preserved exactly",
			files: map[string][]byte{
				"AGENTS.md": []byte("# Instructions\nKeep trailing spaces.  \n\n"),
			},
			wantName:    "AGENTS.md",
			wantContent: []byte("# Instructions\nKeep trailing spaces.  \n\n"),
			wantOK:      true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			var root plugin.FileGuard
			if !tt.nilRoot {
				dir := t.TempDir()
				for name, content := range tt.files {
					if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
						t.Fatalf("write %s: %v", name, err)
					}
				}

				r, err := os.OpenRoot(dir)
				if err != nil {
					t.Fatalf("open root: %v", err)
				}
				root = r
				t.Cleanup(func() {
					if err := r.Close(); err != nil {
						t.Errorf("close root: %v", err)
					}
				})
			}

			gotName, gotContent, gotOK := loadProjectContext(root)
			if gotName != tt.wantName {
				t.Errorf("filename = %q, want %q", gotName, tt.wantName)
			}
			if !bytes.Equal(gotContent, tt.wantContent) {
				t.Errorf("content = %q, want %q", gotContent, tt.wantContent)
			}
			if gotOK != tt.wantOK {
				t.Errorf("success = %t, want %t", gotOK, tt.wantOK)
			}
		})
	}
}
