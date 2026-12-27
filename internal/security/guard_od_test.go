package security

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The shipped guard and the template copied on first run must stay the same.
func TestShippedGuardAllowsReadOnlyCommands(t *testing.T) {
	t.Parallel()

	repo := filepath.Join("..", "..")
	shippedPath := filepath.Join(repo, "configs", "plugins", "guard.yml")
	templatePath := filepath.Join(repo, "internal", "template", "templates", "plugins", "guard.yml")

	shipped, err := os.ReadFile(shippedPath)
	if err != nil {
		t.Fatalf("read shipped guard: %v", err)
	}
	template, err := os.ReadFile(templatePath)
	if err != nil {
		t.Fatalf("read guard template: %v", err)
	}
	if !bytes.Equal(shipped, template) {
		t.Fatal("configs/plugins/guard.yml and the embedded template differ")
	}

	var doc struct {
		Guard struct {
			Exec map[string]string `yaml:"exec"`
		} `yaml:"guard"`
	}
	if err := yaml.Unmarshal(shipped, &doc); err != nil {
		t.Fatalf("parse guard: %v", err)
	}
	guard := NewExecGuard(&mockConfig{
		mapValues: map[string]map[string]string{
			"guard.exec": doc.Guard.Exec,
		},
		boolValues: map[string]bool{
			"guard.enable": true,
		},
	})
	// No ask callback: a command that matches no rule is forbidden.
	tests := []struct {
		pattern string
		command string
	}{
		{"od *", "od -A x -t x1z file.bin"},
		{"whois *", "whois example.com"},
		{"nslookup *", "nslookup example.com"},
		{"dig *", "dig example.com MX"},
	}
	for _, tt := range tests {
		t.Run(tt.pattern, func(t *testing.T) {
			t.Parallel()
			if got := doc.Guard.Exec[tt.pattern]; got != "ro" {
				t.Fatalf("exec[%q] = %q, want ro", tt.pattern, got)
			}
			if err := guard.Check(t.Context(), tt.command, true); err != nil {
				t.Fatalf("Check(%q) in read-only mode = %v, want nil", tt.command, err)
			}
		})
	}
}
