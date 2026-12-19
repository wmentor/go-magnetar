package flow

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
)

func TestStore_Load_SingleDirectory(t *testing.T) {
	t.Parallel()

	// Create temp directory with flow files
	dir := t.TempDir()

	// Write a valid flow
	flow1 := `
name: test-flow-1
description: First test flow
transitions:
  - task_type: test-flow-1
    state: new
    agent: analyzer
    prompt: Analyze the input
`
	err := os.WriteFile(filepath.Join(dir, "flow1.yml"), []byte(flow1), 0o644)
	require.NoError(t, err)

	// Write another valid flow
	flow2 := `
name: test-flow-2
description: Second test flow
transitions:
  - task_type: test-flow-2
    state: new
    agent: processor
    prompt: Process the data
`
	err = os.WriteFile(filepath.Join(dir, "flow2.yml"), []byte(flow2), 0o644)
	require.NoError(t, err)

	// Create store and load
	p := printer.New(os.Stdout, false)
	store := NewStore(p, nil)
	err = store.Load(dir, "")
	require.NoError(t, err)

	// Verify flows were loaded
	flows := store.List()
	assert.Len(t, flows, 2)

	// Verify flow details
	flowNames := make([]string, len(flows))
	for i, f := range flows {
		flowNames[i] = f.Name
	}
	assert.Contains(t, flowNames, "test-flow-1")
	assert.Contains(t, flowNames, "test-flow-2")
}

func TestStore_Load_TwoDirectoriesWithOverride(t *testing.T) {
	t.Parallel()

	// Create two temp directories
	globalDir := t.TempDir()
	projectDir := t.TempDir()

	// Write a flow in global directory
	globalFlow := `
name: shared-flow
description: Global version
transitions:
  - task_type: shared-flow
    state: new
    agent: analyzer
    prompt: Global prompt
`
	err := os.WriteFile(filepath.Join(globalDir, "shared.yml"), []byte(globalFlow), 0o644)
	require.NoError(t, err)

	// Write another flow in global directory
	uniqueGlobalFlow := `
name: unique-global
description: Only in global
transitions:
  - task_type: unique-global
    state: new
    agent: processor
    prompt: Process data
`
	err = os.WriteFile(filepath.Join(globalDir, "unique-global.yml"), []byte(uniqueGlobalFlow), 0o644)
	require.NoError(t, err)

	// Write a flow with same name in project directory (should override)
	projectFlow := `
name: shared-flow
description: Project version (overrides global)
transitions:
  - task_type: shared-flow
    state: new
    agent: analyzer
    prompt: Project prompt
`
	err = os.WriteFile(filepath.Join(projectDir, "shared.yml"), []byte(projectFlow), 0o644)
	require.NoError(t, err)

	// Write a unique flow in project directory
	uniqueProjectFlow := `
name: unique-project
description: Only in project
transitions:
  - task_type: unique-project
    state: new
    agent: reviewer
    prompt: Review results
`
	err = os.WriteFile(filepath.Join(projectDir, "unique-project.yml"), []byte(uniqueProjectFlow), 0o644)
	require.NoError(t, err)

	// Create store and load both directories
	p := printer.New(os.Stdout, false)
	store := NewStore(p, nil)
	err = store.Load(globalDir, projectDir)
	require.NoError(t, err)

	// Verify all flows are loaded
	flows := store.List()
	assert.Len(t, flows, 3)

	// Verify the shared flow was overridden by project version
	sharedFlow, err := store.Get("shared-flow")
	require.NoError(t, err)
	assert.Equal(t, "Project version (overrides global)", sharedFlow.Description)
	assert.Equal(t, "Project prompt", sharedFlow.Transitions[0].Prompt)

	// Verify unique flows exist
	_, err = store.Get("unique-global")
	require.NoError(t, err)

	_, err = store.Get("unique-project")
	require.NoError(t, err)
}

func TestStore_Load_DisabledFlowsExcludedFromList(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	// Write an enabled flow
	enabledFlow := `
name: enabled-flow
description: This flow is enabled
transitions:
  - task_type: enabled-flow
    state: new
    agent: analyzer
    prompt: Analyze
`
	err := os.WriteFile(filepath.Join(dir, "enabled.yml"), []byte(enabledFlow), 0o644)
	require.NoError(t, err)

	// Write a disabled flow
	disabledFlow := `
name: disabled-flow
description: This flow is disabled
disable: true
transitions:
  - task_type: disabled-flow
    state: new
    agent: processor
    prompt: Process
`
	err = os.WriteFile(filepath.Join(dir, "disabled.yml"), []byte(disabledFlow), 0o644)
	require.NoError(t, err)

	// Create store and load
	p := printer.New(os.Stdout, false)
	store := NewStore(p, nil)
	err = store.Load(dir, "")
	require.NoError(t, err)

	// List() should only return enabled flows
	flows := store.List()
	assert.Len(t, flows, 1)
	assert.Equal(t, "enabled-flow", flows[0].Name)

	// But Get() should still find the disabled flow
	disabled, err := store.Get("disabled-flow")
	require.NoError(t, err)
	assert.True(t, disabled.Disable)

	// All() should return all flows including disabled
	allFlows := store.All()
	assert.Len(t, allFlows, 2)
}

func TestStore_Load_InvalidFlowsSkipped(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	// Write a valid flow
	validFlow := `
name: valid-flow
description: Valid flow
transitions:
  - task_type: valid-flow
    state: new
    agent: analyzer
    prompt: Analyze
`
	err := os.WriteFile(filepath.Join(dir, "valid.yml"), []byte(validFlow), 0o644)
	require.NoError(t, err)

	// Write an invalid flow (missing name)
	invalidFlow1 := `
description: Missing name
transitions:
  - task_type: invalid-flow-1
    state: new
    agent: processor
    prompt: Process
`
	err = os.WriteFile(filepath.Join(dir, "invalid1.yml"), []byte(invalidFlow1), 0o644)
	require.NoError(t, err)

	// Write another invalid flow (missing transitions)
	invalidFlow2 := `
name: no-transitions
description: No transitions
`
	err = os.WriteFile(filepath.Join(dir, "invalid2.yml"), []byte(invalidFlow2), 0o644)
	require.NoError(t, err)

	// Write another invalid flow (missing required transition fields)
	invalidFlow3 := `
name: incomplete-transition
description: Incomplete transition
transitions:
  - task_type: analyze
    state: pending
`
	err = os.WriteFile(filepath.Join(dir, "invalid3.yml"), []byte(invalidFlow3), 0o644)
	require.NoError(t, err)

	// Create store and load
	p := printer.New(os.Stdout, false)
	store := NewStore(p, nil)
	err = store.Load(dir, "")
	require.NoError(t, err)

	// Only the valid flow should be loaded
	flows := store.List()
	assert.Len(t, flows, 1)
	assert.Equal(t, "valid-flow", flows[0].Name)
}

func TestStore_Load_EmptyNameValidation(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	// Write a flow with empty name
	emptyNameFlow := `
name: ""
description: Empty name
transitions:
  - task_type: ""
    state: new
    agent: analyzer
    prompt: Analyze
`
	err := os.WriteFile(filepath.Join(dir, "empty-name.yml"), []byte(emptyNameFlow), 0o644)
	require.NoError(t, err)

	// Create store and load
	p := printer.New(os.Stdout, false)
	store := NewStore(p, nil)
	err = store.Load(dir, "")
	require.NoError(t, err)

	// No flows should be loaded
	flows := store.List()
	assert.Len(t, flows, 0)
}

func TestStore_Load_NoTransitionsValidation(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	// Write a flow with no transitions
	noTransitionsFlow := `
name: no-transitions
description: No transitions defined
transitions: []
`
	err := os.WriteFile(filepath.Join(dir, "no-transitions.yml"), []byte(noTransitionsFlow), 0o644)
	require.NoError(t, err)

	// Create store and load
	p := printer.New(os.Stdout, false)
	store := NewStore(p, nil)
	err = store.Load(dir, "")
	require.NoError(t, err)

	// No flows should be loaded
	flows := store.List()
	assert.Len(t, flows, 0)
}

func TestStore_Exec_NonExistentFlow(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	// Write a valid flow
	validFlow := `
name: existing-flow
description: Existing flow
transitions:
  - task_type: existing-flow
    state: new
    agent: analyzer
    prompt: Analyze
`
	err := os.WriteFile(filepath.Join(dir, "valid.yml"), []byte(validFlow), 0o644)
	require.NoError(t, err)

	// Create store and load
	p := printer.New(os.Stdout, false)
	store := NewStore(p, nil)
	err = store.Load(dir, "")
	require.NoError(t, err)

	// Try to execute non-existent flow
	ctx := context.Background()
	err = store.Exec(ctx, "non-existent-flow", "test input")
	assert.ErrorIs(t, err, ErrFlowNotFound)
}

func TestStore_Exec_DisabledFlow(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	// Write a disabled flow
	disabledFlow := `
name: disabled-flow
description: Disabled flow
disable: true
transitions:
  - task_type: disabled-flow
    state: new
    agent: analyzer
    prompt: Analyze
`
	err := os.WriteFile(filepath.Join(dir, "disabled.yml"), []byte(disabledFlow), 0o644)
	require.NoError(t, err)

	// Create store and load
	p := printer.New(os.Stdout, false)
	store := NewStore(p, nil)
	err = store.Load(dir, "")
	require.NoError(t, err)

	// Try to execute disabled flow
	ctx := context.Background()
	err = store.Exec(ctx, "disabled-flow", "test input")
	assert.ErrorIs(t, err, ErrFlowDisabled)
}

func TestStore_ImplementsFlowStoreInterface(t *testing.T) {
	t.Parallel()

	// Compile-time check that Store implements plugin.FlowStore
	var _ plugin.FlowStore = (*Store)(nil)
}

func TestValidateFlow_ValidFlow(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name: "test-flow",
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "analyzer",
				Prompt:   "Analyze the input",
			},
		},
	}

	err := validateFlow(f)
	assert.NoError(t, err)
}

func TestValidateFlow_EmptyName(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name: "",
		Transitions: []Transition{
			{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "analyzer",
				Prompt:   "Analyze",
			},
		},
	}

	err := validateFlow(f)
	assert.ErrorIs(t, err, ErrFlowEmptyName)
}

func TestValidateFlow_NoTransitions(t *testing.T) {
	t.Parallel()

	f := &Flow{
		Name:        "test-flow",
		Transitions: []Transition{},
	}

	err := validateFlow(f)
	assert.ErrorIs(t, err, ErrFlowNoTransitions)
}

func TestValidateFlow_MissingTransitionFields(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		transition  Transition
		expectedErr string
	}{
		{
			name: "missing task_type",
			transition: Transition{
				TaskType: "",
				State:    "new",
				Agent:    "analyzer",
				Prompt:   "Analyze",
			},
			expectedErr: "task_type is empty",
		},
		{
			name: "missing state",
			transition: Transition{
				TaskType: "test-flow",
				State:    "",
				Agent:    "analyzer",
				Prompt:   "Analyze",
			},
			expectedErr: "state is empty",
		},
		{
			name: "missing agent",
			transition: Transition{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "",
				Prompt:   "Analyze",
			},
			expectedErr: "agent is empty",
		},
		{
			name: "missing prompt",
			transition: Transition{
				TaskType: "test-flow",
				State:    "new",
				Agent:    "analyzer",
				Prompt:   "",
			},
			expectedErr: "prompt is empty",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()

			f := &Flow{
				Name:        "test-flow",
				Transitions: []Transition{tt.transition},
			}

			err := validateFlow(f)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.expectedErr)
		})
	}
}

func TestStore_Load_NonExistentDirectory(t *testing.T) {
	t.Parallel()

	// Create store and load non-existent directories
	p := printer.New(os.Stdout, false)
	store := NewStore(p, nil)

	// Should not error when directories don't exist
	err := store.Load("/non/existent/global", "/non/existent/project")
	require.NoError(t, err)

	// Store should be empty
	flows := store.List()
	assert.Len(t, flows, 0)
}

func TestStore_Get_NonExistentFlow(t *testing.T) {
	t.Parallel()

	p := printer.New(os.Stdout, false)
	store := NewStore(p, nil)

	_, err := store.Get("non-existent")
	assert.ErrorIs(t, err, ErrFlowNotFound)
}

func TestStore_Names(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	// Write multiple flows
	flows := []string{
		`name: flow-c
description: Flow C
transitions:
  - task_type: flow-c
    state: new
    agent: analyzer
    prompt: Analyze`,
		`name: flow-a
description: Flow A
transitions:
  - task_type: flow-a
    state: new
    agent: processor
    prompt: Process`,
		`name: flow-b
description: Flow B
transitions:
  - task_type: flow-b
    state: new
    agent: reviewer
    prompt: Review`,
	}

	for i, flow := range flows {
		filename := filepath.Join(dir, fmt.Sprintf("flow%d.yml", i))
		err := os.WriteFile(filename, []byte(flow), 0o644)
		require.NoError(t, err)
	}

	// Create store and load
	p := printer.New(os.Stdout, false)
	store := NewStore(p, nil)
	err := store.Load(dir, "")
	require.NoError(t, err)

	// Names should be sorted
	names := store.Names()
	assert.Equal(t, []string{"flow-a", "flow-b", "flow-c"}, names)
}

func TestStore_Enabled(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	// Write enabled and disabled flows
	enabledFlow := `
name: enabled-flow
description: Enabled
transitions:
  - task_type: enabled-flow
    state: new
    agent: analyzer
    prompt: Analyze
`
	err := os.WriteFile(filepath.Join(dir, "enabled.yml"), []byte(enabledFlow), 0o644)
	require.NoError(t, err)

	disabledFlow := `
name: disabled-flow
description: Disabled
disable: true
transitions:
  - task_type: disabled-flow
    state: new
    agent: processor
    prompt: Process
`
	err = os.WriteFile(filepath.Join(dir, "disabled.yml"), []byte(disabledFlow), 0o644)
	require.NoError(t, err)

	// Create store and load
	p := printer.New(os.Stdout, false)
	store := NewStore(p, nil)
	err = store.Load(dir, "")
	require.NoError(t, err)

	// Enabled() should only return enabled flows
	enabled := store.Enabled()
	assert.Len(t, enabled, 1)
	assert.Equal(t, "enabled-flow", enabled[0].Name)
}

func TestStore_Load_TaskTypes(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	// Write a flow with task_types
	flowWithTaskTypes := `
name: test-flow
description: Flow with task types
task_types:
  - type-a
  - type-b
  - type-c
transitions:
  - task_type: test-flow
    state: new
    agent: analyzer
    prompt: Analyze
`
	err := os.WriteFile(filepath.Join(dir, "flow.yml"), []byte(flowWithTaskTypes), 0o644)
	require.NoError(t, err)

	// Create store and load
	p := printer.New(os.Stdout, false)
	store := NewStore(p, nil)
	err = store.Load(dir, "")
	require.NoError(t, err)

	// Verify task_types were parsed correctly
	flow, err := store.Get("test-flow")
	require.NoError(t, err)
	assert.Equal(t, []string{"type-a", "type-b", "type-c"}, flow.TaskTypes)
}

func TestStore_Load_MissingTaskTypes(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	// Write a flow without task_types (backward compatibility)
	flowWithoutTaskTypes := `
name: test-flow
description: Flow without task types
transitions:
  - task_type: test-flow
    state: new
    agent: analyzer
    prompt: Analyze
`
	err := os.WriteFile(filepath.Join(dir, "flow.yml"), []byte(flowWithoutTaskTypes), 0o644)
	require.NoError(t, err)

	// Create store and load
	p := printer.New(os.Stdout, false)
	store := NewStore(p, nil)
	err = store.Load(dir, "")
	require.NoError(t, err)

	// Verify task_types is empty (backward compatibility)
	flow, err := store.Get("test-flow")
	require.NoError(t, err)
	assert.Empty(t, flow.TaskTypes)
}

func TestStore_Load_HideFields(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		flowName     string
		flowYAML     string
		wantHideCmd  bool
		wantHideTool bool
	}{
		{
			name:     "hide.command true",
			flowName: "hidden-cmd",
			flowYAML: `
name: hidden-cmd
description: Hidden from command
hide:
  command: true
transitions:
  - task_type: hidden-cmd
    state: new
    agent: analyzer
    prompt: Analyze
`,
			wantHideCmd:  true,
			wantHideTool: false,
		},
		{
			name:     "hide.tool true",
			flowName: "hidden-tool",
			flowYAML: `
name: hidden-tool
description: Hidden from tool
hide:
  tool: true
transitions:
  - task_type: hidden-tool
    state: new
    agent: analyzer
    prompt: Analyze
`,
			wantHideCmd:  false,
			wantHideTool: true,
		},
		{
			name:     "both hide fields true",
			flowName: "hidden-both",
			flowYAML: `
name: hidden-both
description: Hidden from both
hide:
  command: true
  tool: true
transitions:
  - task_type: hidden-both
    state: new
    agent: analyzer
    prompt: Analyze
`,
			wantHideCmd:  true,
			wantHideTool: true,
		},
		{
			name:     "no hide section",
			flowName: "visible-flow",
			flowYAML: `
name: visible-flow
description: Visible flow
transitions:
  - task_type: visible-flow
    state: new
    agent: analyzer
    prompt: Analyze
`,
			wantHideCmd:  false,
			wantHideTool: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			err := os.WriteFile(filepath.Join(dir, "flow.yml"), []byte(tt.flowYAML), 0o644)
			require.NoError(t, err)

			p := printer.New(os.Stdout, false)
			store := NewStore(p, nil)
			err = store.Load(dir, "")
			require.NoError(t, err)

			flow, err := store.Get(tt.flowName)
			require.NoError(t, err)

			assert.Equal(t, tt.wantHideCmd, flow.Hide.Command, "Hide.Command")
			assert.Equal(t, tt.wantHideTool, flow.Hide.Tool, "Hide.Tool")
		})
	}
}

func TestStore_List_HideFieldsPopulated(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	// Write flows with different hide configurations
	flows := []struct {
		filename string
		content  string
	}{
		{
			filename: "visible.yml",
			content: `
name: visible-flow
description: Visible flow
transitions:
  - task_type: visible-flow
    state: new
    agent: analyzer
    prompt: Analyze
`,
		},
		{
			filename: "hidden-cmd.yml",
			content: `
name: hidden-cmd-flow
description: Hidden from command
hide:
  command: true
transitions:
  - task_type: hidden-cmd-flow
    state: new
    agent: analyzer
    prompt: Analyze
`,
		},
		{
			filename: "hidden-tool.yml",
			content: `
name: hidden-tool-flow
description: Hidden from tool
hide:
  tool: true
transitions:
  - task_type: hidden-tool-flow
    state: new
    agent: analyzer
    prompt: Analyze
`,
		},
		{
			filename: "hidden-both.yml",
			content: `
name: hidden-both-flow
description: Hidden from both
hide:
  command: true
  tool: true
transitions:
  - task_type: hidden-both-flow
    state: new
    agent: analyzer
    prompt: Analyze
`,
		},
	}

	for _, f := range flows {
		err := os.WriteFile(filepath.Join(dir, f.filename), []byte(f.content), 0o644)
		require.NoError(t, err)
	}

	p := printer.New(os.Stdout, false)
	store := NewStore(p, nil)
	err := store.Load(dir, "")
	require.NoError(t, err)

	list := store.List()
	require.Len(t, list, 4)

	// Build a map for easy lookup
	flowMap := make(map[string]plugin.FlowInfo)
	for _, f := range list {
		flowMap[f.Name] = f
	}

	// Verify hide fields are populated correctly
	assert.False(t, flowMap["visible-flow"].HideCommand)
	assert.False(t, flowMap["visible-flow"].HideTool)

	assert.True(t, flowMap["hidden-cmd-flow"].HideCommand)
	assert.False(t, flowMap["hidden-cmd-flow"].HideTool)

	assert.False(t, flowMap["hidden-tool-flow"].HideCommand)
	assert.True(t, flowMap["hidden-tool-flow"].HideTool)

	assert.True(t, flowMap["hidden-both-flow"].HideCommand)
	assert.True(t, flowMap["hidden-both-flow"].HideTool)
}
