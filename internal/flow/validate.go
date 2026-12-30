package flow

import "fmt"

// validateFlow checks that a flow definition has all required fields.
func validateFlow(f *Flow) error {
	if f.Name == "" {
		return ErrFlowEmptyName
	}

	if len(f.Transitions) == 0 {
		return ErrFlowNoTransitions
	}

	// Validate task_types if specified
	for i, tt := range f.TaskTypes {
		if tt == "" {
			return fmt.Errorf("flow %q, task_types[%d]: empty task type", f.Name, i)
		}
	}

	for i, t := range f.Transitions {
		if t.TaskType == "" {
			return fmt.Errorf("flow %q, transition %d: task_type is empty", f.Name, i)
		}
		if t.State == "" {
			return fmt.Errorf("flow %q, transition %d: state is empty", f.Name, i)
		}
		if t.Agent == "" {
			return fmt.Errorf("flow %q, transition %d: agent is empty", f.Name, i)
		}
		if t.Prompt == "" {
			return fmt.Errorf("flow %q, transition %d: prompt is empty", f.Name, i)
		}
	}

	// Validate that at least one transition matches the initial task state.
	// The initial task has Type=flow.Name and State="new", so there must be
	// a transition with task_type=flow.Name and state="new".
	hasInitialTransition := false
	for _, t := range f.Transitions {
		if t.TaskType == f.Name && t.State == "new" {
			hasInitialTransition = true
			break
		}
	}
	if !hasInitialTransition {
		return fmt.Errorf("flow %q: no transition found for initial state (task_type=%q, state=\"new\"): %w", f.Name, f.Name, ErrNoInitialTransition)
	}

	// Validate checkpoint configuration
	if f.Checkpoint.Task < 0 {
		return fmt.Errorf("flow %q: checkpoint.task must be non-negative, got %d", f.Name, f.Checkpoint.Task)
	}
	if f.Checkpoint.Time < 0 {
		return fmt.Errorf("flow %q: checkpoint.time must be non-negative, got %v", f.Name, f.Checkpoint.Time)
	}

	return nil
}
