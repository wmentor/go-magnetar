package web

import "testing"

func TestExtractGitHubRepoURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		input     string
		wantOwner string
		wantRepo  string
		wantErr   bool
	}{
		{"plain", "https://github.com/octo/hello", "octo", "hello", false},
		{"http", "http://github.com/octo/hello", "octo", "hello", false},
		{"no scheme", "github.com/octo/hello", "octo", "hello", false},
		{"trailing slash", "https://github.com/octo/hello/", "octo", "hello", false},
		{"git suffix", "https://github.com/octo/hello.git", "octo", "hello", false},
		{"deeper path", "https://github.com/octo/hello/stargazers", "octo", "hello", false},
		{"query", "https://github.com/octo/hello?tab=readme-ov-file", "octo", "hello", false},
		{"fragment", "https://github.com/octo/hello#readme", "octo", "hello", false},
		{"slash then query", "https://github.com/octo/hello/?tab=readme-ov-file", "octo", "hello", false},
		{"query on a subpage", "https://github.com/octo/hello/security/advisories?state=published", "octo", "hello", false},
		{"owner only", "https://github.com/octo", "", "", true},
		{"empty", "", "", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			owner, repo, err := ExtractGitHubRepoURL(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ExtractGitHubRepoURL(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
			if owner != tt.wantOwner || repo != tt.wantRepo {
				t.Errorf("ExtractGitHubRepoURL(%q) = (%q, %q), want (%q, %q)", tt.input, owner, repo, tt.wantOwner, tt.wantRepo)
			}
		})
	}
}

func TestExtractGitLabRepoURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{"plain", "https://gitlab.com/group/project", "group/project", false},
		{"subgroup", "https://gitlab.com/group/sub/project", "group/sub/project", false},
		{"trailing slash", "https://gitlab.com/group/project/", "group/project", false},
		{"git suffix", "https://gitlab.com/group/project.git", "group/project", false},
		{"query", "https://gitlab.com/group/project?ref=main", "group/project", false},
		{"fragment", "https://gitlab.com/group/project#readme", "group/project", false},
		{"namespace only", "https://gitlab.com/group", "", true},
		{"host only", "https://gitlab.com/", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ExtractGitLabRepoURL(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ExtractGitLabRepoURL(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("ExtractGitLabRepoURL(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestGetMimeType(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{"empty", "", "", false},
		{"plain", "text/html", "text/html", false},
		{"charset is dropped", "text/html; charset=utf-8", "text/html", false},
		{"lower-cased", "Application/JSON", "application/json", false},
		{"invalid", "text/html; charset", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := GetMimeType(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("GetMimeType(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("GetMimeType(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
