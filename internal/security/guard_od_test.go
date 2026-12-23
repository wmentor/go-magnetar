package security

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The shipped guard and the template copied on first run must stay the same.
// od dumps bytes and does not write them, so it belongs with hexdump.
func TestShippedGuardAllowsOdAsReadOnly(t *testing.T) {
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
	if got := doc.Guard.Exec["od *"]; got != "ro" {
		t.Fatalf(`exec["od *"] = %q, want "ro"`, got)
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
	const command = "od -A x -t x1z file.bin"
	if err := guard.Check(context.Background(), command, true); err != nil {
		t.Fatalf("Check(%q) in read-only mode = %v, want nil", command, err)
	}
}
