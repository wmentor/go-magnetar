package flow

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// maxCheckpoints is the maximum number of checkpoint files to keep.
// Older checkpoints are removed when this limit is exceeded.
const maxCheckpoints = 10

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
		maps.Copy(tc, task.TransitionCounts)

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
// The file is saved to .flow/{flow-name}-YYYY-MM-DD-HH-MM/checkpoints/checkpoint-NNN.json
// in the fixed working directory. Uses atomic write (write to temp, then rename)
// to prevent corruption. Errors are returned to the caller for logging;
// checkpoint save failures should not stop flow execution.
func (e *Engine) saveCheckpoint() error {
	// Create checkpoint directory
	dirName := fmt.Sprintf("%s-%s", e.flow.Name, e.flowStartTime.Format("2006-01-02-15-04"))
	checkpointDir := filepath.Join(e.workDir, ".flow", dirName, "checkpoints")
	if err := os.MkdirAll(checkpointDir, 0o755); err != nil {
		return fmt.Errorf("checkpoint: create directory %s: %w", checkpointDir, err)
	}

	// Capture timestamp once for consistency between checkpoint content and filename
	now := time.Now()

	// Build checkpoint data
	cp := newCheckpointFromEngine(e, now)

	// Marshal to JSON with indentation for readability
	jsonData, err := cp.ToJSON()
	if err != nil {
		return fmt.Errorf("checkpoint: marshal JSON: %w", err)
	}

	// Use monotonic counter for filename to prevent overwrites within the same minute
	e.checkpointCounter++
	filename := fmt.Sprintf("checkpoint-%03d.json", e.checkpointCounter)
	filePath := filepath.Join(checkpointDir, filename)

	// Atomic write: write to temp file, then rename
	tmpFile := filePath + ".tmp"
	if err := os.WriteFile(tmpFile, jsonData, 0o644); err != nil {
		return fmt.Errorf("checkpoint: write temp file %s: %w", tmpFile, err)
	}
	if err := os.Rename(tmpFile, filePath); err != nil {
		// Clean up temp file on rename failure
		os.Remove(tmpFile)
		return fmt.Errorf("checkpoint: rename %s to %s: %w", tmpFile, filePath, err)
	}

	e.printer.Info("checkpoint saved", "file", filePath)

	// Rotate old checkpoints: keep only the most recent maxCheckpoints files
	if err := e.rotateCheckpoints(checkpointDir); err != nil {
		// Log but don't fail — rotation is best-effort
		e.printer.Error("checkpoint rotation failed", "error", err)
	}

	return nil
}

// rotateCheckpoints removes old checkpoint files, keeping only the most recent maxCheckpoints.
func (e *Engine) rotateCheckpoints(checkpointDir string) error {
	entries, err := os.ReadDir(checkpointDir)
	if err != nil {
		return fmt.Errorf("read checkpoint directory: %w", err)
	}

	// Collect checkpoint files (not .tmp files)
	var checkpointFiles []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		// Skip temp files and non-checkpoint files
		if len(name) < 12 || name[:11] != "checkpoint-" || name[len(name)-5:] != ".json" {
			continue
		}
		checkpointFiles = append(checkpointFiles, name)
	}

	// If within limit, nothing to do
	if len(checkpointFiles) <= maxCheckpoints {
		return nil
	}

	// Sort by name (monotonic counter ensures chronological order)
	sort.Strings(checkpointFiles)

	// Remove oldest files
	filesToRemove := len(checkpointFiles) - maxCheckpoints
	for i := range filesToRemove {
		filePath := filepath.Join(checkpointDir, checkpointFiles[i])
		if err := os.Remove(filePath); err != nil {
			return fmt.Errorf("remove old checkpoint %s: %w", filePath, err)
		}
	}

	return nil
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
