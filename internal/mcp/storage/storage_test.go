package storage

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStorage_Load(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		setupFiles     func(t *testing.T, dir string)
		expectedCount  int
		expectedNames  []string
		expectedEnable []bool
		expectError    bool
	}{
		{
			name: "valid stdio config",
			setupFiles: func(t *testing.T, dir string) {
				t.Helper()
				content := `mcp:
  name: test-server
  enable: true
  type: stdio
  command: ["node", "server.js"]
  env:
    NODE_ENV: production
`
				writeTestFile(t, dir, "stdio.yml", content)
			},
			expectedCount:  1,
			expectedNames:  []string{"test-server"},
			expectedEnable: []bool{true},
			expectError:    false,
		},
		{
			name: "valid http config",
			setupFiles: func(t *testing.T, dir string) {
				t.Helper()
				content := `mcp:
  name: http-server
  enable: true
  type: http
  url: https://api.example.com/mcp
`
				writeTestFile(t, dir, "http.yml", content)
			},
			expectedCount:  1,
			expectedNames:  []string{"http-server"},
			expectedEnable: []bool{true},
			expectError:    false,
		},
		{
			name: "disabled config",
			setupFiles: func(t *testing.T, dir string) {
				t.Helper()
				content := `mcp:
  name: disabled-server
  enable: false
  type: stdio
  command: ["python", "server.py"]
`
				writeTestFile(t, dir, "disabled.yml", content)
			},
			expectedCount:  1,
			expectedNames:  []string{"disabled-server"},
			expectedEnable: []bool{false},
			expectError:    false,
		},
		{
			name: "invalid type",
			setupFiles: func(t *testing.T, dir string) {
				t.Helper()
				content := `mcp:
  name: invalid-type
  enable: true
  type: websocket
  url: ws://example.com
`
				writeTestFile(t, dir, "invalid.yml", content)
			},
			expectedCount: 0,
			expectError:   false, // Invalid files are skipped, not errors
		},
		{
			name: "empty name",
			setupFiles: func(t *testing.T, dir string) {
				t.Helper()
				content := `mcp:
  name: ""
  enable: true
  type: stdio
  command: ["node", "server.js"]
`
				writeTestFile(t, dir, "empty-name.yml", content)
			},
			expectedCount: 0,
			expectError:   false, // Invalid files are skipped
		},
		{
			name: "empty command for stdio",
			setupFiles: func(t *testing.T, dir string) {
				t.Helper()
				content := `mcp:
  name: no-command
  enable: true
  type: stdio
  command: []
`
				writeTestFile(t, dir, "no-command.yml", content)
			},
			expectedCount: 0,
			expectError:   false, // Invalid files are skipped
		},
		{
			name: "empty url for http",
			setupFiles: func(t *testing.T, dir string) {
				t.Helper()
				content := `mcp:
  name: no-url
  enable: true
  type: http
  url: ""
`
				writeTestFile(t, dir, "no-url.yml", content)
			},
			expectedCount: 0,
			expectError:   false, // Invalid files are skipped
		},
		{
			name: "mixed valid and invalid files",
			setupFiles: func(t *testing.T, dir string) {
				t.Helper()
				// Valid stdio
				validStdio := `mcp:
  name: valid-stdio
  enable: true
  type: stdio
  command: ["node", "server.js"]
`
				writeTestFile(t, dir, "valid-stdio.yml", validStdio)

				// Valid http
				validHTTP := `mcp:
  name: valid-http
  enable: true
  type: http
  url: https://api.example.com
`
				writeTestFile(t, dir, "valid-http.yml", validHTTP)

				// Invalid - empty name
				invalidName := `mcp:
  name: ""
  enable: true
  type: stdio
  command: ["node", "server.js"]
`
				writeTestFile(t, dir, "invalid-name.yml", invalidName)

				// Invalid - wrong type
				invalidType := `mcp:
  name: wrong-type
  enable: true
  type: grpc
  url: grpc://example.com
`
				writeTestFile(t, dir, "invalid-type.yml", invalidType)

				// Disabled but valid
				disabled := `mcp:
  name: disabled-server
  enable: false
  type: stdio
  command: ["python", "server.py"]
`
				writeTestFile(t, dir, "disabled.yml", disabled)
			},
			expectedCount:  3, // 2 valid enabled + 1 valid disabled (alphabetical by filename)
			expectedNames:  []string{"disabled-server", "valid-http", "valid-stdio"},
			expectedEnable: []bool{false, true, true},
			expectError:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Create temp directory
			dir := t.TempDir()
			mcpDir := filepath.Join(dir, "mcp")
			require.NoError(t, os.MkdirAll(mcpDir, 0o755))

			// Setup test files
			if tt.setupFiles != nil {
				tt.setupFiles(t, mcpDir)
			}

			// Create storage and load
			s := New(nil)
			err := s.Load(mcpDir)

			if tt.expectError {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)

			// Check all configs
			all := s.All()
			assert.Len(t, all, tt.expectedCount)

			if tt.expectedCount > 0 {
				for i, name := range tt.expectedNames {
					assert.Equal(t, name, all[i].Name)
					assert.Equal(t, tt.expectedEnable[i], all[i].Enable)
				}
			}
		})
	}
}

func TestStorage_Load_NonExistentDirectory(t *testing.T) {
	t.Parallel()

	s := New(nil)
	err := s.Load("/nonexistent/path/that/does/not/exist")

	// Non-existent directory should not be an error
	require.NoError(t, err)

	// Should have no configs
	all := s.All()
	assert.Nil(t, all)
}

func TestStorage_Enabled(t *testing.T) {
	t.Parallel()

	// Create temp directory with mixed configs
	dir := t.TempDir()
	mcpDir := filepath.Join(dir, "mcp")
	require.NoError(t, os.MkdirAll(mcpDir, 0o755))

	// Enabled config
	enabled := `mcp:
  name: enabled-server
  enable: true
  type: stdio
  command: ["node", "server.js"]
`
	writeTestFile(t, mcpDir, "enabled.yml", enabled)

	// Disabled config
	disabled := `mcp:
  name: disabled-server
  enable: false
  type: http
  url: https://api.example.com
`
	writeTestFile(t, mcpDir, "disabled.yml", disabled)

	// Another enabled config
	enabled2 := `mcp:
  name: another-enabled
  enable: true
  type: stdio
  command: ["python", "server.py"]
`
	writeTestFile(t, mcpDir, "enabled2.yml", enabled2)

	// Load configs
	s := New(nil)
	require.NoError(t, s.Load(mcpDir))

	// Check All() returns all configs
	all := s.All()
	assert.Len(t, all, 3)

	// Check Enabled() returns only enabled configs
	enabledConfigs := s.Enabled()
	assert.Len(t, enabledConfigs, 2)

	// Verify the enabled configs
	names := make([]string, len(enabledConfigs))
	for i, cfg := range enabledConfigs {
		names[i] = cfg.Name
		assert.True(t, cfg.Enable)
	}
	assert.Contains(t, names, "enabled-server")
	assert.Contains(t, names, "another-enabled")
	assert.NotContains(t, names, "disabled-server")
}

func TestStorage_All_ReturnsCopy(t *testing.T) {
	t.Parallel()

	// Create temp directory with a config
	dir := t.TempDir()
	mcpDir := filepath.Join(dir, "mcp")
	require.NoError(t, os.MkdirAll(mcpDir, 0o755))

	content := `mcp:
  name: test-server
  enable: true
  type: stdio
  command: ["node", "server.js"]
`
	writeTestFile(t, mcpDir, "test.yml", content)

	// Load configs
	s := New(nil)
	require.NoError(t, s.Load(mcpDir))

	// Get all configs
	all1 := s.All()
	require.Len(t, all1, 1)

	// Modify the returned slice
	all1[0].Name = "modified"

	// Get all configs again - should not be affected
	all2 := s.All()
	require.Len(t, all2, 1)
	assert.Equal(t, "test-server", all2[0].Name, "All() should return a copy, not a reference")
}

func TestStorage_All_EmptyStorage(t *testing.T) {
	t.Parallel()

	s := New(nil)
	all := s.All()
	assert.Nil(t, all)
}

func TestStorage_Enabled_DeepCopy(t *testing.T) {
	t.Parallel()

	// Create temp directory with a config that has Command and Env
	dir := t.TempDir()
	mcpDir := filepath.Join(dir, "mcp")
	require.NoError(t, os.MkdirAll(mcpDir, 0o755))

	content := `mcp:
  name: test-server
  enable: true
  type: stdio
  command: ["node", "server.js"]
  env:
    FOO: bar
    BAZ: qux
`
	writeTestFile(t, mcpDir, "test.yml", content)

	// Load configs
	s := New(nil)
	require.NoError(t, s.Load(mcpDir))

	// Get enabled configs
	result1 := s.Enabled()
	require.Len(t, result1, 1)

	// Mutate the returned Command slice
	result1[0].Command[0] = "MUTATED"

	// Mutate the returned Env map
	result1[0].Env["FOO"] = "MUTATED"
	result1[0].Env["NEW_KEY"] = "injected"

	// Get enabled configs again - should not be affected
	result2 := s.Enabled()
	require.Len(t, result2, 1)

	assert.Equal(t, "node", result2[0].Command[0], "Command slice should be deep-copied")
	assert.Equal(t, "server.js", result2[0].Command[1], "Command slice should be deep-copied")
	assert.Equal(t, "bar", result2[0].Env["FOO"], "Env map should be deep-copied")
	assert.Equal(t, "qux", result2[0].Env["BAZ"], "Env map should be deep-copied")
	assert.NotContains(t, result2[0].Env, "NEW_KEY", "Env map should be deep-copied")
}

func TestStorage_Enabled_EmptyStorage(t *testing.T) {
	t.Parallel()

	s := New(nil)
	enabled := s.Enabled()
	assert.Nil(t, enabled)
}

func TestStorage_TokenField(t *testing.T) {
	t.Parallel()

	// Create temp directory with a config that has a token
	dir := t.TempDir()
	mcpDir := filepath.Join(dir, "mcp")
	require.NoError(t, os.MkdirAll(mcpDir, 0o755))

	content := `mcp:
  name: test-server
  enable: true
  type: http
  url: https://api.example.com/mcp
  token: my-secret-bearer-token
`
	writeTestFile(t, mcpDir, "test.yml", content)

	// Load configs
	s := New(nil)
	require.NoError(t, s.Load(mcpDir))

	// Check All() returns the token
	all := s.All()
	require.Len(t, all, 1)
	assert.Equal(t, "my-secret-bearer-token", all[0].Token)

	// Check Enabled() returns the token
	enabled := s.Enabled()
	require.Len(t, enabled, 1)
	assert.Equal(t, "my-secret-bearer-token", enabled[0].Token)
}

// writeTestFile is a helper to write test YAML files.
func writeTestFile(t *testing.T, dir, filename, content string) {
	t.Helper()
	path := filepath.Join(dir, filename)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}
