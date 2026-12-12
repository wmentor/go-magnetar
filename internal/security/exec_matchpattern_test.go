package security

import (
	"testing"
)

func TestExecGuard_matchPattern(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		pattern string
		cmdStr  string
		want    bool
	}{
		// Exact match cases
		{
			name:    "exact match - simple command",
			pattern: "ls",
			cmdStr:  "ls",
			want:    true,
		},
		{
			name:    "exact match - no match",
			pattern: "ls",
			cmdStr:  "cat",
			want:    false,
		},
		{
			name:    "exact match - command with args should not match",
			pattern: "ls",
			cmdStr:  "ls -la",
			want:    false,
		},

		// Wildcard "*" - matches everything
		{
			name:    "wildcard * matches anything",
			pattern: "*",
			cmdStr:  "rm -rf /tmp",
			want:    true,
		},
		{
			name:    "wildcard * matches simple command",
			pattern: "*",
			cmdStr:  "ls",
			want:    true,
		},
		{
			name:    "wildcard * matches command with path",
			pattern: "*",
			cmdStr:  "cat /home/user/file.txt",
			want:    true,
		},

		// "cmd *" pattern - matches cmd with any arguments
		{
			name:    "cmd * matches cmd with simple args",
			pattern: "ls *",
			cmdStr:  "ls -la",
			want:    true,
		},
		{
			name:    "cmd * matches cmd with path args - CRITICAL BUG FIX",
			pattern: "rm *",
			cmdStr:  "rm -rf /tmp",
			want:    true,
		},
		{
			name:    "cmd * matches cmd with multiple path args",
			pattern: "ls *",
			cmdStr:  "ls /home/user",
			want:    true,
		},
		{
			name:    "cmd * matches cmd with complex args",
			pattern: "rm *",
			cmdStr:  "rm -rf /home/user/documents",
			want:    true,
		},
		{
			name:    "cmd * matches cmd without args",
			pattern: "ls *",
			cmdStr:  "ls",
			want:    true,
		},
		{
			name:    "cmd * does not match different command",
			pattern: "ls *",
			cmdStr:  "cat file.txt",
			want:    false,
		},
		{
			name:    "sudo * matches sudo with path",
			pattern: "sudo *",
			cmdStr:  "sudo rm -rf /",
			want:    true,
		},
		{
			name:    "sudo * matches sudo with complex command",
			pattern: "sudo *",
			cmdStr:  "sudo apt install package",
			want:    true,
		},

		// "* suffix" pattern - matches anything ending with suffix
		{
			name:    "* suffix matches command ending with suffix",
			pattern: "* test",
			cmdStr:  "grep test",
			want:    true,
		},
		{
			name:    "* suffix matches exact suffix",
			pattern: "* test",
			cmdStr:  "test",
			want:    true,
		},
		{
			name:    "* suffix does not match different ending",
			pattern: "* test",
			cmdStr:  "grep pattern",
			want:    false,
		},

		// "prefix * suffix" pattern
		{
			name:    "prefix * suffix matches",
			pattern: "echo * done",
			cmdStr:  "echo hello world done",
			want:    true,
		},
		{
			name:    "prefix * suffix does not match wrong prefix",
			pattern: "echo * done",
			cmdStr:  "cat hello world done",
			want:    false,
		},
		{
			name:    "prefix * suffix does not match wrong suffix",
			pattern: "echo * done",
			cmdStr:  "echo hello world finished",
			want:    false,
		},

		// No wildcard - exact match only
		{
			name:    "no wildcard exact match",
			pattern: "ls -la",
			cmdStr:  "ls -la",
			want:    true,
		},
		{
			name:    "no wildcard no match",
			pattern: "ls -la",
			cmdStr:  "ls -l",
			want:    false,
		},

		// Edge cases
		{
			name:    "empty pattern and command",
			pattern: "",
			cmdStr:  "",
			want:    true,
		},
		{
			name:    "empty pattern no match",
			pattern: "",
			cmdStr:  "ls",
			want:    false,
		},
		{
			name:    "empty command no match",
			pattern: "ls",
			cmdStr:  "",
			want:    false,
		},
		{
			name:    "pattern with multiple spaces",
			pattern: "ls  *",
			cmdStr:  "ls  -la",
			want:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Helper()

			g := &ExecGuard{}
			got := g.matchPattern(tt.pattern, tt.cmdStr)
			if got != tt.want {
				t.Errorf("matchPattern(%q, %q) = %v, want %v", tt.pattern, tt.cmdStr, got, tt.want)
			}
		})
	}
}

// TestExecGuard_matchPattern_SecurityScenarios tests real-world security scenarios
// that were broken with filepath.Match
func TestExecGuard_matchPattern_SecurityScenarios(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		pattern string
		cmdStr  string
		want    bool
		desc    string
	}{
		{
			name:    "block rm -rf /tmp",
			pattern: "rm *",
			cmdStr:  "rm -rf /tmp",
			want:    true,
			desc:    "CRITICAL: filepath.Match failed this - * couldn't match across /",
		},
		{
			name:    "block rm -rf /",
			pattern: "rm *",
			cmdStr:  "rm -rf /",
			want:    true,
			desc:    "CRITICAL: Must block dangerous rm commands",
		},
		{
			name:    "block ls /home",
			pattern: "ls *",
			cmdStr:  "ls /home",
			want:    true,
			desc:    "CRITICAL: filepath.Match failed this - * couldn't match across /",
		},
		{
			name:    "block sudo apt install",
			pattern: "sudo *",
			cmdStr:  "sudo apt install",
			want:    true,
			desc:    "Must block sudo commands",
		},
		{
			name:    "block chmod 777 /etc/passwd",
			pattern: "chmod *",
			cmdStr:  "chmod 777 /etc/passwd",
			want:    true,
			desc:    "CRITICAL: Must block dangerous chmod commands",
		},
		{
			name:    "allow ls -la (no path)",
			pattern: "ls *",
			cmdStr:  "ls -la",
			want:    true,
			desc:    "Should allow ls with flags but no paths",
		},
		{
			name:    "block cat /etc/shadow",
			pattern: "cat *",
			cmdStr:  "cat /etc/shadow",
			want:    true,
			desc:    "CRITICAL: Must block reading sensitive files",
		},
		{
			name:    "block mv file /etc/",
			pattern: "mv *",
			cmdStr:  "mv file /etc/",
			want:    true,
			desc:    "Must block moving files to system directories",
		},
		{
			name:    "block cp file /root/",
			pattern: "cp *",
			cmdStr:  "cp file /root/",
			want:    true,
			desc:    "Must block copying to root directory",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Helper()

			g := &ExecGuard{}
			got := g.matchPattern(tt.pattern, tt.cmdStr)
			if got != tt.want {
				t.Errorf("matchPattern(%q, %q) = %v, want %v\nDescription: %s",
					tt.pattern, tt.cmdStr, got, tt.want, tt.desc)
			}
		})
	}
}
