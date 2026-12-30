package flow

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// checkpointData represents the complete engine state for JSON serialization.
type checkpointData struct {
	FlowName      string              `json:"flow_name"`
	FlowStartTime time.Time           `json:"flow_start_time"`
	CheckpointTime time.Time          `json:"checkpoint_time"`
	MaxTransitions int                `json:"max_transitions"`
	TaskCounter   int                 `json:"task_counter"`
	StuckTasks    []string            `json:"stuck_tasks"`
	Tasks         []checkpointTask    `json:"tasks"`
}

// checkpointTask represents a task in the checkpoint JSON.
type checkpointTask struct {
	ID               string            `json:"id"`
	Type             string            `json:"type"`
	State            string            `json:"state"`
	Description      string            `json:"description"`
	Context          []ContextEntry    `json:"context"`
	TransitionCounts map[string]int    `json:"transition_counts"`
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

	// Build checkpoint data
	now := time.Now()
	data := e.buildCheckpointData(now)

	// Marshal to JSON with indentation for readability
	jsonData, err := json.MarshalIndent(data, "", "  ")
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

// buildCheckpointData creates a checkpointData struct from the current engine state.
func (e *Engine) buildCheckpointData(checkpointTime time.Time) checkpointData {
	// Convert tasks map to slice
	tasks := make([]checkpointTask, 0, len(e.tasks))
	for _, task := range e.tasks {
		tasks = append(tasks, checkpointTask{
			ID:               task.ID,
			Type:             task.Type,
			State:            task.State,
			Description:      task.Description,
			Context:          task.Context,
			TransitionCounts: task.TransitionCounts,
		})
	}

	// Copy stuck tasks to avoid nil slice
	stuckTasks := make([]string, len(e.stuckTasks))
	copy(stuckTasks, e.stuckTasks)

	return checkpointData{
		FlowName:       e.flow.Name,
		FlowStartTime:  e.flowStartTime,
		CheckpointTime: checkpointTime,
		MaxTransitions: e.maxTransitions,
		TaskCounter:    e.taskCounter,
		StuckTasks:     stuckTasks,
		Tasks:          tasks,
	}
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
