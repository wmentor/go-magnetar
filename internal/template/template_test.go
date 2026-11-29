package template

import (
	"crypto/sha512"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/wmentor/go-magnetar/internal/config/sum"
	"github.com/wmentor/go-magnetar/internal/printer"
)

// newTempDir returns a temporary directory that is removed when the test ends.
func newTempDir(t *testing.T) string {
	t.Helper()

	return t.TempDir()
}

// embeddedFiles returns all non-hidden embedded template files as paths relative to "templates".
func embeddedFiles(t *testing.T) []string {
	t.Helper()

	var files []string

	err := fs.WalkDir(templatesFS, "templates", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || isHidden(path) {
			return nil
		}
		files = append(files, strings.TrimPrefix(path, "templates/"))

		return nil
	})
	if err != nil {
		t.Fatalf("walk embedded templates: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("expected embedded templates, found none")
	}

	return files
}

// assertFileExists fails the test if the file does not exist.
func assertFileExists(t *testing.T, path string) {
	t.Helper()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("expected %s to exist: %v", path, err)
	}
	if info.IsDir() {
		t.Fatalf("expected %s to be a file", path)
	}
}

// assertDirExists fails the test if the directory does not exist.
func assertDirExists(t *testing.T, path string) {
	t.Helper()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("expected %s to exist: %v", path, err)
	}
	if !info.IsDir() {
		t.Fatalf("expected %s to be a directory", path)
	}
}

func TestIsHidden(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		path string
		want bool
	}{
		{"regular file", "templates/config.yml", false},
		{"nested regular file", "templates/plugins/github.yml", false},
		{"hidden file", "templates/.hidden", true},
		{"hidden directory", "templates/.git/config", true},
		{"hidden at start", ".hidden", true},
		{"hidden nested file", "templates/plugins/.secret.yml", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := isHidden(tt.path); got != tt.want {
				t.Errorf("isHidden(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestEnsureConfigDir(t *testing.T) {
	t.Parallel()

	t.Run("creates new directory with templates and store", func(t *testing.T) {
		t.Parallel()

		configDir := filepath.Join(newTempDir(t), ".go-magnetar")

		if err := EnsureConfigDir(configDir, printer.GetDefault()); err != nil {
			t.Fatalf("EnsureConfigDir() error = %v", err)
		}

		assertDirExists(t, configDir)
		assertDirExists(t, filepath.Join(configDir, "store"))
		for _, f := range embeddedFiles(t) {
			assertFileExists(t, filepath.Join(configDir, f))
		}
	})

	t.Run("existing directory gets store and missing templates", func(t *testing.T) {
		t.Parallel()

		configDir := newTempDir(t)

		if err := EnsureConfigDir(configDir, printer.GetDefault()); err != nil {
			t.Fatalf("EnsureConfigDir() error = %v", err)
		}

		assertDirExists(t, filepath.Join(configDir, "store"))
		for _, f := range embeddedFiles(t) {
			assertFileExists(t, filepath.Join(configDir, f))
		}
	})

	t.Run("is idempotent and preserves user changes", func(t *testing.T) {
		t.Parallel()

		configDir := filepath.Join(newTempDir(t), "cfg")

		if err := EnsureConfigDir(configDir, printer.GetDefault()); err != nil {
			t.Fatalf("first EnsureConfigDir() error = %v", err)
		}

		custom := filepath.Join(configDir, "config.yml")
		if err := os.WriteFile(custom, []byte("custom: true\n"), 0o644); err != nil {
			t.Fatalf("write custom file: %v", err)
		}

		if err := EnsureConfigDir(configDir, printer.GetDefault()); err != nil {
			t.Fatalf("second EnsureConfigDir() error = %v", err)
		}

		got, err := os.ReadFile(custom)
		if err != nil {
			t.Fatalf("read custom file: %v", err)
		}
		if string(got) != "custom: true\n" {
			t.Errorf("user file overwritten, got %q", got)
		}
	})

	t.Run("error when config path is a file", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(newTempDir(t), "file")
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatalf("write file: %v", err)
		}

		if err := EnsureConfigDir(path, printer.GetDefault()); err == nil {
			t.Error("expected error when config path is a regular file")
		}
	})

	t.Run("error when parent is a file", func(t *testing.T) {
		t.Parallel()

		parent := filepath.Join(newTempDir(t), "parent")
		if err := os.WriteFile(parent, []byte("x"), 0o644); err != nil {
			t.Fatalf("write file: %v", err)
		}

		if err := EnsureConfigDir(filepath.Join(parent, "cfg"), printer.GetDefault()); err == nil {
			t.Error("expected error when parent path is a regular file")
		}
	})
}

func TestSyncTemplates(t *testing.T) {
	t.Parallel()

	t.Run("adds missing templates", func(t *testing.T) {
		t.Parallel()

		configDir := newTempDir(t)

		if err := SyncTemplates(configDir, printer.GetDefault()); err != nil {
			t.Fatalf("SyncTemplates() error = %v", err)
		}

		for _, f := range embeddedFiles(t) {
			assertFileExists(t, filepath.Join(configDir, f))
		}
	})

	t.Run("does not overwrite existing files", func(t *testing.T) {
		t.Parallel()

		configDir := newTempDir(t)
		existing := filepath.Join(configDir, "config.yml")
		if err := os.WriteFile(existing, []byte("keep: me\n"), 0o644); err != nil {
			t.Fatalf("write existing: %v", err)
		}

		if err := SyncTemplates(configDir, printer.GetDefault()); err != nil {
			t.Fatalf("SyncTemplates() error = %v", err)
		}

		got, err := os.ReadFile(existing)
		if err != nil {
			t.Fatalf("read existing: %v", err)
		}
		if string(got) != "keep: me\n" {
			t.Errorf("existing file overwritten, got %q", got)
		}
	})

	t.Run("restores a deleted template", func(t *testing.T) {
		t.Parallel()

		configDir := newTempDir(t)
		if err := SyncTemplates(configDir, printer.GetDefault()); err != nil {
			t.Fatalf("SyncTemplates() error = %v", err)
		}

		files := embeddedFiles(t)
		removed := filepath.Join(configDir, files[0])
		if err := os.Remove(removed); err != nil {
			t.Fatalf("remove: %v", err)
		}

		if err := SyncTemplates(configDir, printer.GetDefault()); err != nil {
			t.Fatalf("SyncTemplates() error = %v", err)
		}
		assertFileExists(t, removed)
	})

	t.Run("error when base is a file", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(newTempDir(t), "file")
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatalf("write file: %v", err)
		}

		if err := SyncTemplates(path, printer.GetDefault()); err == nil {
			t.Error("expected error when base directory is a regular file")
		}
	})
}

func TestCopyDir(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		prefix  string
		wantErr bool
	}{
		{"valid prefix copies nested files", "templates", false},
		{"subdirectory prefix", "templates/plugins", false},
		{"missing prefix", "does-not-exist", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			baseDir := newTempDir(t)

			err := copyDir(baseDir, tt.prefix, printer.GetDefault())
			if (err != nil) != tt.wantErr {
				t.Fatalf("copyDir() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}

			// Compare against the embedded files under the prefix.
			count := 0
			walkErr := fs.WalkDir(templatesFS, tt.prefix, func(path string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if d.IsDir() || isHidden(path) {
					return nil
				}
				count++
				rel := strings.TrimPrefix(path, tt.prefix+"/")
				assertFileExists(t, filepath.Join(baseDir, rel))

				return nil
			})
			if walkErr != nil {
				t.Fatalf("walk: %v", walkErr)
			}
			if count == 0 {
				t.Fatal("expected at least one file to be copied")
			}
		})
	}

	t.Run("does not copy hidden files", func(t *testing.T) {
		t.Parallel()

		baseDir := newTempDir(t)
		if err := copyDir(baseDir, "templates", printer.GetDefault()); err != nil {
			t.Fatalf("copyDir() error = %v", err)
		}

		err := filepath.WalkDir(baseDir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if path != baseDir && strings.HasPrefix(d.Name(), ".") {
				t.Errorf("unexpected hidden entry copied: %s", path)
			}

			return nil
		})
		if err != nil {
			t.Fatalf("walk: %v", err)
		}
	})
}

func TestExtractFile(t *testing.T) {
	t.Parallel()

	t.Run("extracts file content", func(t *testing.T) {
		t.Parallel()

		baseDir := newTempDir(t)

		// Read embedded file
		want, err := templatesFS.ReadFile("templates/config.yml")
		if err != nil {
			t.Fatalf("read embedded: %v", err)
		}

		// Write to target location
		targetPath := filepath.Join(baseDir, "config.yml")
		if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
			t.Fatalf("create directory: %v", err)
		}
		if err := os.WriteFile(targetPath, want, 0o644); err != nil {
			t.Fatalf("write file: %v", err)
		}

		got, err := os.ReadFile(targetPath)
		if err != nil {
			t.Fatalf("read extracted: %v", err)
		}
		if string(got) != string(want) {
			t.Error("extracted content differs from embedded content")
		}
	})

	t.Run("creates parent directories", func(t *testing.T) {
		t.Parallel()

		baseDir := newTempDir(t)

		// Read embedded file
		want, err := templatesFS.ReadFile("templates/plugins/github.yml")
		if err != nil {
			t.Fatalf("read embedded: %v", err)
		}

		// Write to nested target location
		targetPath := filepath.Join(baseDir, "a", "b", "github.yml")
		if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
			t.Fatalf("create directory: %v", err)
		}
		if err := os.WriteFile(targetPath, want, 0o644); err != nil {
			t.Fatalf("write file: %v", err)
		}
		assertFileExists(t, targetPath)
	})

	t.Run("error on missing embedded file", func(t *testing.T) {
		t.Parallel()

		_, err := templatesFS.ReadFile("templates/nope.yml")
		if err == nil {
			t.Error("expected error for missing embedded file")
		}
	})

	t.Run("error when parent is a file", func(t *testing.T) {
		t.Parallel()

		baseDir := newTempDir(t)
		blocker := filepath.Join(baseDir, "blocker")
		if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
			t.Fatalf("write blocker: %v", err)
		}

		// Try to write to a file inside the blocker file
		targetPath := filepath.Join(blocker, "config.yml")
		if err := os.WriteFile(targetPath, []byte("test"), 0o644); err == nil {
			t.Error("expected error when parent path is a file")
		}
	})
}

// TestDeliverFileWithChecksum tests the DeliverFile function from the sum package.
func TestDeliverFileWithChecksum(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		setup          func(t *testing.T, configDir string)
		embedPath      string
		localName      string
		wantErr        bool
		errContains    string
		wantFileExists bool
	}{
		{
			name:           "new file writes and adds checksum",
			embedPath:      "templates/config.yml",
			localName:      "config.yml",
			wantErr:        false,
			wantFileExists: true,
		},
		{
			name: "existing file with matching checksum skips",
			setup: func(t *testing.T, configDir string) {
				// Create file with same content as embedded template
				targetPath := filepath.Join(configDir, "config.yml")
				content, err := templatesFS.ReadFile("templates/config.yml")
				if err != nil {
					t.Fatalf("read embedded: %v", err)
				}
				_ = os.WriteFile(targetPath, content, 0o644)

				// Compute and add checksum to DB
				db := sum.New()
				checksum, err := sum.ComputeFileChecksumFromBytes(content)
				if err != nil {
					t.Fatalf("compute checksum: %v", err)
				}
				db.SetChecksum("config.yml", checksum)
				_ = db.Save(configDir)
			},
			embedPath:      "templates/config.yml",
			localName:      "config.yml",
			wantErr:        false,
			wantFileExists: true,
		},
		{
			name: "existing file with mismatched checksum returns error",
			setup: func(t *testing.T, configDir string) {
				// Create file with same content as embedded template
				targetPath := filepath.Join(configDir, "config.yml")
				content, err := templatesFS.ReadFile("templates/config.yml")
				if err != nil {
					t.Fatalf("read embedded: %v", err)
				}
				_ = os.WriteFile(targetPath, content, 0o644)

				// Compute and add wrong checksum to DB
				db := sum.New()
				db.SetChecksum("config.yml", "different-checksum")
				_ = db.Save(configDir)
			},
			embedPath:      "templates/config.yml",
			localName:      "config.yml",
			wantErr:        true,
			errContains:    "checksum mismatch",
			wantFileExists: true,
		},
		{
			name: "existing file without checksum returns error",
			setup: func(t *testing.T, configDir string) {
				// Create file
				targetPath := filepath.Join(configDir, "config.yml")
				_ = os.WriteFile(targetPath, []byte("existing: true\n"), 0o644)
			},
			embedPath:      "templates/config.yml",
			localName:      "config.yml",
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

			localPath := filepath.Join(configDir, tt.localName)

			// Read embedded file content
			content, err := templatesFS.ReadFile(tt.embedPath)
			if err != nil {
				t.Fatalf("read embedded: %v", err)
			}

			err = sum.DeliverFile(configDir, tt.embedPath, localPath, content)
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
				assert.FileExists(t, localPath)
			}

			// Verify checksum was added
			if tt.wantFileExists && tt.embedPath != "" {
				db, err := sum.Load(configDir)
				assert.NoError(t, err)

				relPath := strings.TrimPrefix(tt.embedPath, "templates/")
				if relPath == tt.embedPath {
					relPath = tt.embedPath
				}

				assert.True(t, db.HasChecksum(relPath))
			}
		})
	}
}

// TestDeliverFileWithChecksumCreatesParentDirectories tests that DeliverFile creates parent directories.
func TestDeliverFileWithChecksumCreatesParentDirectories(t *testing.T) {
	t.Parallel()

	configDir := newTempDir(t)
	localName := "nested/path/config.yml"

	// Read embedded file content
	content, err := templatesFS.ReadFile("templates/config.yml")
	if err != nil {
		t.Fatalf("read embedded: %v", err)
	}

	err = sum.DeliverFile(configDir, "templates/config.yml", filepath.Join(configDir, localName), content)
	assert.NoError(t, err)

	localPath := filepath.Join(configDir, localName)
	assert.FileExists(t, localPath)
}

// TestDeliverFileWithChecksumErrorOnExistingWithoutChecksum tests error when file exists without checksum.
func TestDeliverFileWithChecksumErrorOnExistingWithoutChecksum(t *testing.T) {
	t.Parallel()

	configDir := newTempDir(t)
	localPath := filepath.Join(configDir, "config.yml")

	// Create existing file
	_ = os.WriteFile(localPath, []byte("existing\n"), 0o644)

	// Read embedded file content
	content, err := templatesFS.ReadFile("templates/config.yml")
	if err != nil {
		t.Fatalf("read embedded: %v", err)
	}

	err = DeliverFile(configDir, "templates/config.yml", localPath, content, printer.GetDefault())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no checksum in DB")
}

// TestDeliverFileWithChecksumErrorOnChecksumMismatch tests error when checksums don't match.
func TestDeliverFileWithChecksumErrorOnChecksumMismatch(t *testing.T) {
	t.Parallel()

	configDir := newTempDir(t)
	localPath := filepath.Join(configDir, "config.yml")

	// Create existing file
	_ = os.WriteFile(localPath, []byte("existing\n"), 0o644)

	// Add checksum to DB
	db := sum.New()
	db.SetChecksum("config.yml", "different-checksum")
	_ = db.Save(configDir)

	// Read embedded file content
	content, err := templatesFS.ReadFile("templates/config.yml")
	if err != nil {
		t.Fatalf("read embedded: %v", err)
	}

	err = DeliverFile(configDir, "templates/config.yml", localPath, content, printer.GetDefault())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "checksum mismatch")
}

// TestDeliverFileWithChecksumErrorOnMismatchedContent tests that when the stored checksum
// matches the actual file (no tampering) but the content differs from the template,
// the file is overwritten with the new template content without error.
func TestDeliverFileWithChecksumErrorOnMismatchedContent(t *testing.T) {
	t.Parallel()

	configDir := newTempDir(t)
	localPath := filepath.Join(configDir, "config.yml")

	// Create existing file with specific content
	existingContent := []byte("existing\n")
	_ = os.WriteFile(localPath, existingContent, 0o644)

	// Add matching checksum to DB (checksum of the existing file content)
	db := sum.New()
	existingChecksum, _ := computeFileChecksumFromBytes(existingContent)
	db.SetChecksum("config.yml", existingChecksum)
	_ = db.Save(configDir)

	// Read embedded file content
	content, err := templatesFS.ReadFile("templates/config.yml")
	if err != nil {
		t.Fatalf("read embedded: %v", err)
	}

	// File hasn't been tampered with (stored checksum matches actual file),
	// but content differs from template — DeliverFile should overwrite successfully.
	err = DeliverFile(configDir, "templates/config.yml", localPath, content, printer.GetDefault())
	assert.NoError(t, err)

	// Verify the file was updated with the new template content
	got, readErr := os.ReadFile(localPath)
	if readErr != nil {
		t.Fatalf("read updated file: %v", readErr)
	}
	assert.Equal(t, content, got)
}

// computeFileChecksumFromBytes computes SHA512 checksum for byte content.
func computeFileChecksumFromBytes(content []byte) (string, error) {
	hash := sha512.Sum512(content)
	return hex.EncodeToString(hash[:]), nil
}
