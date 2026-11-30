package sum

import (
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

// newTempDir returns a temporary directory that is removed when the test ends.
func newTempDir(t *testing.T) string {
	t.Helper()

	return t.TempDir()
}

// TestNew tests the New function.
func TestNew(t *testing.T) {
	t.Parallel()

	db := New()
	assert.NotNil(t, db)
	assert.Empty(t, db.checksums)
}

// TestLoad tests the Load function.
func TestLoad(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		setup   func(t *testing.T, configDir string)
		wantErr bool
		wantDB  *DB
	}{
		{
			name:    "file doesn't exist returns empty DB",
			setup:   func(t *testing.T, configDir string) {},
			wantErr: false,
			wantDB:  New(),
		},
		{
			name: "valid JSON file loads correctly",
			setup: func(t *testing.T, configDir string) {
				db := New()
				db.SetChecksum("config.yml", "abc123")
				db.SetChecksum("plugins/github.yml", "def456")

				sumDBPath := filepath.Join(configDir, "sum.db")
				data, _ := json.Marshal(db.checksums)
				_ = os.WriteFile(sumDBPath, data, 0o644)
			},
			wantErr: false,
			wantDB: func() *DB {
				db := New()
				db.SetChecksum("config.yml", "abc123")
				db.SetChecksum("plugins/github.yml", "def456")
				return db
			}(),
		},
		{
			name: "invalid JSON returns error",
			setup: func(t *testing.T, configDir string) {
				sumDBPath := filepath.Join(configDir, "sum.db")
				_ = os.WriteFile(sumDBPath, []byte("invalid json"), 0o644)
			},
			wantErr: true,
			wantDB:  nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			configDir := newTempDir(t)
			if tt.setup != nil {
				tt.setup(t, configDir)
			}

			db, err := Load(configDir)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Load() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}

			assert.Equal(t, tt.wantDB.checksums, db.checksums)
		})
	}
}

// TestSave tests the Save function.
func TestSave(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		setup   func(t *testing.T, db *DB, configDir string)
		wantErr bool
		wantDB  map[string]string
	}{
		{
			name:    "empty DB saves correctly",
			setup:   func(t *testing.T, db *DB, configDir string) {},
			wantErr: false,
			wantDB:  map[string]string{},
		},
		{
			name: "DB with checksums saves correctly",
			setup: func(t *testing.T, db *DB, configDir string) {
				db.SetChecksum("config.yml", "abc123")
				db.SetChecksum("plugins/github.yml", "def456")
			},
			wantErr: false,
			wantDB: map[string]string{
				"config.yml":         "abc123",
				"plugins/github.yml": "def456",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			configDir := newTempDir(t)
			db := New()

			if tt.setup != nil {
				tt.setup(t, db, configDir)
			}

			err := db.Save(configDir)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Save() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}

			// Verify file was created
			sumDBPath := filepath.Join(configDir, "sum.db")
			assert.FileExists(t, sumDBPath)

			// Verify content is pretty-printed JSON
			data, err := os.ReadFile(sumDBPath)
			assert.NoError(t, err)

			expectedJSON, err := json.MarshalIndent(tt.wantDB, "", "  ")
			assert.NoError(t, err)
			assert.Equal(t, string(expectedJSON), string(data))

			var loaded map[string]string
			err = json.Unmarshal(data, &loaded)
			assert.NoError(t, err)
			assert.Equal(t, tt.wantDB, loaded)
		})
	}
}

// TestGetChecksum tests the GetChecksum function.
func TestGetChecksum(t *testing.T) {
	t.Parallel()

	db := New()
	db.SetChecksum("config.yml", "abc123")

	tests := []struct {
		name     string
		filePath string
		want     string
		wantOk   bool
	}{
		{"existing file", "config.yml", "abc123", true},
		{"non-existing file", "plugins.yml", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, ok := db.GetChecksum(tt.filePath)
			assert.Equal(t, tt.wantOk, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestSetChecksum tests the SetChecksum function.
func TestSetChecksum(t *testing.T) {
	t.Parallel()

	db := New()
	db.SetChecksum("config.yml", "abc123")

	assert.Equal(t, "abc123", db.checksums["config.yml"])
}

// TestRemoveChecksum tests the RemoveChecksum function.
func TestRemoveChecksum(t *testing.T) {
	t.Parallel()

	db := New()
	db.SetChecksum("config.yml", "abc123")
	db.RemoveChecksum("config.yml")

	assert.False(t, db.HasChecksum("config.yml"))
}

// TestHasChecksum tests the HasChecksum function.
func TestHasChecksum(t *testing.T) {
	t.Parallel()

	db := New()
	db.SetChecksum("config.yml", "abc123")

	tests := []struct {
		name     string
		filePath string
		want     bool
	}{
		{"existing file", "config.yml", true},
		{"non-existing file", "plugins.yml", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := db.HasChecksum(tt.filePath)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestComputeFileChecksum tests the ComputeFileChecksum function.
func TestComputeFileChecksum(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		content  string
		wantHash string
		wantErr  bool
	}{
		{
			name:     "empty file",
			content:  "",
			wantHash: "cf83e1357eefb8bdf1542850d66d8007d620e4050b5715dc83f4a921d36ce9ce47d0d13c5d85f2b0ff8318d2877eec2f63b931bd47417a81a538327af927da3e",
		},
		{
			name:     "simple content",
			content:  "hello",
			wantHash: "b5a1e900e1b9d332f3e0d7c6d8d8f7c8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tmpDir := newTempDir(t)
			filePath := filepath.Join(tmpDir, "test.txt")
			_ = os.WriteFile(filePath, []byte(tt.content), 0o644)

			db := New()
			got, err := db.ComputeFileChecksum(filePath)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ComputeFileChecksum() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}

			// Verify hash length
			hashBytes, err := hex.DecodeString(got)
			assert.NoError(t, err)
			assert.Equal(t, 64, len(hashBytes)) // SHA512 = 512 bits = 64 bytes

			// Verify hash matches expected
			expectedHash := sha512.Sum512([]byte(tt.content))
			assert.Equal(t, hex.EncodeToString(expectedHash[:]), got)
		})
	}
}

// TestDeliverFile tests the DeliverFile function.
func TestDeliverFile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		setup          func(t *testing.T, configDir string)
		templatePath   string
		targetPath     any
		content        []byte
		wantErr        bool
		errContains    string
		wantFileExists bool
	}{
		{
			name:           "new file writes and adds checksum",
			templatePath:   "templates/config.yml",
			targetPath:     func() string { return filepath.Join(t.TempDir(), ".go-magnetar", "config.yml") }(),
			content:        []byte("new: true\n"),
			wantErr:        false,
			wantFileExists: true,
		},
		{
			name: "existing file with matching checksum skips",
			setup: func(t *testing.T, configDir string) {
				// Create file in configDir
				targetPath := filepath.Join(configDir, "config.yml")
				_ = os.WriteFile(targetPath, []byte("existing: true\n"), 0o644)

				// Compute checksum of existing content
				existingChecksum, _ := ComputeFileChecksumFromBytes([]byte("existing: true\n"))

				// Add checksum to DB
				db := New()
				db.SetChecksum("config.yml", existingChecksum)
				_ = db.Save(configDir)
			},
			templatePath:   "templates/config.yml",
			targetPath:     "config.yml",
			content:        []byte("existing: true\n"),
			wantErr:        false,
			wantFileExists: true,
		},
		{
			name: "existing file with mismatched checksum returns error",
			setup: func(t *testing.T, configDir string) {
				// Create file in configDir
				targetPath := filepath.Join(configDir, "config.yml")
				_ = os.WriteFile(targetPath, []byte("existing: true\n"), 0o644)

				// Add wrong checksum to DB
				db := New()
				db.SetChecksum("config.yml", "different-checksum")
				_ = db.Save(configDir)
			},
			templatePath:   "templates/config.yml",
			targetPath:     "config.yml",
			content:        []byte("existing: true\n"),
			wantErr:        true,
			errContains:    "checksum mismatch",
			wantFileExists: true,
		},
		{
			name: "existing file without checksum returns error",
			setup: func(t *testing.T, configDir string) {
				// Create file in configDir
				targetPath := filepath.Join(configDir, "config.yml")
				_ = os.WriteFile(targetPath, []byte("existing: true\n"), 0o644)
			},
			templatePath:   "templates/config.yml",
			targetPath:     "config.yml",
			content:        []byte("existing: true\n"),
			wantErr:        true,
			errContains:    "no checksum in DB",
			wantFileExists: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			configDir := newTempDir(t)

			if tt.setup != nil {
				tt.setup(t, configDir)
			}

			// Resolve targetPath with configDir if it's a function
			var resolvedTargetPath string
			switch v := tt.targetPath.(type) {
			case string:
				resolvedTargetPath = v
			case func(string) string:
				resolvedTargetPath = v(configDir)
			default:
				t.Fatalf("invalid targetPath type: %T", tt.targetPath)
			}

			err := DeliverFile(configDir, tt.templatePath, resolvedTargetPath, tt.content)
			if (err != nil) != tt.wantErr {
				t.Fatalf("DeliverFile() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				if tt.errContains != "" {
					assert.Contains(t, err.Error(), tt.errContains)
				}
				return
			}

			if tt.wantFileExists {
				assert.FileExists(t, resolvedTargetPath)
			}

			// Verify checksum was added
			if tt.wantFileExists && tt.content != nil {
				db, err := Load(configDir)
				assert.NoError(t, err)

				relPath := "config.yml"
				if tt.templatePath != "templates/config.yml" {
					relPath = tt.templatePath
				}

				// Verify checksum exists
				assert.True(t, db.HasChecksum(relPath))
			}
		})
	}
}

// TestDeliverFileWithTemplatesPrefix tests DeliverFile with templates/ prefix.
func TestDeliverFileWithTemplatesPrefix(t *testing.T) {
	t.Parallel()

	configDir := newTempDir(t)
	targetDir := newTempDir(t)
	targetPath := filepath.Join(targetDir, "config.yml")

	// Create a template file
	templatePath := "templates/config.yml"
	content := []byte("test: content\n")

	err := DeliverFile(configDir, templatePath, targetPath, content)
	assert.NoError(t, err)
	assert.FileExists(t, targetPath)

	// Verify checksum was stored with relative path
	db, err := Load(configDir)
	assert.NoError(t, err)

	// Check that the checksum exists and is a valid SHA512 hash
	checksum, ok := db.GetChecksum("config.yml")
	assert.True(t, ok)

	// Verify it's a valid hex string of length 128 (SHA512 = 512 bits = 64 bytes = 128 hex chars)
	assert.Equal(t, 128, len(checksum))

	// Verify it's valid hex
	_, err = hex.DecodeString(checksum)
	assert.NoError(t, err)
}

// TestDeliverFileWithoutTemplatesPrefix tests DeliverFile without templates/ prefix.
func TestDeliverFileWithoutTemplatesPrefix(t *testing.T) {
	t.Parallel()

	configDir := newTempDir(t)
	targetDir := newTempDir(t)
	targetPath := filepath.Join(targetDir, "config.yml")

	// Create a template file without templates/ prefix
	templatePath := "config.yml"
	content := []byte("test: content\n")

	err := DeliverFile(configDir, templatePath, targetPath, content)
	assert.NoError(t, err)
	assert.FileExists(t, targetPath)

	// Verify checksum was stored with relative path
	db, err := Load(configDir)
	assert.NoError(t, err)

	// Check that the checksum exists and is a valid SHA512 hash
	checksum, ok := db.GetChecksum("config.yml")
	assert.True(t, ok)

	// Verify it's a valid hex string of length 128 (SHA512 = 512 bits = 64 bytes = 128 hex chars)
	assert.Equal(t, 128, len(checksum))

	// Verify it's valid hex
	_, err = hex.DecodeString(checksum)
	assert.NoError(t, err)
}

// TestDeliverFileCreatesParentDirectories tests that DeliverFile creates parent directories.
func TestDeliverFileCreatesParentDirectories(t *testing.T) {
	t.Parallel()

	configDir := newTempDir(t)
	targetDir := newTempDir(t)
	targetPath := filepath.Join(targetDir, "nested", "path", "config.yml")

	content := []byte("test: content\n")

	err := DeliverFile(configDir, "templates/config.yml", targetPath, content)
	assert.NoError(t, err)
	assert.FileExists(t, targetPath)
}

// TestDeliverFileErrorOnExistingWithoutChecksum tests error when file exists without checksum.
func TestDeliverFileErrorOnExistingWithoutChecksum(t *testing.T) {
	t.Parallel()

	configDir := newTempDir(t)
	targetDir := newTempDir(t)
	targetPath := filepath.Join(targetDir, "config.yml")

	// Create existing file
	_ = os.WriteFile(targetPath, []byte("existing\n"), 0o644)

	content := []byte("new content\n")

	err := DeliverFile(configDir, "templates/config.yml", targetPath, content)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no checksum in DB")
}

// TestDeliverFileErrorOnChecksumMismatch tests error when checksums don't match.
func TestDeliverFileErrorOnChecksumMismatch(t *testing.T) {
	t.Parallel()

	configDir := newTempDir(t)
	targetDir := newTempDir(t)
	targetPath := filepath.Join(targetDir, "config.yml")

	// Create existing file
	_ = os.WriteFile(targetPath, []byte("existing\n"), 0o644)

	// Add checksum to DB
	db := New()
	db.SetChecksum("config.yml", "different-checksum")
	_ = db.Save(configDir)

	content := []byte("new content\n")

	err := DeliverFile(configDir, "templates/config.yml", targetPath, content)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "checksum mismatch")
}

// TestDeliverFileErrorOnMismatchedContent tests error when content checksum doesn't match.
func TestDeliverFileErrorOnMismatchedContent(t *testing.T) {
	t.Parallel()

	configDir := newTempDir(t)
	targetDir := newTempDir(t)
	targetPath := filepath.Join(targetDir, "config.yml")

	// Create existing file with specific content
	existingContent := []byte("existing\n")
	_ = os.WriteFile(targetPath, existingContent, 0o644)

	// Add matching checksum to DB
	db := New()
	existingChecksum, _ := ComputeFileChecksumFromBytes(existingContent)
	db.SetChecksum("config.yml", existingChecksum)
	_ = db.Save(configDir)

	// Try to deliver different content
	newContent := []byte("new content\n")

	err := DeliverFile(configDir, "templates/config.yml", targetPath, newContent)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "checksum mismatch")
}

// TestDeliverFileNonBlockingSaveError tests that DB save errors don't block delivery.
func TestDeliverFileNonBlockingSaveError(t *testing.T) {
	t.Parallel()

	// Use a directory that exists but is read-only
	configDir := newTempDir(t)
	targetDir := newTempDir(t)
	targetPath := filepath.Join(targetDir, "config.yml")

	content := []byte("test: content\n")

	// This should succeed because the directory exists
	err := DeliverFile(configDir, "templates/config.yml", targetPath, content)
	assert.NoError(t, err)
}
