package cmd

import (
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pkg/errors"

	"github.com/wmentor/go-magnetar/internal/config"
)

func TestLoadConfig(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.yml")
	data := `version: "1.0"
profile: work

profiles:
  work:
    llm:
      model: work-model
  home:
    llm:
      model: home-model
`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name        string
		path        string
		profile     string
		wantProfile string
		wantModel   string
		wantErr     error
		wantErrText string
	}{
		{
			name:        "keeps the profile of the config file without a flag",
			path:        path,
			wantProfile: "work",
			wantModel:   "work-model",
		},
		{
			name:        "applies a known profile",
			path:        path,
			profile:     "home",
			wantProfile: "home",
			wantModel:   "home-model",
		},
		{
			name:        "rejects an unknown profile",
			path:        path,
			profile:     "nonexistent",
			wantErr:     config.ErrProfileNotFound,
			wantErrText: `set profile "nonexistent": profile not found`,
		},
		{
			name:        "returns the error of a missing config file",
			path:        filepath.Join(t.TempDir(), "missing.yml"),
			profile:     "home",
			wantErr:     fs.ErrNotExist,
			wantErrText: "missing.yml",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg, err := loadConfig(tt.path, tt.profile)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("loadConfig error = %v, want %v", err, tt.wantErr)
			}
			if err != nil {
				if !strings.Contains(err.Error(), tt.wantErrText) {
					t.Errorf("loadConfig error = %q, want it to contain %q", err, tt.wantErrText)
				}
				return
			}
			if got := cfg.Profile(); got != tt.wantProfile {
				t.Errorf("Profile() = %q, want %q", got, tt.wantProfile)
			}
			if got := cfg.ProfileParamString("llm.model"); got != tt.wantModel {
				t.Errorf("llm.model = %q, want %q", got, tt.wantModel)
			}
		})
	}
}

func TestSkillDirs(t *testing.T) {
	t.Parallel()

	usr, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name      string
		configDir string
		want      []string // lowest priority first
	}{
		{
			name:      "default config directory",
			configDir: usr.HomeDir + "/.go-magnetar",
			want: []string{
				usr.HomeDir + "/.claude/skills",
				usr.HomeDir + "/.agents/skills",
				usr.HomeDir + "/.go-magnetar/skills",
				"/src/app/.claude/skills",
				"/src/app/.agents/skills",
				"/src/app/.go-magnetar/skills",
			},
		},
		{
			name:      "custom config directory",
			configDir: "/etc/magnetar",
			want: []string{
				usr.HomeDir + "/.claude/skills",
				usr.HomeDir + "/.agents/skills",
				"/etc/magnetar/skills",
				"/src/app/.claude/skills",
				"/src/app/.agents/skills",
				"/src/app/.go-magnetar/skills",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := skillDirs(tt.configDir, "/src/app"); !slices.Equal(got, tt.want) {
				t.Errorf("skillDirs = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReadFileInput(t *testing.T) {
	t.Parallel()

	t.Run("reads stdin when filename is dash", func(t *testing.T) {
		got, err := readFileInput("-", strings.NewReader("from stdin"))
		if err != nil {
			t.Fatalf("readFileInput returned error: %v", err)
		}
		if string(got) != "from stdin" {
			t.Fatalf("readFileInput = %q, want %q", got, "from stdin")
		}
	})

	t.Run("reads named file", func(t *testing.T) {
		path := filepath.Join("testdata", "prompt.txt")

		got, err := readFileInput(path, strings.NewReader("ignored stdin"))
		if err != nil {
			t.Fatalf("readFileInput returned error: %v", err)
		}
		if string(got) != "from file\n" {
			t.Fatalf("readFileInput = %q, want %q", got, "from file\n")
		}
	})
}

func TestVersionString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		wantPrefix string
		wantExtra  bool
	}{
		{
			name:       "has application name prefix and a version",
			wantPrefix: "go-magnetar ",
			wantExtra:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := versionString()
			if !strings.HasPrefix(got, tt.wantPrefix) {
				t.Fatalf("versionString() = %q, want prefix %q", got, tt.wantPrefix)
			}
			if tt.wantExtra && strings.TrimSpace(strings.TrimPrefix(got, tt.wantPrefix)) == "" {
				t.Fatalf("versionString() = %q, want a non-empty version", got)
			}
		})
	}
}
