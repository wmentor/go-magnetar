package flow

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"

	"go.yaml.in/yaml/v3"

	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
)

var _ plugin.FlowStore = (*Store)(nil)

// Store manages flow definitions loaded from YAML files.
type Store struct {
	printer    printer.Printer
	flows      map[string]*Flow
	agentStore AgentAdapter

	// askService, when set, is installed into every engine created by Exec
	// so human_check approvals go through the service (e.g. the ACP client's
	// permission dialog) instead of the terminal printer.
	askService plugin.AskService
}

// NewStore creates a new empty Store.
func NewStore(p printer.Printer, agentStore AgentAdapter) *Store {
	return &Store{
		printer:    p,
		flows:      make(map[string]*Flow),
		agentStore: agentStore,
	}
}

// SetAskService installs the human approval service used for human_check
// transitions of flows executed via Exec. It must be called before any flow
// execution starts. Nil keeps the legacy printer-based approval.
func (s *Store) SetAskService(svc plugin.AskService) {
	s.askService = svc
}

// Load scans the global and project directories for flow YAML files.
// Project flows override global flows by name.
// Invalid flows are logged and skipped.
func (s *Store) Load(globalDir, projectDir string) error {
	// Load global flows first
	if err := s.loadDir(globalDir); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("flow: failed to load global directory %q: %w", globalDir, err)
		}
		// Directory doesn't exist - not an error
	}

	// Load project flows (override global by name)
	if err := s.loadDir(projectDir); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("flow: failed to load project directory %q: %w", projectDir, err)
		}
		// Directory doesn't exist - not an error
	}

	return nil
}

// loadDir scans a single directory for flow YAML files.
func (s *Store) loadDir(dir string) error {
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}

	if !info.IsDir() {
		return fmt.Errorf("path %q is not a directory", dir)
	}

	// Find all .yml files
	pattern := filepath.Join(dir, "*.yml")
	files, err := filepath.Glob(pattern)
	if err != nil {
		return fmt.Errorf("failed to glob pattern %q: %w", pattern, err)
	}

	// Load each file
	for _, file := range files {
		if err := s.loadFile(file); err != nil {
			if s.printer != nil {
				s.printer.Error("flow: failed to load", "file", file, "err", err)
			}
		}
	}

	return nil
}

// loadFile parses and validates a single flow YAML file.
func (s *Store) loadFile(file string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return fmt.Errorf("read file: %w", err)
	}

	var f Flow
	if err := yaml.Unmarshal(data, &f); err != nil {
		return fmt.Errorf("parse yaml: %w", err)
	}

	// Validate the flow
	if err := validateFlow(&f); err != nil {
		return fmt.Errorf("validate flow: %w", err)
	}

	// Store the flow (project flows override global flows by name)
	s.flows[f.Name] = &f

	return nil
}

// List returns all enabled (non-disabled) flows as FlowInfo.
func (s *Store) List() []plugin.FlowInfo {
	var result []plugin.FlowInfo

	// Collect names and sort for deterministic output
	names := make([]string, 0, len(s.flows))
	for name := range s.flows {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		f := s.flows[name]
		if f != nil && !f.Disable {
			result = append(result, plugin.FlowInfo{
				Name:        f.Name,
				Description: f.Description,
				HideCommand: f.Hide.Command,
				HideTool:    f.Hide.Tool,
			})
		}
	}

	return result
}

// Exec executes a flow by name with the given input.
func (s *Store) Exec(ctx context.Context, flowName string, input string) error {
	f, ok := s.flows[flowName]
	if !ok {
		return ErrFlowNotFound
	}

	if f.Disable {
		return ErrFlowDisabled
	}

	engine := NewEngine(f, s.agentStore, s.printer)
	engine.SetAskService(s.askService)
	return engine.Run(ctx, input)
}

// Restore restores a flow from a checkpoint file and continues execution.
func (s *Store) Restore(ctx context.Context, checkpointPath string) error {
	// Read checkpoint to get flow name
	data, err := os.ReadFile(checkpointPath)
	if err != nil {
		return fmt.Errorf("read checkpoint: %w", err)
	}

	cp, err := CheckpointFromJSON(data)
	if err != nil {
		return fmt.Errorf("parse checkpoint: %w", err)
	}

	// Find the flow by name
	f, ok := s.flows[cp.FlowName]
	if !ok {
		return fmt.Errorf("flow %q not found", cp.FlowName)
	}

	if f.Disable {
		return ErrFlowDisabled
	}

	// Create engine and restore from checkpoint
	engine := NewEngine(f, s.agentStore, s.printer)
	engine.SetAskService(s.askService)

	if err := engine.Restore(checkpointPath); err != nil {
		return fmt.Errorf("restore checkpoint: %w", err)
	}

	// Continue execution
	return engine.Continue(ctx)
}

// Get returns a flow by name.
// Returns ErrFlowNotFound if the flow doesn't exist.
func (s *Store) Get(flowName string) (*Flow, error) {
	f, ok := s.flows[flowName]
	if !ok {
		return nil, ErrFlowNotFound
	}
	return f, nil
}

// All returns all loaded flows (including disabled ones).
func (s *Store) All() []*Flow {
	if len(s.flows) == 0 {
		return nil
	}

	// Collect names and sort for deterministic output
	names := make([]string, 0, len(s.flows))
	for name := range s.flows {
		names = append(names, name)
	}
	sort.Strings(names)

	result := make([]*Flow, 0, len(s.flows))
	for _, name := range names {
		if f := s.flows[name]; f != nil {
			result = append(result, f)
		}
	}

	return result
}

// Enabled returns only enabled flows.
func (s *Store) Enabled() []*Flow {
	var result []*Flow

	// Collect names and sort for deterministic output
	names := make([]string, 0, len(s.flows))
	for name := range s.flows {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		f := s.flows[name]
		if f != nil && !f.Disable {
			result = append(result, f)
		}
	}

	return result
}

// Names returns sorted list of all flow names.
func (s *Store) Names() []string {
	names := make([]string, 0, len(s.flows))
	for name := range s.flows {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}
