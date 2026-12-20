package grep

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/tools"
)

// engines returns the search programs that are installed: grep, and rg when present.
func engines(t *testing.T) map[string]bool {
	t.Helper()

	found := map[string]bool{}
	if _, err := exec.LookPath("grep"); err == nil {
		found["grep"] = false
	}
	if _, err := exec.LookPath("rg"); err == nil {
		found["rg"] = true
	}
	if len(found) == 0 {
		t.Skip("neither grep nor rg is installed")
	}
	return found
}

func TestPatternStartingWithDashIsNotAnOption(t *testing.T) {
	for name, useRg := range engines(t) {
		t.Run(name, func(t *testing.T) {
			g, rootFS := newTestTools(t, false)
			g.useRg = useRg
			if err := rootFS.WriteFile("notes.txt", []byte("run it with -v to see more\nplain line\n"), 0o644); err != nil {
				t.Fatal(err)
			}

			for _, pattern := range []string{"-v", "--version", "--pre=/bin/true"} {
				result, err := g.Exec(t.Context(), &SystemGrepParams{Filename: "notes.txt", Pattern: pattern})
				if err != nil {
					t.Fatalf("pattern %q: Exec() failed: %v", pattern, err)
				}
				got := parseResult(t, result).Result

				if pattern == "-v" {
					if !strings.Contains(got, "run it with -v to see more") || strings.Contains(got, "plain line") {
						t.Errorf("pattern %q should match only the line that contains it, got %q", pattern, got)
					}
					continue
				}
				if got != "No match found" {
					t.Errorf("pattern %q should be searched for, not run as an option, got %q", pattern, got)
				}
			}
		})
	}
}

func TestFilenameStartingWithDashIsNotAnOption(t *testing.T) {
	for name, useRg := range engines(t) {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "-notes.txt"), []byte("needle in a haystack\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Chdir(dir)

			// without a sandbox root the file name is used as it is
			g := New(nil, printer.GetDefault(), nil)
			g.useRg = useRg

			result, err := g.Exec(t.Context(), &SystemGrepParams{Filename: "-notes.txt", Pattern: "needle"})
			if err != nil {
				t.Fatalf("Exec() failed: %v", err)
			}
			resp := parseResult(t, result)

			if resp.Status != tools.StatusOK || !strings.Contains(resp.Result, "needle in a haystack") {
				t.Errorf("got %+v, want the matching line", resp)
			}
		})
	}
}
