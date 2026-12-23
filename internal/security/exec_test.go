package security

import (
	"context"
	"errors"
	"testing"
)

func TestNewExecGuard(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		ruleMap   map[string]string
		wantCount int
	}{
		{
			name:      "empty config",
			ruleMap:   nil,
			wantCount: 0,
		},
		{
			name:      "single rule",
			ruleMap:   map[string]string{"ls": "rw"},
			wantCount: 1,
		},
		{
			name: "multiple rules sorted by length",
			ruleMap: map[string]string{
				"ls":     "rw",
				"rm *":   "deny",
				"sudo *": "deny",
			},
			wantCount: 3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Helper()

			cfg := &mockConfig{
				mapValues: map[string]map[string]string{
					"guard.exec": tt.ruleMap,
				},
				boolValues: map[string]bool{
					"guard.enable": true,
				},
			}

			guard := NewExecGuard(cfg)
			if len(guard.rules) != tt.wantCount {
				t.Errorf("NewExecGuard() rules count = %d, want %d", len(guard.rules), tt.wantCount)
			}
		})
	}
}

func TestExecGuard_Check(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		rules      map[string]string
		command    string
		isReadonly bool
		askFunc    func(context.Context, string, string) bool
		wantErr    error
	}{
		{
			name:    "no rules - all allowed",
			rules:   nil,
			command: "rm -rf /",
			wantErr: nil,
		},
		{
			name: "exact match allowed",
			rules: map[string]string{
				"ls": "rw",
			},
			command: "ls",
			wantErr: nil,
		},
		{
			name: "unmatched command forbidden without askFunc",
			rules: map[string]string{
				"ls": "rw",
			},
			command: "ls -la",
			wantErr: ErrForbidden,
		},
		{
			name: "wildcard match allowed",
			rules: map[string]string{
				"ls *": "rw",
			},
			command: "ls -la",
			wantErr: nil,
		},
		{
			name: "wildcard match forbidden",
			rules: map[string]string{
				"rm *": "deny",
			},
			command: "rm -rf /tmp",
			wantErr: ErrForbidden,
		},
		{
			name: "ro mode - allowed when readonly",
			rules: map[string]string{
				"cat *": "ro",
			},
			command:    "cat file.txt",
			isReadonly: true,
			wantErr:    nil,
		},
		{
			name: "ro mode - allowed when not readonly",
			rules: map[string]string{
				"cat *": "ro",
			},
			command:    "cat file.txt",
			isReadonly: false,
			wantErr:    nil,
		},
		{
			name: "gosec allowed as read-only",
			rules: map[string]string{
				"gosec *": "ro",
			},
			command:    "gosec ./...",
			isReadonly: true,
			wantErr:    nil,
		},
		{
			name: "rw mode - forbidden when readonly",
			rules: map[string]string{
				"ls *": "rw",
			},
			command:    "ls -la",
			isReadonly: true,
			wantErr:    ErrForbidden,
		},
		{
			name: "rw mode - allowed when not readonly",
			rules: map[string]string{
				"ls *": "rw",
			},
			command:    "ls -la",
			isReadonly: false,
			wantErr:    nil,
		},
		{
			name: "ask mode - callback returns true",
			rules: map[string]string{
				"rm *": "ask",
			},
			command: "rm file.txt",
			askFunc: func(_ context.Context, cmd, reason string) bool { return true },
			wantErr: nil,
		},
		{
			name: "ask mode - callback returns false",
			rules: map[string]string{
				"rm *": "ask",
			},
			command: "rm file.txt",
			askFunc: func(_ context.Context, cmd, reason string) bool { return false },
			wantErr: ErrForbidden,
		},
		{
			name: "ask mode - no callback",
			rules: map[string]string{
				"rm *": "ask",
			},
			command: "rm file.txt",
			askFunc: nil,
			wantErr: ErrForbidden,
		},
		{
			name: "compound command - all allowed",
			rules: map[string]string{
				"ls *":   "rw",
				"echo *": "rw",
			},
			command: "ls -la && echo done",
			wantErr: nil,
		},
		{
			name: "compound command - one forbidden",
			rules: map[string]string{
				"ls *": "rw",
				"rm *": "deny",
			},
			command: "ls -la && rm -rf /tmp",
			wantErr: ErrForbidden,
		},
		{
			name: "specificity - longer pattern wins",
			rules: map[string]string{
				"*":    "deny",
				"ls *": "rw",
			},
			command: "ls -la",
			wantErr: nil,
		},
		{
			name: "specificity - same length, no wildcard wins",
			rules: map[string]string{
				"ls": "rw",
				"l*": "deny",
			},
			command: "ls",
			wantErr: nil,
		},
		{
			name: "unmatched command forbidden without askFunc",
			rules: map[string]string{
				"ls": "rw",
			},
			command: "echo hello",
			wantErr: ErrForbidden,
		},
		{
			name: "empty command",
			rules: map[string]string{
				"ls": "rw",
			},
			command: "",
			wantErr: nil,
		},
		{
			name: "pipe command",
			rules: map[string]string{
				"ls *":   "rw",
				"grep *": "rw",
			},
			command: "ls -la | grep test",
			wantErr: nil,
		},
		{
			name: "if statement",
			rules: map[string]string{
				"ls":     "rw",
				"echo *": "rw",
			},
			command: "if ls; then echo ok; fi",
			wantErr: nil,
		},
		{
			name: "if statement with forbidden",
			rules: map[string]string{
				"ls":   "rw",
				"rm *": "deny",
			},
			command: "if ls; then rm -rf /tmp; fi",
			wantErr: ErrForbidden,
		},
		{
			name: "while loop",
			rules: map[string]string{
				"ls":     "rw",
				"echo *": "rw",
			},
			command: "while ls; do echo test; done",
			wantErr: nil,
		},
		{
			name: "for loop",
			rules: map[string]string{
				"echo *": "rw",
			},
			command: "for i in 1 2 3; do echo $i; done",
			wantErr: nil,
		},
		{
			name: "case statement",
			rules: map[string]string{
				"echo *": "rw",
			},
			command: "case x in x) echo match;; esac",
			wantErr: nil,
		},
		{
			name: "subshell",
			rules: map[string]string{
				"ls": "rw",
			},
			command: "(ls)",
			wantErr: nil,
		},
		{
			name: "block",
			rules: map[string]string{
				"ls": "rw",
			},
			command: "{ ls; }",
			wantErr: nil,
		},
		{
			name: "variable assignment",
			rules: map[string]string{
				"ls": "rw",
			},
			command: "VAR=value",
			wantErr: nil,
		},
		{
			name: "arithmetic",
			rules: map[string]string{
				"ls": "rw",
			},
			command: "((1 + 2))",
			wantErr: nil,
		},
		{
			name: "test command",
			rules: map[string]string{
				"ls": "rw",
			},
			command: "[ -f file ]",
			wantErr: nil,
		},
		{
			name: "or operator",
			rules: map[string]string{
				"ls":     "rw",
				"echo *": "rw",
			},
			command: "ls || echo failed",
			wantErr: nil,
		},
		{
			name: "or operator with forbidden",
			rules: map[string]string{
				"ls":   "rw",
				"rm *": "deny",
			},
			command: "ls || rm -rf /tmp",
			wantErr: ErrForbidden,
		},
		{
			name: "pipe with dangerous command - blocked",
			rules: map[string]string{
				"ls *": "rw",
				"rm *": "deny",
			},
			command: "ls | rm -rf /",
			wantErr: ErrForbidden,
		},
		{
			name: "pipe with sudo - blocked",
			rules: map[string]string{
				"cat *":  "rw",
				"sudo *": "deny",
			},
			command: "cat file | sudo rm /",
			wantErr: ErrForbidden,
		},
		{
			name: "pipe with path arguments - blocked",
			rules: map[string]string{
				"echo *": "rw",
				"rm *":   "deny",
			},
			command: "echo test | rm -rf /home/user",
			wantErr: ErrForbidden,
		},
		{
			name: "multiple pipes - all allowed",
			rules: map[string]string{
				"ls *":   "rw",
				"grep *": "rw",
				"wc *":   "rw",
			},
			command: "ls -la | grep test | wc -l",
			wantErr: nil,
		},
		{
			name: "multiple pipes - one blocked",
			rules: map[string]string{
				"ls *":   "rw",
				"grep *": "rw",
				"sudo *": "deny",
			},
			command: "ls -la | grep test | sudo rm -rf /",
			wantErr: ErrForbidden,
		},
		{
			name: "pipeline - multiple dangerous commands",
			rules: map[string]string{
				"ls *":   "rw",
				"rm *":   "deny",
				"sudo *": "deny",
			},
			command: "ls | rm -rf / | sudo apt install",
			wantErr: ErrForbidden,
		},
		// Output redirection detection in readonly mode
		{
			name: "readonly - output redirection > forbidden",
			rules: map[string]string{
				"echo *": "ro",
			},
			command:    "echo hello > /tmp/out",
			isReadonly: true,
			wantErr:    ErrForbidden,
		},
		{
			name: "readonly - output redirection >> forbidden",
			rules: map[string]string{
				"echo *": "ro",
			},
			command:    "echo hello >> /tmp/out",
			isReadonly: true,
			wantErr:    ErrForbidden,
		},
		{
			name: "readonly - stderr redirection 2> forbidden",
			rules: map[string]string{
				"echo *": "ro",
			},
			command:    "echo hello 2> /tmp/err",
			isReadonly: true,
			wantErr:    ErrForbidden,
		},
		{
			name: "readonly - redirect all &> forbidden",
			rules: map[string]string{
				"echo *": "ro",
			},
			command:    "echo hello &> /tmp/all",
			isReadonly: true,
			wantErr:    ErrForbidden,
		},
		{
			name: "readonly - append all &>> forbidden",
			rules: map[string]string{
				"echo *": "ro",
			},
			command:    "echo hello &>> /tmp/all",
			isReadonly: true,
			wantErr:    ErrForbidden,
		},
		{
			name: "readonly - input redirection < allowed",
			rules: map[string]string{
				"cat *": "ro",
			},
			command:    "cat < /tmp/input",
			isReadonly: true,
			wantErr:    nil,
		},
		{
			name: "non-readonly - output redirection > allowed",
			rules: map[string]string{
				"echo *": "rw",
			},
			command:    "echo hello > /tmp/out",
			isReadonly: false,
			wantErr:    nil,
		},
		{
			name: "readonly - pipe with redirection forbidden",
			rules: map[string]string{
				"ls *":   "ro",
				"grep *": "ro",
			},
			command:    "ls | grep foo > /tmp/out",
			isReadonly: true,
			wantErr:    ErrForbidden,
		},
		{
			name: "readonly - compound with redirection forbidden",
			rules: map[string]string{
				"echo *": "ro",
				"ls":     "ro",
			},
			command:    "echo hello > /tmp/out && ls",
			isReadonly: true,
			wantErr:    ErrForbidden,
		},
		{
			name: "readonly - noclobber override >| forbidden",
			rules: map[string]string{
				"echo *": "ro",
			},
			command:    "echo hello >| /tmp/out",
			isReadonly: true,
			wantErr:    ErrForbidden,
		},
		{
			name: "readonly - >& with file path forbidden",
			rules: map[string]string{
				"echo *": "ro",
			},
			command:    "echo hello >& /tmp/file",
			isReadonly: true,
			wantErr:    ErrForbidden,
		},
		{
			name: "readonly - >& with fd number allowed",
			rules: map[string]string{
				"echo *": "ro",
			},
			command:    "echo hello >&2",
			isReadonly: true,
			wantErr:    nil,
		},
		{
			name: "readonly - 2>&1 fd duplication allowed",
			rules: map[string]string{
				"echo *": "ro",
			},
			command:    "echo hello 2>&1",
			isReadonly: true,
			wantErr:    nil,
		},
		// <> operator must be blocked (read-write open)
		{
			name: "readonly - read-write redirection <> forbidden",
			rules: map[string]string{
				"echo *": "ro",
			},
			command:    "echo hello <> /tmp/file",
			isReadonly: true,
			wantErr:    ErrForbidden,
		},
		// >&- closes fd (safe, should be allowed)
		{
			name: "readonly - close fd >&- allowed",
			rules: map[string]string{
				"echo *": "ro",
			},
			command:    "echo hello >&-",
			isReadonly: true,
			wantErr:    nil,
		},
		// Subshell with redirection
		{
			name: "readonly - subshell with redirection forbidden",
			rules: map[string]string{
				"ls": "ro",
			},
			command:    "(ls) > /tmp/out",
			isReadonly: true,
			wantErr:    ErrForbidden,
		},
		// Block with redirection
		{
			name: "readonly - block with redirection forbidden",
			rules: map[string]string{
				"ls": "ro",
			},
			command:    "{ ls; } > /tmp/out",
			isReadonly: true,
			wantErr:    ErrForbidden,
		},
		// Numbered fd write
		{
			name: "readonly - numbered fd write 3> forbidden",
			rules: map[string]string{
				"echo *": "ro",
			},
			command:    "echo hello 3> /tmp/file",
			isReadonly: true,
			wantErr:    ErrForbidden,
		},
		// Multiple redirections
		{
			name: "readonly - multiple redirections forbidden",
			rules: map[string]string{
				"echo *": "ro",
			},
			command:    "echo hello > /tmp/out 2> /tmp/err",
			isReadonly: true,
			wantErr:    ErrForbidden,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Helper()

			cfg := &mockConfig{
				mapValues: map[string]map[string]string{
					"guard.exec": tt.rules,
				},
				boolValues: map[string]bool{
					"guard.enable": true,
				},
			}

			guard := NewExecGuard(cfg)
			if tt.askFunc != nil {
				guard.SetAskFunc(tt.askFunc)
			}

			err := guard.Check(context.Background(), tt.command, tt.isReadonly)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Check(%q) error = %v, want %v", tt.command, err, tt.wantErr)
			}
		})
	}
}

func TestExecGuard_Specificity(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		rules   map[string]string
		command string
		wantErr error
	}{
		{
			name: "longer pattern wins",
			rules: map[string]string{
				"*":    "deny",
				"ls *": "rw",
			},
			command: "ls -la",
			wantErr: nil,
		},
		{
			name: "same length - no wildcard wins",
			rules: map[string]string{
				"ls": "rw",
				"l*": "deny",
			},
			command: "ls",
			wantErr: nil,
		},
		{
			name: "multiple specific patterns",
			rules: map[string]string{
				"*":      "deny",
				"ls *":   "rw",
				"ls -la": "deny",
			},
			command: "ls -la",
			wantErr: ErrForbidden,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Helper()

			cfg := &mockConfig{
				mapValues: map[string]map[string]string{
					"guard.exec": tt.rules,
				},
				boolValues: map[string]bool{
					"guard.enable": true,
				},
			}

			guard := NewExecGuard(cfg)
			err := guard.Check(context.Background(), tt.command, false)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Check(%q) error = %v, want %v", tt.command, err, tt.wantErr)
			}
		})
	}
}

func TestExecGuard_AskFunc(t *testing.T) {
	t.Parallel()

	t.Run("ask callback invoked", func(t *testing.T) {
		t.Parallel()
		t.Helper()

		cfg := &mockConfig{
			mapValues: map[string]map[string]string{
				"guard.exec": {"rm *": "ask"},
			},
			boolValues: map[string]bool{
				"guard.enable": true,
			},
		}

		guard := NewExecGuard(cfg)

		askCalled := false
		guard.SetAskFunc(func(_ context.Context, cmd, reason string) bool {
			askCalled = true
			if cmd != "rm file.txt" {
				t.Errorf("ask callback got command %q, want %q", cmd, "rm file.txt")
			}
			return true
		})

		err := guard.Check(context.Background(), "rm file.txt", false)
		if err != nil {
			t.Errorf("Check() error = %v, want nil", err)
		}
		if !askCalled {
			t.Error("ask callback was not called")
		}
	})

	t.Run("ask callback returns false", func(t *testing.T) {
		t.Parallel()
		t.Helper()

		cfg := &mockConfig{
			mapValues: map[string]map[string]string{
				"guard.exec": {"rm *": "ask"},
			},
			boolValues: map[string]bool{
				"guard.enable": true,
			},
		}

		guard := NewExecGuard(cfg)
		guard.SetAskFunc(func(_ context.Context, cmd, reason string) bool {
			return false
		})

		err := guard.Check(context.Background(), "rm file.txt", false)
		if !errors.Is(err, ErrForbidden) {
			t.Errorf("Check() error = %v, want ErrForbidden", err)
		}
	})

	t.Run("no ask callback", func(t *testing.T) {
		t.Parallel()
		t.Helper()

		cfg := &mockConfig{
			mapValues: map[string]map[string]string{
				"guard.exec": {"rm *": "ask"},
			},
			boolValues: map[string]bool{
				"guard.enable": true,
			},
		}

		guard := NewExecGuard(cfg)
		// Don't set askFunc

		err := guard.Check(context.Background(), "rm file.txt", false)
		if !errors.Is(err, ErrForbidden) {
			t.Errorf("Check() error = %v, want ErrForbidden", err)
		}
	})
}

func TestExecGuard_ReadOnlyMode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		rules      map[string]string
		command    string
		isReadonly bool
		wantErr    error
	}{
		{
			name: "ro allowed in readonly mode",
			rules: map[string]string{
				"cat *": "ro",
			},
			command:    "cat file.txt",
			isReadonly: true,
			wantErr:    nil,
		},
		{
			name: "ro allowed in normal mode",
			rules: map[string]string{
				"cat *": "ro",
			},
			command:    "cat file.txt",
			isReadonly: false,
			wantErr:    nil,
		},
		{
			name: "rw forbidden in readonly mode",
			rules: map[string]string{
				"ls": "rw",
			},
			command:    "ls",
			isReadonly: true,
			wantErr:    ErrForbidden,
		},
		{
			name: "rw allowed in normal mode",
			rules: map[string]string{
				"ls": "rw",
			},
			command:    "ls",
			isReadonly: false,
			wantErr:    nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Helper()

			cfg := &mockConfig{
				mapValues: map[string]map[string]string{
					"guard.exec": tt.rules,
				},
				boolValues: map[string]bool{
					"guard.enable": true,
				},
			}

			guard := NewExecGuard(cfg)
			err := guard.Check(context.Background(), tt.command, tt.isReadonly)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Check(%q, readonly=%v) error = %v, want %v", tt.command, tt.isReadonly, err, tt.wantErr)
			}
		})
	}
}

func TestExecGuard_ComplexCommands(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		rules   map[string]string
		command string
		wantErr error
	}{
		{
			name: "nested if-else",
			rules: map[string]string{
				"ls":     "rw",
				"echo *": "rw",
			},
			command: "if ls; then echo ok; else echo fail; fi",
			wantErr: nil,
		},
		{
			name: "nested loops",
			rules: map[string]string{
				"echo *": "rw",
			},
			command: "for i in 1 2; do while echo $i; do echo nested; done; done",
			wantErr: nil,
		},
		{
			name: "complex pipeline",
			rules: map[string]string{
				"ls *":   "rw",
				"grep *": "rw",
				"wc *":   "rw",
			},
			command: "ls -la | grep test | wc -l",
			wantErr: nil,
		},
		{
			name: "command substitution",
			rules: map[string]string{
				"echo *": "rw",
				"ls":     "rw",
			},
			command: "echo $(ls)",
			wantErr: nil,
		},
		{
			name: "multiple statements",
			rules: map[string]string{
				"ls":     "rw",
				"echo *": "rw",
				"cat *":  "rw",
			},
			command: "ls; echo test; cat file.txt",
			wantErr: nil,
		},
		{
			name: "complex pipeline with paths",
			rules: map[string]string{
				"find *": "rw",
				"grep *": "rw",
				"sort *": "rw",
			},
			command: "find /home -name '*.txt' | grep secret | sort",
			wantErr: nil,
		},
		{
			name: "pipeline with dangerous path operation",
			rules: map[string]string{
				"ls *": "rw",
				"rm *": "deny",
			},
			command: "ls /tmp | rm -rf /home/user",
			wantErr: ErrForbidden,
		},
		{
			name: "pipeline - safe commands only",
			rules: map[string]string{
				"cat *":  "rw",
				"grep *": "rw",
				"wc *":   "rw",
			},
			command: "cat file.txt | grep pattern | wc -l",
			wantErr: nil,
		},
		{
			name: "pipeline - dangerous command in pipe",
			rules: map[string]string{
				"echo *": "rw",
				"rm *":   "deny",
			},
			command: "echo test | rm -rf /tmp",
			wantErr: ErrForbidden,
		},
		{
			name: "pipeline - sudo in pipe",
			rules: map[string]string{
				"cat *":  "rw",
				"sudo *": "deny",
			},
			command: "cat file | sudo rm /",
			wantErr: ErrForbidden,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Helper()

			cfg := &mockConfig{
				mapValues: map[string]map[string]string{
					"guard.exec": tt.rules,
				},
				boolValues: map[string]bool{
					"guard.enable": true,
				},
			}

			guard := NewExecGuard(cfg)
			err := guard.Check(context.Background(), tt.command, false)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Check(%q) error = %v, want %v", tt.command, err, tt.wantErr)
			}
		})
	}
}

func TestExecGuard_Disabled(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		rules   map[string]string
		command string
	}{
		{
			name: "disabled guard allows all commands even with deny rules",
			rules: map[string]string{
				"rm *":   "deny",
				"sudo *": "deny",
			},
			command: "rm -rf /",
		},
		{
			name: "disabled guard allows sudo",
			rules: map[string]string{
				"sudo *": "deny",
			},
			command: "sudo apt install",
		},
		{
			name: "disabled guard allows dangerous commands",
			rules: map[string]string{
				"rm *":   "deny",
				"sudo *": "deny",
				"mkfs *": "deny",
			},
			command: "mkfs.ext4 /dev/sda",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Helper()

			cfg := &mockConfig{
				mapValues: map[string]map[string]string{
					"guard.exec": tt.rules,
				},
				boolValues: map[string]bool{
					"guard.enable": false, // Guard disabled
				},
			}

			guard := NewExecGuard(cfg)
			err := guard.Check(context.Background(), tt.command, false)
			if err != nil {
				t.Errorf("Check(%q) with guard disabled should allow all commands, got error: %v", tt.command, err)
			}
		})
	}
}
