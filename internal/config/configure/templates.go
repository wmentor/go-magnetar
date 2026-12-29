package configure

import (
	"bytes"
	_ "embed"
	"text/template"
)

//go:embed templates/config.yml.tmpl
var configTemplate string

//go:embed templates/rag.yml.tmpl
var ragTemplate string

//go:embed templates/github.yml.tmpl
var githubTemplate string

//go:embed templates/gitlab.yml.tmpl
var gitlabTemplate string

// ConfigData holds the data for config.yml template rendering.
type ConfigData struct {
	BaseURL string
	APIKey  string
	Model   string
	Context int
}

// RagData holds the data for rag.yml template rendering.
type RagData struct {
	BaseURL    string
	APIKey     string
	Model      string
	VectorSize int
	DataDir    string
}

// GitHubData holds the data for github.yml template rendering.
type GitHubData struct {
	Enable    bool
	BaseURL   string
	AccessKey string
}

// GitLabData holds the data for gitlab.yml template rendering.
type GitLabData struct {
	Enable  bool
	BaseURL string
	APIKey  string
}

// RenderConfig renders the config.yml template with the provided data.
func RenderConfig(data ConfigData) (string, error) {
	tmpl, err := template.New("config").Parse(configTemplate)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", err
	}

	return buf.String(), nil
}

// RenderRagConfig renders the rag.yml template with the provided data.
func RenderRagConfig(data RagData) (string, error) {
	tmpl, err := template.New("rag").Parse(ragTemplate)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", err
	}

	return buf.String(), nil
}

// RenderGitHubConfig renders the github.yml template with the provided data.
func RenderGitHubConfig(data GitHubData) (string, error) {
	tmpl, err := template.New("github").Parse(githubTemplate)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", err
	}

	return buf.String(), nil
}

// RenderGitLabConfig renders the gitlab.yml template with the provided data.
func RenderGitLabConfig(data GitLabData) (string, error) {
	tmpl, err := template.New("gitlab").Parse(gitlabTemplate)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", err
	}

	return buf.String(), nil
}
