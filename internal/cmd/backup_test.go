package cmd

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alecthomas/kong"
	"github.com/pkg/errors"

	"github.com/wmentor/go-magnetar/internal/backup"
	"github.com/wmentor/go-magnetar/internal/printer"
)

func TestBackupFlags(t *testing.T) {
	t.Parallel()

	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	file := filepath.Join(wd, "file.zip")

	tests := []struct {
		name        string
		args        []string
		wantBackup  fileFlag
		wantRestore string
		wantPrompt  []string
		wantErr     bool
	}{
		{name: "neither flag", args: []string{"hello"}, wantPrompt: []string{"hello"}},
		{name: "backup without a file", args: []string{"--backup"}, wantBackup: fileFlag{Given: true}},
		{name: "backup before another flag", args: []string{"--backup", "--config-dir", "cfg"}, wantBackup: fileFlag{Given: true}},
		{name: "backup to a relative path", args: []string{"--backup", "file.zip"}, wantBackup: fileFlag{Given: true, Path: file}},
		{name: "backup to an absolute path", args: []string{"--backup", file}, wantBackup: fileFlag{Given: true, Path: file}},
		{name: "backup with an equals sign", args: []string{"--backup=file.zip"}, wantBackup: fileFlag{Given: true, Path: file}},
		{
			name:       "backup with a prompt",
			args:       []string{"--backup", "file.zip", "hello"},
			wantBackup: fileFlag{Given: true, Path: file},
			wantPrompt: []string{"hello"},
		},
		{name: "restore from a relative path", args: []string{"--restore", "file.zip"}, wantRestore: file},
		{name: "restore from an absolute path", args: []string{"--restore", file}, wantRestore: file},
		{name: "restore without a file", args: []string{"--restore"}, wantErr: true},
		{name: "backup and restore", args: []string{"--backup", "file.zip", "--restore", "file.zip"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			root := &cli{}

			parser, err := kong.New(root)
			if err != nil {
				t.Fatal(err)
			}

			_, err = parser.Parse(tt.args)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Parse() error = %v, wantErr %v", err, tt.wantErr)
			}

			if tt.wantErr {
				return
			}

			if root.Backup != tt.wantBackup {
				t.Errorf("Backup = %+v, want %+v", root.Backup, tt.wantBackup)
			}

			if root.Restore != tt.wantRestore {
				t.Errorf("Restore = %q, want %q", root.Restore, tt.wantRestore)
			}

			if !slices.Equal(root.Prompt, tt.wantPrompt) {
				t.Errorf("Prompt = %q, want %q", root.Prompt, tt.wantPrompt)
			}
		})
	}
}

func TestBackupFlow(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	config := filepath.Join(dir, "config.yml")
	archive := filepath.Join(t.TempDir(), "file.zip")

	if err := os.WriteFile(config, []byte("saved"), 0o600); err != nil {
		t.Fatal(err)
	}

	var out, warnings bytes.Buffer

	p := printer.New(&warnings, false)

	if err := backupFlow(&Globals{ConfigDir: dir, Backup: fileFlag{Given: true, Path: archive}}, &out, p); err != nil {
		t.Fatalf("backup error = %v", err)
	}

	if err := os.WriteFile(config, []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := backupFlow(&Globals{ConfigDir: dir, Restore: archive}, &out, p); err != nil {
		t.Fatalf("restore error = %v", err)
	}

	if got, err := os.ReadFile(config); err != nil || string(got) != "saved" {
		t.Errorf("restored config.yml = %q, %v, want %q", got, err, "saved")
	}

	if want := "Saved " + dir + " to " + archive + "\nRestored " + dir + " from " + archive + "\n"; out.String() != want {
		t.Errorf("output = %q, want %q", out.String(), want)
	}

	if !strings.Contains(warnings.String(), "config.yml") {
		t.Errorf("warnings = %q, want config.yml in the list of overwritten files", warnings.String())
	}
}

func TestBackupFlow_Errors(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	missing := filepath.Join(dir, "missing")

	tests := []struct {
		name    string
		globals Globals
		want    string
	}{
		{
			name:    "backup with a prompt",
			globals: Globals{ConfigDir: dir, Backup: fileFlag{Given: true}, Prompt: []string{"hello"}},
			want:    `--backup and --restore don't accept a prompt: ["hello"]`,
		},
		{
			name:    "restore with a prompt",
			globals: Globals{ConfigDir: dir, Restore: missing, Prompt: []string{"hello"}},
			want:    `--backup and --restore don't accept a prompt: ["hello"]`,
		},
		{
			name:    "failed backup",
			globals: Globals{ConfigDir: missing, Backup: fileFlag{Given: true}},
			want:    "backup failed: config directory " + missing,
		},
		{
			name:    "failed restore",
			globals: Globals{ConfigDir: dir, Restore: missing},
			want:    "restore failed: archive " + missing,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var out bytes.Buffer

			err := backupFlow(&tt.globals, &out, printer.New(io.Discard, false))
			if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
				t.Errorf("backupFlow() error = %v, want %q", err, tt.want)
			}

			if out.Len() > 0 {
				t.Errorf("unexpected output: %s", out.String())
			}
		})
	}
}

// The test isn't parallel because it changes os.Args.
func TestExecute_BackupKeepsConfigDirUntouched(t *testing.T) {
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "missing")

	args := os.Args

	t.Cleanup(func() { os.Args = args })

	os.Args = []string{"go-magnetar", "--config-dir", dir, "--backup", filepath.Join(tmp, "file.zip")}

	if err := Execute(); !errors.Is(err, backup.ErrNoConfig) {
		t.Errorf("Execute() error = %v, want %v", err, backup.ErrNoConfig)
	}

	if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("config directory after the error: got %v, want %v", err, fs.ErrNotExist)
	}
}
