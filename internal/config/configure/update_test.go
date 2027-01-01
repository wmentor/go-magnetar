package configure

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wmentor/go-magnetar/internal/config/sum"
)

// TestSaveExistingConfig checks what Save makes of a config.yml that is there
// already. In every row, the API key is what the wizard has changed.
func TestSaveExistingConfig(t *testing.T) {
	t.Parallel()

	const (
		header   = "version: \"1.0\"\nprofile: default\n"
		profiles = "profiles:\n  default:\n    llm:\n"
		oldLLM   = `      base_url: https://api.example.com/v1
      api_key: old-key
      model: my-model
      context: 1000
`
		// what a default profile without any LLM settings gets
		defaultLLM = `      base_url: https://api.openai.com/v1
      api_key: new-key
      model: gpt-4o
      context: 128000
      temperature: 0.3
      top_p: 0.95
`
		work = "  work:\n    llm:\n      api_key: work-key\n"
		own  = `# my settings
version: "1.0"

language: german   # for the team
profile: default

profiles:
  # default comes first
  default:
    llm:
      api_key: old-key   # my own
      base_url: https://api.example.com/v1
      model: my-model
      context: 1_000
      # reasoning_effort: low

  # home:
  #   llm:
  #     model: home-model
  work:
    llm:
      api_key: work-key

rag:
  enable: true
# the end
`
	)
	newLLM := strings.Replace(oldLLM, "old-key", "new-key", 1)

	tests := []struct {
		name    string
		content string
		created string // what go-magnetar has written to config.yml itself, according to sum.db
		apiKey  string // new-key if empty
		want    string
	}{
		{
			name:    "only the key changes",
			content: own,
			want:    strings.Replace(own, "old-key", "new-key", 1),
		},
		{
			name:    "nothing has changed",
			content: own,
			apiKey:  "old-key",
			want:    own,
		},
		{
			name:    "windows line endings",
			content: strings.ReplaceAll(own, "\n", "\r\n"),
			want:    strings.ReplaceAll(strings.Replace(own, "old-key", "new-key", 1), "\n", "\r\n"),
		},
		{
			name:    "line endings that only yaml counts",
			content: header + "# one\u2028# two\n" + profiles + "      api_key: old-key\n",
			want:    header + "# one\n# two\n" + profiles + "      api_key: new-key\n",
		},
		{
			name:    "old mac line endings",
			content: strings.ReplaceAll(header+profiles+oldLLM+"profiles.default.llm.api.key: other-key\n", "\n", "\r"),
			want:    header + profiles + newLLM,
		},
		{
			name:    "quotes stay",
			content: strings.Replace(own, "old-key", "'old-key'", 1),
			want:    strings.Replace(own, "old-key", "'new-key'", 1),
		},
		{
			name:    "quotes are added if they are needed",
			content: own,
			apiKey:  "12345",
			want:    strings.Replace(own, "old-key", `"12345"`, 1),
		},
		{
			name:    "a value that needs quotes in braces",
			content: header + "profiles: {default: {llm: {model: my-model, base_url: https://api.example.com/v1, api_key: old-key}}}\n",
			apiKey:  "new,key",
			want:    header + "profiles: {default: {llm: {model: my-model, base_url: 'https://api.example.com/v1', api_key: 'new,key'}}}\n",
		},
		{
			name:    "the key is missing",
			content: header + profiles + "      # for all\n      temperature: 0.5 # warm\n",
			want:    header + profiles + "      # for all\n      temperature: 0.5 # warm\n      api_key: new-key\n",
		},
		{
			name:    "llm is empty",
			content: header + "profiles:\n  default:\n    llm: # later\n" + work,
			want:    header + "profiles:\n  default:\n    llm: # later\n" + defaultLLM + work,
		},
		{
			name:    "no default profile",
			content: header + "profiles:\n" + work,
			want:    header + "profiles:\n" + work + "  default:\n    llm:\n" + defaultLLM,
		},
		{
			name:    "no profiles",
			content: header + "language: german\n",
			want:    header + "language: german\n" + profiles + defaultLLM,
		},
		{
			name:    "default is an alias of another profile",
			content: header + "profiles:\n  work: &work\n    llm:\n" + oldLLM + "  default: *work\n",
			want: header + "profiles:\n  work: &work\n    llm:\n" + oldLLM + `  default:
    llm:
      api_key: new-key
      base_url: https://api.example.com/v1
      context: 1000
      model: my-model
`,
		},
		{
			name:    "llm is merged from another profile",
			content: header + "profiles:\n  work: &work\n    llm:\n" + oldLLM + "      top_p: 0.5\n  default:\n    <<: *work\n",
			want: header + "profiles:\n  work: &work\n    llm:\n" + oldLLM + "      top_p: 0.5\n  default:\n    <<: *work\n" + `    llm:
      api_key: new-key
      base_url: https://api.example.com/v1
      context: 1000
      model: my-model
      top_p: 0.5
`,
		},
		{
			name:    "the key is under api",
			content: header + profiles + "      api:\n        key: old-key\n      model: my-model\n",
			want:    header + profiles + "      model: my-model\n      api_key: new-key\n",
		},
		{
			name:    "the key is under api, too",
			content: strings.Replace(own, "      model", "      api:\n        key: other-key\n      model", 1),
			want:    strings.Replace(own, "old-key", "new-key", 1),
		},
		{
			name:    "a path with dots, too",
			content: own + "profiles.default.llm.api_key: other-key\n",
			want:    strings.Replace(own, "old-key", "new-key", 1),
		},
		{
			name:    "a path with dots has another key",
			content: own + "profiles.default.llm.api_key: other-key\n",
			apiKey:  "old-key",
			want:    own,
		},
		{
			name: "only paths with dots",
			content: header + "profiles.default:\n  llm:\n    model: my-model\nprofiles.default.llm.api.key: old-key\n" +
				"profiles.work.llm.api_key: work-key\n",
			want: header + "profiles.work.llm.api_key: work-key\n" + profiles + defaultLLM,
		},
		{
			name: "another profile has the same api",
			content: header + "profiles:\n  default:\n    llm:\n      model: my-model\n      api: &api\n        key: old-key\n" +
				"  work: # mine\n    llm:\n      api: *api\n",
			want: "profile: default\nprofiles:\n  default:\n    llm:\n      api_key: new-key\n      model: my-model\n" +
				"  work:\n    llm:\n      api:\n        key: old-key\nversion: \"1.0\"\n",
		},
		{
			name:    "default is an alias of a profile with api",
			content: header + "profiles:\n  work: &work\n    llm: # mine\n      model: my-model\n      api:\n        key: work-key\n  default: *work\n",
			want: header + "profiles:\n  work: &work\n    llm: # mine\n      model: my-model\n      api:\n        key: work-key\n" +
				"  default:\n    llm:\n      model: my-model\n      api_key: new-key\n",
		},
		{
			name:    "another profile copies from default",
			content: header + "profiles:\n  default:\n    llm: &llm\n      api_key: old-key\n\n  work:\n    llm:\n      <<: *llm\n",
			want:    header + "profiles:\n  default:\n    llm: &llm\n      api_key: new-key\n\n  work:\n    llm:\n      <<: *llm\n",
		},
		{
			name:    "a path with dots for another setting",
			content: strings.Replace(own, "      model", "      temperature: 0.3\n      model", 1) + "profiles.default.llm.temperature: 0.7\n",
			want: strings.NewReplacer("old-key", "new-key", "      model: my", "      temperature: 0.3\n      model: my").Replace(own) +
				"profiles.default.llm.temperature: 0.7\n",
		},
		{
			name:    "a path with dots, and a number with .0",
			content: own + "rate: 1.0 # full\nprofiles.default.llm.api_key: other-key\n",
			want:    strings.Replace(own, "old-key", "new-key", 1) + "rate: 1.0 # full\n",
		},
		{
			name:    "yaml can't write a text",
			content: own + `note: "\tone\ntwo"`,
			want:    strings.Replace(own, "old-key", "new-key", 1) + `note: "\tone\ntwo"`,
		},
		{
			name:    "texts in a list start with a newline and a line separator",
			content: own + `list: ["\na", "\u2028a\n"]`,
			want:    strings.Replace(own, "old-key", "new-key", 1) + `list: ["\na", "\u2028a\n"]`,
		},
		{
			name:    "a text in a list starts with spaces, and a path with dots",
			content: own + "profiles.default.llm.api_key: other-key\n" + `list: ["  a\n"]`,
			want:    strings.Replace(own, "old-key", "new-key", 1) + `list: ["  a\n"]`,
		},
		{
			name:    "yaml can't write a text and a key, and changes another text",
			content: header + "list: [{\"\\ta\\nb\": \"\\tone\\ntwo\"}]\nnote: >\n  a\n    b\n  c\n" + profiles + "      model: my-model\n",
			want: "list:\n  - ? \"\\ta\\nb\"\n    : \"\\tone\\ntwo\"\nnote: |\n  a\n    b\n  c\nprofile: default\n" + profiles +
				"      api_key: new-key\n      model: my-model\nversion: \"1.0\"\n",
		},
		{
			name: "yaml can't write a text, and api is an alias",
			content: header + "note: \"\\tone\\ntwo\"\nshared: &api\n  key: other-key\n" + profiles +
				"      api: *api\n      model: my-model\n",
			want: "note: \"\\tone\\ntwo\"\nprofile: default\n" + profiles +
				"      api_key: new-key\n      model: my-model\nshared:\n  key: other-key\nversion: \"1.0\"\n",
		},
		{
			name: "default is an alias of a profile with a text that yaml can't write",
			content: header + "profiles:\n  work: &work\n    note: \"\\tone\\ntwo\"\n    llm:\n      api_key: work-key\n" +
				"  default: *work\n",
			want: header + "profiles:\n  work: &work\n    note: \"\\tone\\ntwo\"\n    llm:\n      api_key: work-key\n" +
				"  default:\n    llm:\n      api_key: new-key\n    note: \"\\tone\\ntwo\"\n",
		},
		{
			name:    "yaml changes a text",
			content: header + "note: > # mine\n  a\n    b\n  c\n" + profiles + "      model: my-model\n",
			want: "note: |\n  a\n    b\n  c\nprofile: default\n" + profiles + "      api_key: new-key\n      model: my-model\n" +
				"version: \"1.0\"\n",
		},
		{
			name:    "the key is an alias",
			content: "key: &key old-key\n" + header + profiles + strings.Replace(oldLLM, "old-key", "*key", 1),
			want:    "key: &key old-key\n" + header + profiles + newLLM,
		},
		{
			name:    "no profile is active",
			content: "version: \"1.0\"\n" + profiles + oldLLM,
			want:    "version: \"1.0\"\n" + profiles + newLLM + "profile: default\n",
		},
		{
			name:    "another profile is active",
			content: strings.Replace(own, "profile: default", "profile: work   # mine", 1),
			want:    strings.NewReplacer("profile: default", "profile: default   # mine", "old-key", "new-key").Replace(own),
		},
		{
			name:    "the version isn't a string",
			content: "version: 1.0 # first\nprofile: default\n" + profiles + oldLLM,
			want:    "version: \"1.0\" # first\nprofile: default\n" + profiles + newLLM,
		},
		{
			name:    "created by go-magnetar and edited since",
			content: own,
			created: strings.Replace(own, "german", "english", 1),
			want:    strings.Replace(own, "old-key", "new-key", 1),
		},
		{
			name:    "created by go-magnetar",
			content: header + "beep:\n  enable: true\n",
			created: header + "beep:\n  enable: true\n",
			want:    newInstall(t, "new-key"),
		},
		{
			name:    "written by the wizard",
			content: newInstall(t, "old-key"),
			want:    newInstall(t, "new-key"),
		},
		{
			name: "empty file",
			want: newInstall(t, "new-key"),
		},
		{
			name:    "only comments",
			content: "# to do\n",
			want:    newInstall(t, "new-key"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			path := filepath.Join(dir, "config.yml")
			writeFile(t, path, tt.content)
			if tt.created != "" {
				checksum, err := sum.ComputeFileChecksumFromBytes([]byte(tt.created))
				if err != nil {
					t.Fatal(err)
				}
				db := sum.New()
				db.SetChecksum("config.yml", checksum)
				if err := db.Save(dir); err != nil {
					t.Fatal(err)
				}
			}
			written := time.Now().Add(-time.Hour).Truncate(time.Second)
			if err := os.Chtimes(path, written, written); err != nil {
				t.Fatal(err)
			}

			cfg, err := Load(path)
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			profile := cfg.Profiles["default"]
			profile.LLM.APIKey = "new-key"
			if tt.apiKey != "" {
				profile.LLM.APIKey = tt.apiKey
			}
			cfg.Profiles["default"] = profile
			if err := Save(path, cfg); err != nil {
				t.Fatalf("Save() error = %v", err)
			}

			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("saved config = %s\nwant %s", got, tt.want)
			}

			// A file that stays the same is not written again.
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if untouched := info.ModTime().Equal(written); untouched != (tt.want == tt.content) {
				t.Errorf("config not written = %v, want %v", untouched, tt.want == tt.content)
			}
		})
	}
}

func TestSaveError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		content string
	}{
		{name: "invalid yaml", content: "version: [\n"},
		{name: "not a mapping", content: "- version\n"},
		{name: "wrong type", content: "profiles:\n  default: 5\n"},
		{name: "keys that yaml writes alike", content: "one: {1: a, 1.0: b}\ntwo: >\n  a\n    b\nprofiles: {default: {llm: {model: a}}}\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "config.yml")
			writeFile(t, path, tt.content)

			if err := Save(path, defaultConfig()); !errors.Is(err, ErrSaveConfig) {
				t.Errorf("Save() error = %v, want ErrSaveConfig", err)
			}

			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.content {
				t.Errorf("config after the error = %q, want %q", got, tt.content)
			}
		})
	}
}

// writeFile writes a file and creates its directory.
func writeFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// newInstall returns the config.yml that the wizard writes for a new install.
func newInstall(t *testing.T, apiKey string) string {
	t.Helper()

	content, err := RenderConfig(ConfigData{
		BaseURL: "https://api.openai.com/v1",
		APIKey:  apiKey,
		Model:   "gpt-4o",
		Context: 128000,
	})
	if err != nil {
		t.Fatalf("RenderConfig() error = %v", err)
	}

	return content
}
