package security

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/plugin"
)

// mockConfig implements plugin.Config for testing purposes.
type mockConfig struct {
	mapValues  map[string]map[string]string
	boolValues map[string]bool
}

func (m *mockConfig) Map(key string) map[string]string {
	if m.mapValues == nil {
		return nil
	}
	return m.mapValues[key]
}

// Stub implementations for unused interface methods.
func (m *mockConfig) Bool(key string) bool {
	if m.boolValues == nil {
		return false
	}
	return m.boolValues[key]
}
func (m *mockConfig) Copy() *config.Config                          { return nil }
func (m *mockConfig) Float64(key string) float64                    { return 0 }
func (m *mockConfig) Int(key string) int                            { return 0 }
func (m *mockConfig) Duration(key string) time.Duration             { return 0 }
func (m *mockConfig) Profile() string                               { return "" }
func (m *mockConfig) ProfileParamBool(key string) bool              { return false }
func (m *mockConfig) ProfileParamFloat64(key string) float64        { return 0 }
func (m *mockConfig) ProfileParamInt(key string) int                { return 0 }
func (m *mockConfig) ProfileParamString(key string) string          { return "" }
func (m *mockConfig) ProfileParamDuration(key string) time.Duration { return 0 }
func (m *mockConfig) Profiles() []string                            { return nil }
func (m *mockConfig) SetProfile(profile string) error               { return nil }
func (m *mockConfig) String(key string) string                      { return "" }
func (m *mockConfig) Strings(key string) []string                   { return nil }

func TestNewFileGuard(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		dirMap    map[string]string
		wantCount int
		wantOrder []string // expected order of paths (longest first)
	}{
		{
			name:      "empty config uses defaults",
			dirMap:    map[string]string{},
			wantCount: 2, // /tmp and workDir defaults
			wantOrder: nil,
		},
		{
			name: "single directory",
			dirMap: map[string]string{
				"/tmp": "rw",
			},
			wantCount: 1,
			wantOrder: []string{"/tmp"},
		},
		{
			name: "multiple directories sorted by length descending",
			dirMap: map[string]string{
				"/tmp":            "rw",
				"/tmp/secret":     "deny",
				"/tmp/secret/sub": "deny",
				"/home":           "ro",
			},
			wantCount: 4,
			wantOrder: []string{"/tmp/secret/sub", "/tmp/secret", "/home", "/tmp"},
		},
		{
			name: "same length paths",
			dirMap: map[string]string{
				"/abc": "rw",
				"/xyz": "deny",
			},
			wantCount: 2,
			// Both have length 4, order is stable but not guaranteed
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Helper()

			cfg := &mockConfig{
				mapValues: map[string]map[string]string{
					"guard.directories": tt.dirMap,
				},
				boolValues: map[string]bool{
					"guard.enable": true,
				},
			}

			tempDir := t.TempDir()
			fg, err := NewFileGuard(tempDir, cfg)
			if err != nil {
				t.Fatalf("NewFileGuard() unexpected error: %v", err)
			}

			if len(fg.dirs) != tt.wantCount {
				t.Fatalf("NewFileGuard() dirs count = %d, want %d", len(fg.dirs), tt.wantCount)
			}

			if tt.wantOrder != nil {
				for i, wantPath := range tt.wantOrder {
					if fg.dirs[i].Path != wantPath {
						t.Errorf("dirs[%d].Path = %q, want %q", i, fg.dirs[i].Path, wantPath)
					}
				}
			}
		})
	}
}

func TestNewFileGuard_NilMap(t *testing.T) {
	t.Parallel()

	cfg := &mockConfig{
		mapValues: nil,
		boolValues: map[string]bool{
			"guard.enable": true,
		},
	}

	tempDir := t.TempDir()
	fg, err := NewFileGuard(tempDir, cfg)
	if err != nil {
		t.Fatalf("NewFileGuard() unexpected error: %v", err)
	}

	// When config is empty, defaults should be applied
	if len(fg.dirs) != 2 {
		t.Errorf("NewFileGuard() dirs count = %d, want 2 (defaults)", len(fg.dirs))
	}

	// Verify default rules are present
	hasTmp := false
	hasWorkDir := false
	for _, dir := range fg.dirs {
		if dir.Path == "/tmp" && dir.Access == "rw" {
			hasTmp = true
		}
		if dir.Path == tempDir && dir.Access == "rw" {
			hasWorkDir = true
		}
	}

	if !hasTmp {
		t.Error("NewFileGuard() missing default /tmp rule")
	}
	if !hasWorkDir {
		t.Error("NewFileGuard() missing default workDir rule")
	}
}

func TestNewFileGuard_DefaultRules(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		dirMap map[string]string
	}{
		{
			name:   "empty map",
			dirMap: map[string]string{},
		},
		{
			name:   "nil map",
			dirMap: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Helper()

			cfg := &mockConfig{
				mapValues: map[string]map[string]string{
					"guard.directories": tt.dirMap,
				},
				boolValues: map[string]bool{
					"guard.enable": true,
				},
			}

			tempDir := t.TempDir()
			fg, err := NewFileGuard(tempDir, cfg)
			if err != nil {
				t.Fatalf("NewFileGuard() unexpected error: %v", err)
			}

			// Should have exactly 2 default rules
			if len(fg.dirs) != 2 {
				t.Fatalf("NewFileGuard() dirs count = %d, want 2", len(fg.dirs))
			}

			// Verify /tmp is accessible with rw
			err = fg.Check("/tmp/test.txt", nil, false)
			if err != nil {
				t.Errorf("Check(/tmp/test.txt) should be allowed, got error: %v", err)
			}

			err = fg.Check("/tmp/test.txt", nil, true)
			if err != nil {
				t.Errorf("Check(/tmp/test.txt, forWrite=true) should be allowed, got error: %v", err)
			}

			// Verify workDir is accessible with rw
			err = fg.Check(tempDir+"/test.txt", nil, false)
			if err != nil {
				t.Errorf("Check(workDir/test.txt) should be allowed, got error: %v", err)
			}

			err = fg.Check(tempDir+"/test.txt", nil, true)
			if err != nil {
				t.Errorf("Check(workDir/test.txt, forWrite=true) should be allowed, got error: %v", err)
			}
		})
	}
}

func TestNewFileGuard_InvalidAccess(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		access  string
		wantErr bool
	}{
		{
			name:    "rw access is valid",
			access:  "rw",
			wantErr: false,
		},
		{
			name:    "ro access is valid",
			access:  "ro",
			wantErr: false,
		},
		{
			name:    "deny access is valid",
			access:  "deny",
			wantErr: false,
		},
		{
			name:    "read access is invalid",
			access:  "read",
			wantErr: true,
		},
		{
			name:    "write access is invalid",
			access:  "write",
			wantErr: true,
		},
		{
			name:    "empty access is invalid",
			access:  "",
			wantErr: true,
		},
		{
			name:    "uppercase RW is invalid (case-sensitive)",
			access:  "RW",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Helper()

			cfg := &mockConfig{
				mapValues: map[string]map[string]string{
					"guard.directories": {
						"/tmp": tt.access,
					},
				},
				boolValues: map[string]bool{
					"guard.enable": true,
				},
			}

			tempDir := t.TempDir()
			_, err := NewFileGuard(tempDir, cfg)

			if tt.wantErr {
				if err == nil {
					t.Fatalf("NewFileGuard() expected error for access %q, got nil", tt.access)
				}
				if !errors.Is(err, ErrInvalidAccess) {
					t.Errorf("NewFileGuard() error = %v, want ErrInvalidAccess", err)
				}
			} else {
				if err != nil {
					t.Fatalf("NewFileGuard() unexpected error for access %q: %v", tt.access, err)
				}
			}
		})
	}
}

func TestFileGuard_Check(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		path    string
		dirs    []Dir
		wantErr error
	}{
		{
			name:    "allowed rw directory",
			path:    "/tmp/test.txt",
			dirs:    []Dir{{Path: "/tmp", Access: "rw"}},
			wantErr: nil,
		},
		{
			name:    "allowed ro directory",
			path:    "/usr/share/doc/readme.txt",
			dirs:    []Dir{{Path: "/usr/share", Access: "ro"}},
			wantErr: nil,
		},
		{
			name:    "denied directory",
			path:    "/etc/passwd",
			dirs:    []Dir{{Path: "/etc", Access: "deny"}},
			wantErr: ErrForbidden,
		},
		{
			name: "longer path takes priority - deny overrides rw",
			path: "/tmp/secret/file.txt",
			dirs: []Dir{
				{Path: "/tmp/secret", Access: "deny"},
				{Path: "/tmp", Access: "rw"},
			},
			wantErr: ErrForbidden,
		},
		{
			name: "longer path takes priority - rw overrides deny",
			path: "/tmp/allowed/file.txt",
			dirs: []Dir{
				{Path: "/tmp/allowed", Access: "rw"},
				{Path: "/tmp", Access: "deny"},
			},
			wantErr: nil,
		},
		{
			name:    "no matching rule denies by default",
			path:    "/home/user/file.txt",
			dirs:    []Dir{{Path: "/tmp", Access: "rw"}},
			wantErr: ErrForbidden,
		},
		{
			name:    "empty dirs denies everything",
			path:    "/tmp/test.txt",
			dirs:    []Dir{},
			wantErr: ErrForbidden,
		},
		{
			name:    "exact path match",
			path:    "/tmp",
			dirs:    []Dir{{Path: "/tmp", Access: "rw"}},
			wantErr: nil,
		},
		{
			name:    "path with trailing slash is cleaned",
			path:    "/tmp/",
			dirs:    []Dir{{Path: "/tmp", Access: "rw"}},
			wantErr: nil,
		},
		{
			name:    "path with double slashes is cleaned",
			path:    "/tmp//sub//file.txt",
			dirs:    []Dir{{Path: "/tmp", Access: "rw"}},
			wantErr: nil,
		},
		{
			name:    "path with dot segments is cleaned",
			path:    "/tmp/./sub/../file.txt",
			dirs:    []Dir{{Path: "/tmp", Access: "rw"}},
			wantErr: nil,
		},
		{
			name:    "partial directory name should not match",
			path:    "/tmpdata/file.txt",
			dirs:    []Dir{{Path: "/tmp", Access: "rw"}},
			wantErr: ErrForbidden, // /tmpdata is NOT under /tmp - security fix
		},
		{
			name:    "exact directory match",
			path:    "/tmp",
			dirs:    []Dir{{Path: "/tmp", Access: "rw"}},
			wantErr: nil,
		},
		{
			name:    "subdirectory match",
			path:    "/tmp/subdir/file.txt",
			dirs:    []Dir{{Path: "/tmp", Access: "rw"}},
			wantErr: nil,
		},
		{
			name:    "similar prefix with deny should not match",
			path:    "/homeuser/secret.txt",
			dirs:    []Dir{{Path: "/home", Access: "deny"}},
			wantErr: ErrForbidden, // /homeuser is NOT under /home, no matching rule -> default deny
		},
		{
			name: "three levels of priority",
			path: "/a/b/c/d/file.txt",
			dirs: []Dir{
				{Path: "/a/b/c", Access: "deny"},
				{Path: "/a/b", Access: "rw"},
				{Path: "/a", Access: "deny"},
			},
			wantErr: ErrForbidden, // /a/b/c (deny) is longest match
		},
		{
			name: "three levels of priority - deepest allows",
			path: "/a/b/c/d/file.txt",
			dirs: []Dir{
				{Path: "/a/b/c", Access: "rw"},
				{Path: "/a/b", Access: "deny"},
				{Path: "/a", Access: "deny"},
			},
			wantErr: nil, // /a/b/c (rw) is longest match
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Helper()

			fg := &FileGuard{dirs: tt.dirs}
			err := fg.Check(tt.path, nil, false)

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Check(%q) error = %v, want %v", tt.path, err, tt.wantErr)
			}
		})
	}
}

func TestFileGuard_Check_PathCleaning(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		path    string
		dirs    []Dir
		wantErr error
	}{
		{
			name:    "clean path with dot-dot normalization",
			path:    "/tmp/sub/../file.txt",
			dirs:    []Dir{{Path: "/tmp", Access: "rw"}},
			wantErr: nil,
		},
		{
			name:    "clean path resolves to different directory",
			path:    "/tmp/../etc/passwd",
			dirs:    []Dir{{Path: "/tmp", Access: "rw"}},
			wantErr: ErrForbidden, // cleans to /etc/passwd, not under /tmp
		},
		{
			name:    "relative path cleaned",
			path:    "sub/./file.txt",
			dirs:    []Dir{{Path: "sub", Access: "rw"}},
			wantErr: nil,
		},
		{
			name:    "path with multiple slashes",
			path:    "/tmp///sub///file.txt",
			dirs:    []Dir{{Path: "/tmp", Access: "rw"}},
			wantErr: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Helper()

			fg := &FileGuard{dirs: tt.dirs}
			err := fg.Check(tt.path, nil, false)

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Check(%q) error = %v, want %v", tt.path, err, tt.wantErr)
			}
		})
	}
}

func TestFileGuard_Check_AccessModes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		path    string
		access  string
		wantErr error
	}{
		{
			name:    "rw access allowed",
			path:    "/tmp/file.txt",
			access:  "rw",
			wantErr: nil,
		},
		{
			name:    "ro access allowed",
			path:    "/tmp/file.txt",
			access:  "ro",
			wantErr: nil,
		},
		{
			name:    "deny access forbidden",
			path:    "/tmp/file.txt",
			access:  "deny",
			wantErr: ErrForbidden,
		},
		{
			name:    "unknown access mode treated as allowed",
			path:    "/tmp/file.txt",
			access:  "unknown",
			wantErr: nil,
		},
		{
			name:    "empty access mode treated as allowed",
			path:    "/tmp/file.txt",
			access:  "",
			wantErr: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Helper()

			fg := &FileGuard{
				dirs: []Dir{{Path: "/tmp", Access: tt.access}},
			}
			err := fg.Check(tt.path, nil, false)

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Check(%q) with access %q: error = %v, want %v", tt.path, tt.access, err, tt.wantErr)
			}
		})
	}
}

func TestErrForbidden(t *testing.T) {
	t.Parallel()

	// Verify ErrForbidden is a proper sentinel error
	if ErrForbidden == nil {
		t.Fatal("ErrForbidden should not be nil")
	}

	if ErrForbidden.Error() != "access forbidden" {
		t.Errorf("ErrForbidden.Error() = %q, want %q", ErrForbidden.Error(), "access forbidden")
	}

	// Verify it can be used with errors.Is
	wrapped := filepath.ErrBadPattern // just to test errors.Is pattern
	if errors.Is(wrapped, ErrForbidden) {
		t.Error("unrelated error should not match ErrForbidden")
	}
}

func TestExpandHomePath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		path     string
		homeDir  string
		expected string
	}{
		{
			name:     "exact tilde",
			path:     "~",
			homeDir:  "/home/user",
			expected: "/home/user",
		},
		{
			name:     "tilde with slash",
			path:     "~/documents",
			homeDir:  "/home/user",
			expected: "/home/user/documents",
		},
		{
			name:     "tilde with nested path",
			path:     "~/projects/go-magnetar",
			homeDir:  "/home/user",
			expected: "/home/user/projects/go-magnetar",
		},
		{
			name:     "no tilde",
			path:     "/tmp",
			homeDir:  "/home/user",
			expected: "/tmp",
		},
		{
			name:     "tilde in middle (should not expand)",
			path:     "/home/~user",
			homeDir:  "/home/user",
			expected: "/home/~user",
		},
		{
			name:     "tilde at end (should not expand)",
			path:     "/home/user~",
			homeDir:  "/home/user",
			expected: "/home/user~",
		},
		{
			name:     "empty path",
			path:     "",
			homeDir:  "/home/user",
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			result := expandHomePath(tt.path, tt.homeDir)
			if result != tt.expected {
				t.Errorf("expandHomePath(%q, %q) = %q, want %q", tt.path, tt.homeDir, result, tt.expected)
			}
		})
	}
}

func TestFileGuard_Check_Concurrent(t *testing.T) {
	t.Parallel()

	fg := &FileGuard{
		dirs: []Dir{
			{Path: "/tmp", Access: "rw"},
			{Path: "/etc", Access: "deny"},
			{Path: "/home", Access: "ro"},
		},
	}

	// Run multiple checks concurrently to verify thread safety
	done := make(chan bool, 100)
	for i := range 100 {
		go func(idx int) {
			var path string
			switch idx % 3 {
			case 0:
				path = "/tmp/file.txt"
			case 1:
				path = "/etc/passwd"
			case 2:
				path = "/home/user/file.txt"
			}
			_ = fg.Check(path, nil, false)
			done <- true
		}(i)
	}

	for range 100 {
		<-done
	}
}

func TestNewFileGuard_HomeDirectoryExpansion(t *testing.T) {
	t.Parallel()

	// Get the actual home directory for this test
	homeDir, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("failed to get user home directory: %v", err)
	}

	tests := []struct {
		name          string
		dirMap        map[string]string
		wantPaths     []string // expected expanded paths (order may vary due to map)
		wantPathCount int
	}{
		{
			name: "tilde exact match expands to home",
			dirMap: map[string]string{
				"~": "rw",
			},
			wantPaths:     []string{homeDir},
			wantPathCount: 1,
		},
		{
			name: "tilde with subdirectory expands",
			dirMap: map[string]string{
				"~/documents": "ro",
			},
			wantPaths:     []string{filepath.Join(homeDir, "documents")},
			wantPathCount: 1,
		},
		{
			name: "mixed paths with and without tilde",
			dirMap: map[string]string{
				"~":          "rw",
				"~/projects": "rw",
				"/tmp":       "rw",
			},
			wantPaths: []string{
				homeDir,
				filepath.Join(homeDir, "projects"),
				"/tmp",
			},
			wantPathCount: 3,
		},
		{
			name: "tilde in middle of path is not expanded",
			dirMap: map[string]string{
				"/home/~user": "rw",
			},
			wantPaths:     []string{"/home/~user"},
			wantPathCount: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			cfg := &mockConfig{
				mapValues: map[string]map[string]string{
					"guard.directories": tt.dirMap,
				},
				boolValues: map[string]bool{
					"guard.enable": true,
				},
			}

			tempDir := t.TempDir()
			fg, err := NewFileGuard(tempDir, cfg)
			if err != nil {
				t.Fatalf("NewFileGuard() unexpected error: %v", err)
			}

			if len(fg.dirs) != tt.wantPathCount {
				t.Fatalf("NewFileGuard() dirs count = %d, want %d", len(fg.dirs), tt.wantPathCount)
			}

			// Collect actual paths
			actualPaths := make(map[string]bool)
			for _, dir := range fg.dirs {
				actualPaths[dir.Path] = true
			}

			// Verify all expected paths are present
			for _, wantPath := range tt.wantPaths {
				if !actualPaths[wantPath] {
					t.Errorf("expected path %q not found in dirs", wantPath)
				}
			}
		})
	}
}

func TestFileGuard_Check_ForWrite(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		path     string
		dirs     []Dir
		state    *plugin.State
		forWrite bool
		wantErr  error
	}{
		{
			name:     "forWrite=false on ro dir allowed",
			path:     "/tmp/file.txt",
			dirs:     []Dir{{Path: "/tmp", Access: "ro"}},
			state:    nil,
			forWrite: false,
			wantErr:  nil,
		},
		{
			name:     "forWrite=true on ro dir forbidden",
			path:     "/tmp/file.txt",
			dirs:     []Dir{{Path: "/tmp", Access: "ro"}},
			state:    nil,
			forWrite: true,
			wantErr:  ErrForbidden,
		},
		{
			name:     "forWrite=true on rw dir allowed",
			path:     "/tmp/file.txt",
			dirs:     []Dir{{Path: "/tmp", Access: "rw"}},
			state:    nil,
			forWrite: true,
			wantErr:  nil,
		},
		{
			name:     "forWrite=true on rw dir with state.ReadOnly=true forbidden",
			path:     "/tmp/file.txt",
			dirs:     []Dir{{Path: "/tmp", Access: "rw"}},
			state:    &plugin.State{ReadOnly: true},
			forWrite: true,
			wantErr:  ErrForbidden,
		},
		{
			name:     "forWrite=true on ro dir with state.ReadOnly=true forbidden",
			path:     "/tmp/file.txt",
			dirs:     []Dir{{Path: "/tmp", Access: "ro"}},
			state:    &plugin.State{ReadOnly: true},
			forWrite: true,
			wantErr:  ErrForbidden,
		},
		{
			name:     "forWrite=false on ro dir with state.ReadOnly=true allowed",
			path:     "/tmp/file.txt",
			dirs:     []Dir{{Path: "/tmp", Access: "ro"}},
			state:    &plugin.State{ReadOnly: true},
			forWrite: false,
			wantErr:  nil,
		},
		{
			name:     "forWrite=false on rw dir with state.ReadOnly=true allowed",
			path:     "/tmp/file.txt",
			dirs:     []Dir{{Path: "/tmp", Access: "rw"}},
			state:    &plugin.State{ReadOnly: true},
			forWrite: false,
			wantErr:  nil,
		},
		{
			name:     "forWrite=true on deny dir forbidden",
			path:     "/tmp/file.txt",
			dirs:     []Dir{{Path: "/tmp", Access: "deny"}},
			state:    nil,
			forWrite: true,
			wantErr:  ErrForbidden,
		},
		{
			name:     "forWrite=false on deny dir forbidden",
			path:     "/tmp/file.txt",
			dirs:     []Dir{{Path: "/tmp", Access: "deny"}},
			state:    nil,
			forWrite: false,
			wantErr:  ErrForbidden,
		},
		{
			name:     "forWrite=true on rw dir with state.ReadOnly=false allowed",
			path:     "/tmp/file.txt",
			dirs:     []Dir{{Path: "/tmp", Access: "rw"}},
			state:    &plugin.State{ReadOnly: false},
			forWrite: true,
			wantErr:  nil,
		},
		{
			name:     "forWrite=true on rw dir with nil state allowed",
			path:     "/tmp/file.txt",
			dirs:     []Dir{{Path: "/tmp", Access: "rw"}},
			state:    nil,
			forWrite: true,
			wantErr:  nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Helper()

			fg := &FileGuard{dirs: tt.dirs}
			err := fg.Check(tt.path, tt.state, tt.forWrite)

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Check(%q, state, forWrite=%v) error = %v, want %v", tt.path, tt.forWrite, err, tt.wantErr)
			}
		})
	}
}

func TestNewFileGuard_DotDirectory(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		dirMap     map[string]string
		wantAccess string // expected access mode for the resolved workDir entry
	}{
		{
			name: "dot resolves to workDir with rw",
			dirMap: map[string]string{
				".": "rw",
			},
			wantAccess: "rw",
		},
		{
			name: "dot resolves to workDir with ro",
			dirMap: map[string]string{
				".": "ro",
			},
			wantAccess: "ro",
		},
		{
			name: "dot resolves to workDir with deny",
			dirMap: map[string]string{
				".": "deny",
			},
			wantAccess: "deny",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Helper()

			cfg := &mockConfig{
				mapValues: map[string]map[string]string{
					"guard.directories": tt.dirMap,
				},
				boolValues: map[string]bool{
					"guard.enable": true,
				},
			}

			tempDir := t.TempDir()
			fg, err := NewFileGuard(tempDir, cfg)
			if err != nil {
				t.Fatalf("NewFileGuard() unexpected error: %v", err)
			}

			// Build a lookup of path -> access for assertions
			accessByPath := make(map[string]string, len(fg.dirs))
			for _, dir := range fg.dirs {
				accessByPath[dir.Path] = dir.Access
			}

			// Verify "." was resolved to workDir
			gotAccess, ok := accessByPath[tempDir]
			if !ok {
				t.Fatalf("expected workDir %q in dirs, got paths: %v", tempDir, keysOf(accessByPath))
			}

			// Verify access mode is preserved
			if gotAccess != tt.wantAccess {
				t.Errorf("workDir access = %q, want %q", gotAccess, tt.wantAccess)
			}

			// Verify "." itself is not kept as a literal key
			if _, exists := accessByPath["."]; exists {
				t.Error("dot should be resolved to workDir, not kept as literal '.'")
			}
		})
	}
}

// keysOf returns the keys of a map as a sorted slice (test helper).
func keysOf(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func TestFileGuard_PathOutsideWorkDir(t *testing.T) {
	t.Parallel()

	// Simulate the scenario where a file is outside workDir but inside a guard.directories rule.
	// This tests the full resolution chain:
	//   1. NormalizePath converts absolute → relative (e.g., "../../gopath/...")
	//   2. FileGuard.resolvePath converts relative → absolute via filepath.Join(workDir, rel)
	//   3. FileGuard.Check matches the resolved absolute path against guard.directories rules
	workDir := "/Users/testuser/projects/go-magnetar"
	targetFile := "/Users/testuser/gopath/go1.27.5/pkg/mod/github.com/wmentor/iwaread@v1.3.0/go.mod"

	cfg := &mockConfig{
		mapValues: map[string]map[string]string{
			"guard.directories": {
				"/Users/testuser": "ro", // This is what "~" expands to
			},
		},
		boolValues: map[string]bool{
			"guard.enable": true,
		},
	}

	fg, err := NewFileGuard(workDir, cfg)
	if err != nil {
		t.Fatalf("NewFileGuard() unexpected error: %v", err)
	}

	// Step 1: Verify the guard rule was expanded correctly
	found := false
	for _, dir := range fg.dirs {
		if dir.Path == "/Users/testuser" && dir.Access == "ro" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected /Users/testuser rule with ro access, got dirs: %v", fg.dirs)
	}

	// Step 2: Check with absolute path directly (simulates what FileGuard.Open does after resolvePath)
	err = fg.Check(targetFile, nil, false)
	if err != nil {
		t.Errorf("Check(%q) should be allowed (path is under /Users/testuser with ro), got: %v", targetFile, err)
	}

	// Step 3: Verify write is forbidden on ro directory
	err = fg.Check(targetFile, nil, true)
	if !errors.Is(err, ErrForbidden) {
		t.Errorf("Check(%q, forWrite=true) should be forbidden on ro directory, got: %v", targetFile, err)
	}

	// Step 4: Verify the full resolution chain (NormalizePath → resolvePath → Check)
	// This simulates what happens in the file_read tool
	relPath, err := filepath.Rel(workDir, targetFile)
	if err != nil {
		t.Fatalf("filepath.Rel() unexpected error: %v", err)
	}

	// resolvePath should convert back to absolute
	resolvedPath := fg.resolvePath(relPath)
	if resolvedPath != targetFile {
		t.Errorf("resolvePath(%q) = %q, want %q", relPath, resolvedPath, targetFile)
	}

	// Check on the resolved path should succeed
	err = fg.Check(resolvedPath, nil, false)
	if err != nil {
		t.Errorf("Check(resolved %q) should be allowed, got: %v", resolvedPath, err)
	}
}

func TestFileGuard_PathOutsideWorkDir_MultipleRules(t *testing.T) {
	t.Parallel()

	// Test with multiple guard rules to verify longest-match priority works
	// for paths outside workDir.
	workDir := "/home/user/projects/myapp"

	cfg := &mockConfig{
		mapValues: map[string]map[string]string{
			"guard.directories": {
				"/home/user":        "ro",
				"/home/user/go":     "ro",
				"/home/user/.cache": "deny",
			},
		},
		boolValues: map[string]bool{
			"guard.enable": true,
		},
	}

	fg, err := NewFileGuard(workDir, cfg)
	if err != nil {
		t.Fatalf("NewFileGuard() unexpected error: %v", err)
	}

	tests := []struct {
		name     string
		path     string
		forWrite bool
		wantErr  error
	}{
		{
			name:     "go module file under /home/user/go (ro)",
			path:     "/home/user/go/pkg/mod/something/go.mod",
			forWrite: false,
			wantErr:  nil,
		},
		{
			name:     "go module file write forbidden (ro)",
			path:     "/home/user/go/pkg/mod/something/go.mod",
			forWrite: true,
			wantErr:  ErrForbidden,
		},
		{
			name:     "cache directory denied",
			path:     "/home/user/.cache/something",
			forWrite: false,
			wantErr:  ErrForbidden,
		},
		{
			name:     "documents under home (ro)",
			path:     "/home/user/documents/file.txt",
			forWrite: false,
			wantErr:  nil,
		},
		{
			name:     "path outside all rules is denied",
			path:     "/etc/passwd",
			forWrite: false,
			wantErr:  ErrForbidden,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Helper()

			// Simulate the full chain: NormalizePath → resolvePath → Check
			relPath, err := filepath.Rel(workDir, tt.path)
			if err != nil {
				t.Fatalf("filepath.Rel() unexpected error: %v", err)
			}

			resolvedPath := fg.resolvePath(relPath)
			if resolvedPath != filepath.Clean(tt.path) {
				t.Errorf("resolvePath(%q) = %q, want %q", relPath, resolvedPath, filepath.Clean(tt.path))
			}

			err = fg.Check(resolvedPath, nil, tt.forWrite)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Check(%q, forWrite=%v) error = %v, want %v", tt.path, tt.forWrite, err, tt.wantErr)
			}
		})
	}
}

func TestFileGuard_Disabled(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		path     string
		dirMap   map[string]string
		forWrite bool
	}{
		{
			name: "disabled guard allows read on denied path",
			path: "/etc/passwd",
			dirMap: map[string]string{
				"/etc": "deny",
			},
			forWrite: false,
		},
		{
			name: "disabled guard allows write on denied path",
			path: "/etc/passwd",
			dirMap: map[string]string{
				"/etc": "deny",
			},
			forWrite: true,
		},
		{
			name: "disabled guard allows access to ssh directory",
			path: "/home/user/.ssh/id_rsa",
			dirMap: map[string]string{
				"~/.ssh": "deny",
			},
			forWrite: false,
		},
		{
			name: "disabled guard allows write to read-only path",
			path: "/home/user/documents/file.txt",
			dirMap: map[string]string{
				"~": "ro",
			},
			forWrite: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Helper()

			cfg := &mockConfig{
				mapValues: map[string]map[string]string{
					"guard.directories": tt.dirMap,
				},
				boolValues: map[string]bool{
					"guard.enable": false, // Guard disabled
				},
			}

			tempDir := t.TempDir()
			fg, err := NewFileGuard(tempDir, cfg)
			if err != nil {
				t.Fatalf("NewFileGuard() unexpected error: %v", err)
			}

			// When guard is disabled, all paths should be allowed
			err = fg.Check(tt.path, nil, tt.forWrite)
			if err != nil {
				t.Errorf("Check(%q, forWrite=%v) with guard disabled should allow all paths, got error: %v", tt.path, tt.forWrite, err)
			}
		})
	}
}
