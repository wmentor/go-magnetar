package flow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
)

const (
	defaultMaxTransitions = 10
	maxContextEntries     = 50
)

// Engine executes a flow by managing tasks and transitions.
type Engine struct {
	flow           *Flow
	tasks          map[string]*Task
	agentStore     AgentAdapter
	printer        printer.Printer
	maxTransitions int
	stuckTasks     []string
	// taskCounter is safe for single-goroutine use only.
	// The engine assumes sequential execution.
	taskCounter int

	// flowStartTime records when the flow started, used for save directory naming
	flowStartTime time.Time

	// workDir is the working directory fixed at Run() start, used for checkpoint and task result paths
	workDir string

	// askService routes human_check approvals. When set (ACP mode), the
	// approval is requested via the service (outgoing session/request_permission)
	// instead of the terminal printer, which must never read stdin in ACP mode.
	// Nil keeps the legacy printer-based approval with free-text feedback.
	askService plugin.AskService

	// Checkpoint tracking fields
	checkpointTransitionCount int       // Counter for task-based checkpoint trigger
	lastCheckpointTime        time.Time // Time of last checkpoint (or flow start if none saved)
	checkpointCounter         int       // Monotonic counter for checkpoint filenames
}

// NewEngine creates a new flow engine.
func NewEngine(flow *Flow, agentStore AgentAdapter, p printer.Printer) *Engine {
	maxTrans := flow.MaxTransitionsPerRule
	if maxTrans == 0 {
		maxTrans = defaultMaxTransitions
	}

	return &Engine{
		flow:           flow,
		tasks:          make(map[string]*Task),
		agentStore:     agentStore,
		printer:        p,
		maxTransitions: maxTrans,
	}
}

// initCheckpoint initializes checkpoint tracking fields at the start of flow execution.
func (e *Engine) initCheckpoint() {
	e.checkpointTransitionCount = 0
	e.lastCheckpointTime = e.flowStartTime
}

// SetAskService installs the human approval service used for human_check
// transitions. It must be called before Run. When set, approvals are requested
// via the service (e.g. the ACP client's permission dialog) instead of the
// terminal printer; the service returns a boolean decision, so rejection
// carries no free-text feedback.
func (e *Engine) SetAskService(svc plugin.AskService) {
	e.askService = svc
}

// Restore restores engine state from a checkpoint file.
// Used when a flow was cancelled and the user wants to continue from where it stopped.
// After Restore, call Continue to resume execution.
func (e *Engine) Restore(checkpointPath string) error {
	// Fix working directory at restore time
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %w", err)
	}
	e.workDir = cwd

	// Read checkpoint file
	data, err := os.ReadFile(checkpointPath)
	if err != nil {
		return fmt.Errorf("checkpoint: read file %s: %w", checkpointPath, err)
	}

	cp, err := CheckpointFromJSON(data)
	if err != nil {
		return err
	}

	// Validate checkpoint belongs to this flow
	if cp.FlowName != e.flow.Name {
		return fmt.Errorf("checkpoint: flow name mismatch: checkpoint is for %q, engine is for %q", cp.FlowName, e.flow.Name)
	}

	// Restore engine state
	e.flowStartTime = cp.FlowStartTime
	e.maxTransitions = cp.MaxTransitions
	e.taskCounter = cp.TaskCounter
	e.stuckTasks = cp.StuckTasks

	// Extract checkpoint number from filename to continue numbering
	// Filename format: checkpoint-NNNNNN.json (6 digits)
	baseName := filepath.Base(checkpointPath)
	if len(baseName) > 16 && baseName[:11] == "checkpoint-" && baseName[len(baseName)-5:] == ".json" {
		numStr := baseName[11 : len(baseName)-5]
		if num, err := strconv.Atoi(numStr); err == nil {
			e.checkpointCounter = num
		}
	}

	// Restore tasks
	e.tasks = make(map[string]*Task, len(cp.Tasks))
	for _, ts := range cp.Tasks {
		task := &Task{
			ID:               ts.ID,
			Type:             ts.Type,
			State:            ts.State,
			Description:      ts.Description,
			Context:          ts.Context,
			TransitionCounts: ts.TransitionCounts,
		}
		e.tasks[ts.ID] = task
	}

	// Initialize checkpoint tracking
	e.checkpointTransitionCount = 0
	e.lastCheckpointTime = cp.CheckpointTime
	e.checkpointCounter = 0 // Will be incremented on next save

	e.printer.Info("checkpoint restored", "file", checkpointPath, "tasks", len(cp.Tasks))
	return nil
}

// Continue resumes flow execution after Restore.
// Continues from the state saved in the checkpoint.
func (e *Engine) Continue(ctx context.Context) error {
	// Reset flow progress when flow completes (success or error)
	defer e.printer.SetFlowProgress(0, 0)

	return e.executeLoop(ctx)
}

// Run executes the flow starting with an initial task.
func (e *Engine) Run(ctx context.Context, initialInput string) error {
	// Record flow start time for save directory naming
	e.flowStartTime = time.Now()

	// Fix working directory at flow start for consistent checkpoint and task result paths
	// Skip if already set (e.g., by tests via setWorkDir)
	if e.workDir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("get working directory: %w", err)
		}
		e.workDir = cwd
	}

	// Initialize checkpoint tracking
	e.initCheckpoint()

	// Reset flow progress when flow completes (success or error)
	defer e.printer.SetFlowProgress(0, 0)

	// Create initial task using the counter for unique ID generation
	e.taskCounter++
	initialTask := &Task{
		ID:               formatTaskID(e.taskCounter),
		Type:             e.flow.Name, // Use flow name as initial task type
		State:            "new",
		Description:      initialInput,
		Context:          []ContextEntry{},
		TransitionCounts: make(map[string]int),
	}

	e.tasks[initialTask.ID] = initialTask

	return e.executeLoop(ctx)
}

// showRestoreHint displays a hint message with the restore command if checkpoints are enabled.
func (e *Engine) showRestoreHint() {
	// Check if checkpoints are enabled
	if e.flow.Checkpoint.Task == 0 && e.flow.Checkpoint.Time == 0 {
		return
	}

	// Find the latest checkpoint file
	latestCheckpoint := e.findLatestCheckpoint()
	if latestCheckpoint == "" {
		return
	}

	// Display restore hint
	e.printer.Info("Flow interrupted. To resume, run:")
	e.printer.Info(fmt.Sprintf("/flow-restore %s", latestCheckpoint))
}

// findLatestCheckpoint finds the most recent checkpoint file for the current flow.
func (e *Engine) findLatestCheckpoint() string {
	if e.workDir == "" {
		return ""
	}

	// Build checkpoint directory pattern
	dirName := fmt.Sprintf("%s-%s", e.flow.Name, e.flowStartTime.Format("2006-01-02-15-04"))
	checkpointDir := filepath.Join(e.workDir, ".flow", dirName, "checkpoints")

	// Read checkpoint directory
	entries, err := os.ReadDir(checkpointDir)
	if err != nil {
		return ""
	}

	// Find checkpoint files and sort them
	var checkpointFiles []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasPrefix(entry.Name(), "checkpoint-") && strings.HasSuffix(entry.Name(), ".json") {
			checkpointFiles = append(checkpointFiles, entry.Name())
		}
	}

	if len(checkpointFiles) == 0 {
		return ""
	}

	// Sort by name (monotonic counter ensures chronological order)
	sort.Strings(checkpointFiles)

	// Return the latest checkpoint (last in sorted order)
	return filepath.Join(checkpointDir, checkpointFiles[len(checkpointFiles)-1])
}

// executeLoop is the common execution loop used by both Run() and Continue().
func (e *Engine) executeLoop(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			// Try to show restore hint if checkpoints are enabled
			e.showRestoreHint()
			return ctx.Err()
		default:
		}

		// Find active task (not done/aborted/stuck)
		activeTask := e.findActiveTask()
		if activeTask == nil {
			// No active tasks, flow complete
			if len(e.stuckTasks) > 0 {
				return fmt.Errorf("flow completed with %d stuck task(s): %s", len(e.stuckTasks), strings.Join(e.stuckTasks, ", "))
			}
			return nil
		}

		// Find transition for task
		transition := e.findTransition(activeTask)
		if transition == nil {
			// No transition found, mark task as completed (terminal state)
			activeTask.State = "completed"
			continue
		}

		// Save counter value before incrementing (for potential rollback on approval rejection)
		key := fmt.Sprintf("%s:%s:%s", activeTask.Type, activeTask.State, transition.Agent)
		savedCount := activeTask.TransitionCounts[key]

		// Check transition limit (stuck detection)
		if err := e.checkTransitionLimit(activeTask, transition); err != nil {
			if errors.Is(err, ErrTaskStuck) {
				e.stuckTasks = append(e.stuckTasks, activeTask.ID)
				e.printer.Error("task stuck in transition loop", "task_id", activeTask.ID, "type", activeTask.Type, "state", activeTask.State)
				continue
			}
			return err
		}

		// Save original state before execution (for potential rollback on approval rejection)
		originalState := activeTask.State

		// Execute task (agent does work)
		if err := e.executeTask(ctx, activeTask, transition); err != nil {
			e.printer.Error("execute task error", "task_id", activeTask.ID, "type", activeTask.Type, "state", activeTask.State, "error", err)
			continue
		}

		// Check approval AFTER execution so human can review agent's work
		if transition.HumanCheck {
			if shouldContinue, err := e.handleApproval(ctx, activeTask, transition, originalState); err != nil {
				// Approval rejected without reject_state
				// Restore counter to not count rejected approvals
				activeTask.TransitionCounts[key] = savedCount
				return fmt.Errorf("execute task %s: %w", activeTask.ID, err)
			} else if !shouldContinue {
				// Approval rejected but reject_state is set, flow continues
				// Restore counter to not count rejected approvals
				activeTask.TransitionCounts[key] = savedCount
				continue
			}
		}

		// Checkpoint: increment transition counter and save if triggers are met
		e.incrementCheckpointCounter()
		if e.shouldCheckpoint() {
			if err := e.saveCheckpoint(); err != nil {
				e.printer.Error("checkpoint save failed", "error", err)
			} else {
				e.resetCheckpointCounters()
			}
		}
	}
}

// CreateTask creates a new task within the flow.
// Called by task_create tool to dynamically add tasks during flow execution.
func (e *Engine) CreateTask(taskType, description, state string) (string, error) {
	if taskType == "" {
		return "", errors.New("task_type is required")
	}
	if description == "" {
		return "", errors.New("description is required")
	}

	// Default state to "new" if empty
	if state == "" {
		state = "new"
	}

	// Generate unique task ID
	e.taskCounter++
	taskID := formatTaskID(e.taskCounter)

	task := &Task{
		ID:               taskID,
		Type:             taskType,
		State:            state,
		Description:      description,
		Context:          []ContextEntry{},
		TransitionCounts: make(map[string]int),
	}

	e.tasks[taskID] = task

	// Update spinner progress to reflect the newly created task
	done, total := e.flowProgress()
	e.printer.SetFlowProgress(done, total)

	return taskID, nil
}

func formatTaskID(counter int) string {
	return fmt.Sprintf("task-%06d", counter)
}

// ChangeState is called by task_state tool to update task state.
func (e *Engine) ChangeState(taskID, newState string, contextData string) error {
	task, ok := e.tasks[taskID]
	if !ok {
		return fmt.Errorf("task not found: %s", taskID)
	}

	task.State = newState

	// Add context data if provided
	if contextData != "" {
		e.addContextEntry(task, "task_state", contextData)
	}

	// Update spinner progress to reflect the state change
	done, total := e.flowProgress()
	e.printer.SetFlowProgress(done, total)

	return nil
}

// findActiveTask finds a task that is not aborted, stuck, or completed.
// If task_types is defined, tasks are prioritized by their type's position in the list.
// Otherwise, tasks are selected in alphabetical order by ID.
func (e *Engine) findActiveTask() *Task {
	if len(e.flow.TaskTypes) == 0 {
		// Legacy logic: alphabetical order by ID
		return e.findActiveTaskLegacy()
	}

	// New logic: prioritize by task type
	var bestTask *Task
	bestPriority := -1

	for _, task := range e.tasks {
		if task.State == "aborted" || task.State == "stuck" || task.State == "completed" {
			continue
		}

		priority := e.getTaskPriority(task.Type)

		if bestTask == nil || priority < bestPriority || (priority == bestPriority && task.ID < bestTask.ID) {
			bestTask = task
			bestPriority = priority
		}
	}

	return bestTask
}

// findActiveTaskLegacy finds an active task using the legacy alphabetical ordering.
func (e *Engine) findActiveTaskLegacy() *Task {
	// Collect and sort task IDs for deterministic ordering
	ids := make([]string, 0, len(e.tasks))
	for id := range e.tasks {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	for _, id := range ids {
		task := e.tasks[id]
		if task.State != "aborted" && task.State != "stuck" && task.State != "completed" {
			return task
		}
	}
	return nil
}

// getTaskPriority returns the priority of a task type based on its position in task_types.
// Returns 0 if the type is not in task_types (highest priority).
func (e *Engine) getTaskPriority(taskType string) int {
	for i, t := range e.flow.TaskTypes {
		if t == taskType {
			return i
		}
	}
	return 0
}

// GetTasksByType returns all completed tasks of the specified type, sorted by ID.
func (e *Engine) GetTasksByType(taskType string) []*Task {
	var result []*Task
	for _, task := range e.tasks {
		if task.Type == taskType && task.State == "completed" {
			result = append(result, task)
		}
	}
	// Sort by ID for deterministic output
	sort.Slice(result, func(i, j int) bool {
		return result[i].ID < result[j].ID
	})
	return result
}

// findTransition finds a matching transition for a task based on task_type and state.
func (e *Engine) findTransition(task *Task) *Transition {
	for i := range e.flow.Transitions {
		t := &e.flow.Transitions[i]
		if t.TaskType == task.Type && t.State == task.State {
			return t
		}
	}
	return nil
}

// checkTransitionLimit checks if a task has exceeded its transition limit.
func (e *Engine) checkTransitionLimit(task *Task, transition *Transition) error {
	key := fmt.Sprintf("%s:%s:%s", task.Type, task.State, transition.Agent)
	task.TransitionCounts[key]++

	limit := transition.MaxTransitions
	if limit == 0 {
		limit = e.maxTransitions
	}

	if task.TransitionCounts[key] > limit {
		task.State = "stuck"
		return ErrTaskStuck
	}

	return nil
}

// executeTask runs a single task by launching the appropriate agent.
// Note: Approval checks are handled in Run() after this method completes.
func (e *Engine) executeTask(ctx context.Context, task *Task, transition *Transition) error {
	// Get agent from store
	agent, err := e.agentStore.Get(transition.Agent)
	if err != nil {
		return fmt.Errorf("get agent %s: %w", transition.Agent, err)
	}

	// Build prompt from transition.prompt with placeholders replaced
	prompt := e.buildPrompt(task, transition.Prompt)

	e.printer.Info("executing task", "task_id", task.ID, "agent", transition.Agent, "state", task.State)

	// Create context with engine and taskID for task_state tool
	ctx = ContextWithEngine(ctx, e, task.ID)

	// Show the running agent name in the TUI spinner while the agent works
	e.printer.SetActivity(transition.Agent)
	defer e.printer.SetActivity("")

	// Report flow progress: count tasks in terminal states vs total tasks
	done, total := e.flowProgress()
	e.printer.SetFlowProgress(done, total)

	// Call agent
	response, err := agent.Ask(ctx, prompt)
	if err != nil {
		return fmt.Errorf("agent ask: %w", err)
	}

	// Add agent response to task context
	e.addContextEntry(task, transition.Agent, response)

	// Save task context to disk if transition has save flag
	if transition.Save {
		// Build combined text from all context entries
		var combinedText strings.Builder
		for _, entry := range task.Context {
			combinedText.WriteString(entry.Data)
			combinedText.WriteString("\n")
		}

		shouldSave := true
		if transition.SaveIf != "" {
			shouldSave = strings.Contains(combinedText.String(), transition.SaveIf)
		}

		if shouldSave {
			if err := e.saveTaskResult(task, transition, combinedText.String()); err != nil {
				e.printer.Error("failed to save task result", "task_id", task.ID, "error", err)
			}
		}
	}

	return nil
}

// buildPrompt replaces placeholders in the transition prompt with task data.
func (e *Engine) buildPrompt(task *Task, template string) string {
	result := template

	// Replace {{task.description}}
	result = strings.ReplaceAll(result, "{{task.description}}", task.Description)

	// Replace {{task.state}}
	result = strings.ReplaceAll(result, "{{task.state}}", task.State)

	// Replace {{task.type}}
	result = strings.ReplaceAll(result, "{{task.type}}", task.Type)

	// Replace {{task.context}} with formatted context
	if len(task.Context) > 0 {
		var sb strings.Builder
		sb.WriteString("Task context:\n\n")
		for i, entry := range task.Context {
			fmt.Fprintf(&sb, "%d. **%s**: %s\n", i+1, entry.Source, entry.Data)
		}
		result = strings.ReplaceAll(result, "{{task.context}}", sb.String())
	} else {
		result = strings.ReplaceAll(result, "{{task.context}}", "")
	}

	return result
}

// flowProgress returns the number of tasks in terminal states and the total task count.
// Terminal states are: completed, aborted, stuck.
func (e *Engine) flowProgress() (int, int) {
	total := len(e.tasks)
	done := 0
	for _, task := range e.tasks {
		switch task.State {
		case "completed", "aborted", "stuck":
			done++
		}
	}
	return done, total
}

// addContextEntry adds a context entry to a task, trimming old entries if at capacity.
func (e *Engine) addContextEntry(task *Task, source, data string) {
	if len(task.Context) >= maxContextEntries {
		task.Context = task.Context[len(task.Context)-maxContextEntries+1:]
	}
	task.Context = append(task.Context, ContextEntry{
		Source: source,
		Data:   data,
	})
}

// saveTaskResult writes the agent's response to .flow/<flow-name>-YYYY-MM-DD-HH-MM/<task-id>-<state>.txt
// in the fixed working directory. The directory is created if it does not exist.
func (e *Engine) saveTaskResult(task *Task, transition *Transition, response string) error {
	dirName := fmt.Sprintf("%s-%s", e.flow.Name, e.flowStartTime.Format("2006-01-02-15-04"))
	dir := filepath.Join(e.workDir, ".flow", dirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create flow directory: %w", err)
	}

	filename := fmt.Sprintf("%s-%s.txt", task.ID, transition.State)
	filePath := filepath.Join(dir, filename)

	if err := os.WriteFile(filePath, []byte(response), 0o644); err != nil {
		return fmt.Errorf("write task result: %w", err)
	}

	e.printer.Info("task result saved", "task_id", task.ID, "file", filePath)
	return nil
}

// approvalPrompt builds the human approval message with task context
// (including the agent's response) for informed decision-making.
func approvalPrompt(task *Task, transition *Transition) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Human approval required for task %s\n", task.ID)
	fmt.Fprintf(&sb, "Task type: %s\n", task.Type)
	fmt.Fprintf(&sb, "Current state: %s\n", task.State)
	fmt.Fprintf(&sb, "Agent: %s\n", transition.Agent)
	fmt.Fprintf(&sb, "Description: %s\n", task.Description)

	// Add context if available
	if len(task.Context) > 0 {
		sb.WriteString("\nTask context:\n")
		for i, entry := range task.Context {
			fmt.Fprintf(&sb, "%d. [%s]: %s\n", i+1, entry.Source, entry.Data)
		}
	}

	sb.WriteString("\nApprove this transition? (yes or specify adjustments): ")

	return sb.String()
}

// waitForApproval prompts the user for approval after the agent completes execution.
// The prompt includes task context (including the agent's response) for informed decision-making.
// Returns (response, error): response contains user's raw input, error is ErrApprovalRejected if rejected.
//
// When an AskService is installed (ACP mode), the approval is requested via the
// service instead of the terminal printer: the printer reads stdin, which in
// ACP mode carries the JSON-RPC protocol stream. The service returns a boolean
// decision, so a rejection carries no free-text feedback (empty response).
func (e *Engine) waitForApproval(ctx context.Context, task *Task, transition *Transition) (string, error) {
	prompt := approvalPrompt(task, transition)

	if e.askService != nil {
		if e.askService.Ask(ctx, prompt) {
			e.printer.Info("Approval granted", "task_id", task.ID)
			return "", nil
		}

		e.printer.Warn("Approval rejected", "task_id", task.ID)
		return "", fmt.Errorf("task %s: %w", task.ID, ErrApprovalRejected)
	}

	// Prompt user for approval via the terminal printer
	response := e.printer.Ask(prompt)

	// Normalize response for comparison
	normalizedResponse := strings.ToLower(strings.TrimSpace(response))

	// Check for approval
	switch normalizedResponse {
	case "yes", "y", "ok", "approve":
		e.printer.Info("Approval granted", "task_id", task.ID)
		return "", nil
	default:
		e.printer.Warn("Approval rejected", "task_id", task.ID, "response", response)
		// If reject_state is set, inform user that their response will be saved
		if transition.RejectState != "" {
			e.printer.Info("Your response will be saved as feedback for the next step", "task_id", task.ID)
		}
		return response, fmt.Errorf("task %s: %w", task.ID, ErrApprovalRejected)
	}
}

// handleApproval manages the approval workflow and handles rejection gracefully.
// originalState is the task state before the agent executed, used to rollback on rejection.
// Returns (shouldContinue, error): shouldContinue is true if approval granted, false if rejected with reject_state set.
func (e *Engine) handleApproval(ctx context.Context, task *Task, transition *Transition, originalState string) (bool, error) {
	userResponse, err := e.waitForApproval(ctx, task, transition)
	if err != nil {
		// Approval rejected
		if errors.Is(err, ErrApprovalRejected) && transition.RejectState != "" {
			// Transition to reject_state
			task.State = transition.RejectState

			// Add user's response to context
			if userResponse != "" {
				e.addContextEntry(task, "approval_rejected", userResponse)
			}

			// Update spinner progress
			done, total := e.flowProgress()
			e.printer.SetFlowProgress(done, total)

			// Return false to indicate flow should continue (no error)
			return false, nil
		}
		// No reject_state set: save user feedback to context before stopping the flow.
		// This preserves user adjustments/clarifications even when the flow terminates.
		if userResponse != "" {
			e.addContextEntry(task, "approval_rejected", userResponse)
		}
		task.State = originalState
		return false, err
	}
	// Approval granted - keep the new state
	return true, nil
}
