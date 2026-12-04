package chatcmd

import (
	"os"
	"strings"
	"testing"
)

// TestLessChatCommandRemoved guards against the removed /less chat command being
// reintroduced: its plugin package must not exist and main must not import it.
func TestLessChatCommandRemoved(t *testing.T) {
	t.Parallel()

	const (
		lessDir    = "less"
		mainFile   = "../../../cmd/go-magnetar/main.go"
		lessImport = "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/less"
	)

	tests := []struct {
		name  string
		check func(t *testing.T)
	}{
		{
			name: "less plugin directory is absent",
			check: func(t *testing.T) {
				t.Helper()

				if _, err := os.Stat(lessDir); err == nil {
					t.Errorf("chatcmd/less plugin directory still exists")
				}
			},
		},
		{
			name: "main does not import less plugin",
			check: func(t *testing.T) {
				t.Helper()

				data, err := os.ReadFile(mainFile)
				if err != nil {
					t.Fatalf("read %s: %v", mainFile, err)
				}

				if strings.Contains(string(data), lessImport) {
					t.Errorf("main.go still imports chatcmd/less plugin")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tt.check(t)
		})
	}
}
