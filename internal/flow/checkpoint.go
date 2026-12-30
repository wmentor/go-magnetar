package flow

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Checkpoint represents the complete engine state for JSON serialization.
// It captures all information needed to potentially resume a flow execution.
type Checkpoint struct {
	FlowName       string      `json:"flow_name"`
	FlowStartTime  time.Time   `json:"flow_start_time"`
	CheckpointTime time.Time   `json:"checkpoint_time"`
	MaxTransitions int         `json:"max_transitions"`
	TaskCounter    int         `json:"task_counter"`
	StuckTasks     []string    `json:"stuck_tasks"`
	Tasks          []TaskState `json:"tasks"`
}

// TaskState represents a task in the checkpoint JSON.
type TaskState struct {
	ID               string         `json:"id"`
	Type             string         `json:"type"`
	State            string         `json:"state"`
	Description      string         `json:"description"`
	Context          []ContextEntry `json:"context"`
	TransitionCounts map[string]int `json:"transition_counts"`
}

// newCheckpointFromEngine captures the current engine state into a Checkpoint.
// The checkpointTime parameter is used for CheckpointTime to ensure consistency
// with the checkpoint filename (both use the same timestamp).
func newCheckpointFromEngine(e *Engine, checkpointTime time.Time) *Checkpoint {
	// Convert tasks map to sorted slice for deterministic output
	tasks := make([]TaskState, 0, len(e.tasks))
	for _, task := range e.tasks {
		// Copy context to avoid sharing the underlying slice
		ctx := make([]ContextEntry, len(task.Context))
		copy(ctx, task.Context)

		// Copy transition counts to avoid sharing the underlying map
		tc := make(map[string]int, len(task.TransitionCounts))
		for k, v := range task.TransitionCounts {
			tc[k] = v
		}

		tasks = append(tasks, TaskState{
			ID:               task.ID,
			Type:             task.Type,
			State:            task.State,
			Description:      task.Description,
			Context:          ctx,
			TransitionCounts: tc,
		})
	}

	// Sort tasks by ID for deterministic output
	sort.Slice(tasks, func(i, j int) bool {
		return tasks[i].ID < tasks[j].ID
	})

	// Copy stuck tasks to avoid nil slice
	stuckTasks := make([]string, len(e.stuckTasks))
	copy(stuckTasks, e.stuckTasks)

	return &Checkpoint{
		FlowName:       e.flow.Name,
		FlowStartTime:  e.flowStartTime,
		CheckpointTime: checkpointTime,
		MaxTransitions: e.maxTransitions,
		TaskCounter:    e.taskCounter,
		StuckTasks:     stuckTasks,
		Tasks:          tasks,
	}
}

// ToJSON marshals the checkpoint to indented JSON for human readability.
func (c *Checkpoint) ToJSON() ([]byte, error) {
	return json.MarshalIndent(c, "", "  ")
}

// CheckpointFromJSON unmarshals JSON data into a Checkpoint.
func CheckpointFromJSON(data []byte) (*Checkpoint, error) {
	var cp Checkpoint
	if err := json.Unmarshal(data, &cp); err != nil {
		return nil, fmt.Errorf("checkpoint: failed to unmarshal JSON: %w", err)
	}
	return &cp, nil
}

// saveCheckpoint writes the current engine state to a JSON file.
// The file is saved to .flow/{flow-name}-YYYY-MM-DD-HH-MM/checkpoints/checkpoint-YYYY-MM-DD-HH-MM.json
// in the current working directory. Errors are logged but do not stop flow execution.
func (e *Engine) saveCheckpoint() {
	cwd, err := os.Getwd()
	if err != nil {
		e.printer.Error("checkpoint: failed to get working directory", "error", err)
		return
	}

	// Create checkpoint directory
	dirName := fmt.Sprintf("%s-%s", e.flow.Name, e.flowStartTime.Format("2006-01-02-15-04"))
	checkpointDir := filepath.Join(cwd, ".flow", dirName, "checkpoints")
	if err := os.MkdirAll(checkpointDir, 0o755); err != nil {
		e.printer.Error("checkpoint: failed to create directory", "dir", checkpointDir, "error", err)
		return
	}

	// Capture timestamp once for consistency between checkpoint content and filename
	now := time.Now()

	// Build checkpoint data
	cp := newCheckpointFromEngine(e, now)

	// Marshal to JSON with indentation for readability
	jsonData, err := cp.ToJSON()
	if err != nil {
		e.printer.Error("checkpoint: failed to marshal JSON", "error", err)
		return
	}

	// Write to file
	filename := fmt.Sprintf("checkpoint-%s.json", now.Format("2006-01-02-15-04"))
	filePath := filepath.Join(checkpointDir, filename)

	if err := os.WriteFile(filePath, jsonData, 0o644); err != nil {
		e.printer.Error("checkpoint: failed to write file", "file", filePath, "error", err)
		return
	}

	e.printer.Info("checkpoint saved", "file", filePath)
}

// shouldCheckpoint determines if a checkpoint should be saved based on configured triggers.
// Returns true if either trigger condition is met.
func (e *Engine) shouldCheckpoint() bool {
	// Check if checkpointing is disabled
	if e.flow.Checkpoint.Task == 0 && e.flow.Checkpoint.Time == 0 {
		return false
	}

	// Check task-based trigger
	if e.flow.Checkpoint.Task > 0 && e.checkpointTransitionCount >= e.flow.Checkpoint.Task {
		return true
	}

	// Check time-based trigger
	if e.flow.Checkpoint.Time > 0 {
		timeSinceLastCheckpoint := time.Since(e.lastCheckpointTime)
		if timeSinceLastCheckpoint >= e.flow.Checkpoint.Time {
			return true
		}
	}

	return false
}

// resetCheckpointCounters resets both trigger counters after a checkpoint is saved.
func (e *Engine) resetCheckpointCounters() {
	e.checkpointTransitionCount = 0
	e.lastCheckpointTime = time.Now()
}

// incrementCheckpointCounter increments the transition counter for task-based checkpoints.
func (e *Engine) incrementCheckpointCounter() {
	e.checkpointTransitionCount++
}
