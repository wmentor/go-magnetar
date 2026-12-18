package storage

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/wmentor/go-magnetar/internal/mcp"
	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
)

var (
	// ErrEmptyName is returned when a config has an empty name.
	ErrEmptyName = errors.New("mcp config name cannot be empty")
	// ErrInvalidType is returned when a config has an invalid type.
	ErrInvalidType = errors.New("mcp config type must be 'stdio' or 'http'")
	// ErrEmptyCommand is returned when a stdio config has no command.
	ErrEmptyCommand = errors.New("mcp stdio config command cannot be empty")
	// ErrEmptyURL is returned when an http config has no URL.
	ErrEmptyURL = errors.New("mcp http config url cannot be empty")
)

// Storage manages MCP server configurations loaded from YAML files.
type Storage struct {
	configs []mcp.Config
	printer printer.Printer
}

// New creates a new empty Storage.
func New(p printer.Printer) *Storage {
	return &Storage{
		printer: p,
	}
}

// Load scans the mcp directory and loads all YAML configs.
// If the directory doesn't exist, Load returns nil (no error).
// Files with parsing or validation errors are skipped and logged.
func (s *Storage) Load(mcpDir string) error {
	// Check if directory exists
	info, err := os.Stat(mcpDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			// Directory doesn't exist - not an error, just empty
			return nil
		}
		return fmt.Errorf("mcp: failed to stat directory %q: %w", mcpDir, err)
	}

	if !info.IsDir() {
		return fmt.Errorf("mcp: path %q is not a directory", mcpDir)
	}

	// Find all .yml files
	pattern := filepath.Join(mcpDir, "*.yml")
	files, err := filepath.Glob(pattern)
	if err != nil {
		return fmt.Errorf("mcp: failed to glob pattern %q: %w", pattern, err)
	}

	// Load each file
	for _, file := range files {
		if err := s.loadFile(file); err != nil {
			// Log error but continue loading other files
			if s.printer != nil {
				s.printer.Error("mcp: failed to load config", "file", file, "err", err)
			}
		}
	}

	return nil
}

// loadFile parses and validates a single YAML config file.
func (s *Storage) loadFile(file string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return fmt.Errorf("read file: %w", err)
	}

	var fc mcp.FileConfig
	if err := yaml.Unmarshal(data, &fc); err != nil {
		return fmt.Errorf("parse yaml: %w", err)
	}

	// Validate the config
	if err := validateConfig(&fc.MCP); err != nil {
		return fmt.Errorf("validate config: %w", err)
	}

	s.configs = append(s.configs, fc.MCP)
	return nil
}

// validateConfig checks that the config has valid required fields.
func validateConfig(cfg *mcp.Config) error {
	if cfg.Name == "" {
		return ErrEmptyName
	}

	cfg.Type = strings.ToLower(strings.TrimSpace(cfg.Type))
	if cfg.Type != "stdio" && cfg.Type != "http" {
		return ErrInvalidType
	}

	if cfg.Type == "stdio" {
		if len(cfg.Command) == 0 {
			return ErrEmptyCommand
		}
	}

	if cfg.Type == "http" {
		if cfg.URL == "" {
			return ErrEmptyURL
		}
	}

	return nil
}

// All returns all loaded configs.
func (s *Storage) All() []mcp.Config {
	if len(s.configs) == 0 {
		return nil
	}
	// Return a copy to prevent external modification
	result := make([]mcp.Config, len(s.configs))
	copy(result, s.configs)
	return result
}

// Enabled returns only configs with Enable=true, converted to plugin.MCP.
func (s *Storage) Enabled() []plugin.MCP {
	var result []plugin.MCP
	for _, cfg := range s.configs {
		if cfg.Enable {
			// Deep-copy slice and map to prevent shared references
			var command []string
			if len(cfg.Command) > 0 {
				command = slices.Clone(cfg.Command)
			}

			var env map[string]string
			if len(cfg.Env) > 0 {
				env = maps.Clone(cfg.Env)
			}

			result = append(result, plugin.MCP{
				Name:    cfg.Name,
				Enable:  cfg.Enable,
				Type:    cfg.Type,
				URL:     cfg.URL,
				Command: command,
				Env:     env,
				Debug:   cfg.Debug,
				Token:   cfg.Token,
			})
		}
	}
	return result
}
