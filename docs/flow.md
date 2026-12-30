# Flow Table: Declarative Task Orchestration

Status: IMPLEMENTED

## Overview

The flow system provides **declarative, state-driven task orchestration** as an alternative to LLM-based orchestration (like `agent_manager`). Instead of the LLM deciding what to do next, transitions are predefined in YAML configuration files. The engine (not LLM) routes tasks based on `task_type` + `state`.

The state-based transition model allows you to build **execution graphs of any complexity** — from simple linear pipelines to branching workflows with parallel tasks, loops, and conditional routing. Each task moves through states based on agent decisions, enabling dynamic control flow while maintaining deterministic execution.

### Key Principles

1. **Task = state + context** — a living object, not a pipeline step
2. **Agents change state via tools** — through the `task_state` tool, not through return values
3. **Transitions = rules** — "if task is of this type in this state, route to this agent with this prompt"
4. **Sequential execution** — tasks are processed one at a time in deterministic order

## Task Model

```go
type ContextEntry struct {
    Source string // "task_state" for tool calls, or agent name for agent responses
    Data   string // message/result from this source
}

type Task struct {
    ID               string
    Type             string         // set to the flow name for the initial task
    State            string         // "new", "explored", "implemented", "completed", etc.
    Description      string
    Context          []ContextEntry // ordered list of context entries (max 50)
    
    // Transition counter: key = "task_type:state:agent", value = count
    TransitionCounts map[string]int
}
```

**Context structure:**
- Context is an ordered list of entries, not a map
- Each entry has `source` (who created it) and `data` (message/result)
- Preserves history of who did what
- Agents can see context from previous agents via `{{task.context}}` placeholder
- Maximum 50 entries; oldest entries are trimmed when capacity is reached

**Context isolation:**
- Each task has its own context
- Context is accumulated as agents respond and `task_state` is called

## Flow Definition (YAML)

```yaml
name: dev-workflow
description: "Full development cycle: research → implementation → review"
disable: false  # set to true to disable this flow

# Hide flow from tool registry and/or chat command listing
hide:
  command: false  # set to true to hide from /flow command listing
  tool: false     # set to true to hide from LLM tool registry

# Global limit of transitions per rule (default: 10 if not specified)
max_transitions_per_rule: 3

# Checkpoint configuration: when to persist task state to disk
# Both triggers are optional; zero values disable the corresponding trigger
checkpoint:
  task: 5     # checkpoint every 5 completed transitions (0 = disabled)
  time: 30s   # checkpoint if 30 seconds passed since last checkpoint (0 = disabled)

transitions:
  # Initial transition: task_type MUST match the flow name, state MUST be "new"
  - task_type: "dev-workflow"
    state: "new"
    agent: explorer
    prompt: |
      Research the task and find:
      - Which files need to be changed
      - What patterns are used in the project
      
      Task: {{task.description}}
      
      Use task_state tool to update state.
    max_transitions: 1  # override global limit for this rule

  - task_type: "dev-workflow"
    state: "explored"
    agent: gocoder
    prompt: |
      Implement task based on research:
      
      Context history:
      {{task.context}}
      
      Use task_state to update state.

  - task_type: "dev-workflow"
    state: "implemented"
    agent: reviewer
    prompt: |
      Review implementation:
      
      Context history:
      {{task.context}}
      
      Use task_state to set state to "approved" or "needs_fix".

  - task_type: "dev-workflow"
    state: "needs_fix"
    agent: gocoder
    prompt: |
      Fix issues:
      
      Context history:
      {{task.context}}
      
      Use task_state to update state.
    max_transitions: 5  # more cycles for fixing

  - task_type: "dev-workflow"
    state: "approved"
    agent: gocoder
    prompt: |
      Finalize the implementation:
      
      Context history:
      {{task.context}}
      
      Use task_state to set state to "done".

  - task_type: "dev-workflow"
    state: "done"
    agent: explorer
    prompt: |
      Verify the final result:
      
      Context history:
      {{task.context}}
      
      Task is complete.
```

**Important:** The initial task created when executing a flow has its `Type` set to the flow's `name`. Therefore, the first transition **must** have `task_type` matching the flow name and `state: "new"`.

### Stage-Based Execution

The `task_types` field defines execution stages by ordering task types. Tasks are executed in the order their types appear in the list, enabling deterministic multi-stage workflows.

```yaml
name: scan-workflow
description: "Security scan: discover targets → scan → analyze results"

# Define execution stages (lower index = higher priority)
task_types:
  - scan-workflow    # Stage 1: Initial discovery (priority 0)
  - scanning         # Stage 2: Active scanning (priority 1)
  - analysis         # Stage 3: Result analysis (priority 2)

transitions:
  - task_type: scan-workflow
    state: new
    agent: discoverer
    prompt: |
      Discover targets to scan:
      {{task.description}}
      
      Create scanning tasks for each target using task_create.
      Use task_state to mark this task complete.

  - task_type: scanning
    state: new
    agent: scanner
    prompt: |
      Scan the target:
      {{task.description}}
      
      Use task_state to mark scan complete with findings.

  - task_type: analysis
    state: new
    agent: analyzer
    prompt: |
      Analyze scan results:
      {{task.description}}
      
      Collect results from all completed scanning tasks using task_results.
      Provide comprehensive analysis.
      Use task_state to mark analysis complete.
```

**How priority works:**
- Each task type's position in `task_types` determines its priority (index = priority)
- Priority 0 is highest, priority 1 is next, etc.
- Task types not listed in `task_types` get priority 0 (highest)
- The engine always selects the active task with the lowest priority number
- Within the same priority, tasks are processed in alphabetical order by ID

**Execution order example:**
```
task_types: [scan-workflow, scanning, analysis]

1. task-000001 (type: scan-workflow, priority: 0) → executed first
2. task-000002, task-000003 (type: scanning, priority: 1) → executed next (alphabetically)
3. task-000004 (type: analysis, priority: 2) → executed last
```

**Backward compatibility:**
- Flows without `task_types` work exactly as before
- Tasks are processed in alphabetical order by ID (legacy behavior)
- Existing flows continue to work without modification

### Prompt Placeholders

The following placeholders are available in transition prompts:

| Placeholder | Description |
|---|---|
| `{{task.description}}` | The task's initial description (user input) |
| `{{task.state}}` | Current task state |
| `{{task.type}}` | Task type (equals flow name for initial task) |
| `{{task.context}}` | Formatted context history (numbered list with sources) |

**Context format example:**
```
Task context:

1. **explorer**: Found 3 files to change: config.go, config_test.go, main.go
2. **gocoder**: Implemented YAML parser with validation support
3. **task_state**: State changed to "implemented"
```

## Flow Loading

Flows are loaded from two directories at startup:

1. **Global flows**: `<config_dir>/flow/*.yml` (typically `~/.go-magnetar/flow/`)
2. **Project flows**: `{current_dir}/.go-magnetar/flows/*.yml` (project-specific flows)

**Loading behavior:**
- All `.yml` files in both directories are loaded at startup
- **Project flows override global flows** with the same name
- Flows with `disable: true` are loaded but not available for execution
- Invalid flows are logged and skipped (other flows continue to load)

**Example directory structure:**
```
~/.go-magnetar/flow/
  dev-workflow.yml      # global flow
  code-review.yml       # global flow

my-project/.go-magnetar/flows/
  go-dev-feature.yml    # project flow (overrides global if same name)
  go-dev-epic.yml       # project flow
```

**Project flows** allow teams to define custom workflows that travel with the repository. They follow the same YAML format as global flows and are automatically discovered when go-magnetar starts in a project directory.

## Flow-Only Agents

Agents used exclusively as flow steps can suppress their `agent_<name>` tool registration to reduce LLM context clutter. Set `hide.tool: true` in the agent's YAML frontmatter:

```yaml
---
name: flow-scanner
description: Scans targets for vulnerabilities
tools:
  - system_grep
  - file_read
hide:
  tool: true
---
You are a security scanner...
```

**Behavior with `hide.tool: true`:**
- ❌ No `agent_flow_scanner` tool registered for other agents
- ✅ Still invocable by flow engine transitions
- ✅ Still accessible via `AgentStore.Get()` programmatically
- ✅ Still listed in `/agent` command output (unless `hide.command: true` is also set)

Combine with `hide.command: true` to completely hide an agent from both the chat interface and the tool system while keeping it available for flow execution only.

See [agent_system.md](./agent_system.md) for complete documentation on hidden agents.

## Flow Tools

go-magnetar dynamically generates dedicated tools for each enabled flow, similar to how `agent_<name>` tools work for subagents. Instead of invoking flows only via chat commands (`/flow-name`), the LLM can call flows as tools during conversation.

### Signature

Each flow-specific tool follows this signature:

```
flow_<name>(message: string) -> string
```

Where `<name>` is the normalized flow name (hyphens replaced with underscores).

### Parameters

| Parameter | Type | Description |
|-----------|------|-------------|
| `message` | string | The initial input to pass to the flow. This becomes the task description for the flow's initial task. |

### Tool Naming

Flow tool names are generated by:
1. Taking the flow name (e.g., `dev-workflow`)
2. Replacing hyphens with underscores (e.g., `dev_workflow`)
3. Adding the `flow_` prefix (e.g., `flow_dev_workflow`)

| Flow Name | Tool Name |
|-----------|-----------|
| `dev-workflow` | `flow_dev_workflow` |
| `scan-flow` | `flow_scan_flow` |
| `code-review` | `flow_code_review` |
| `go-dev-feature` | `flow_go_dev_feature` |
| `go-dev-epic` | `flow_go_dev_epic` |

### Tool Description

Each flow tool's description is automatically taken from the flow's `description` field in its YAML configuration. This helps the LLM understand when to use each flow.

### How It Works

1. At startup, go-magnetar loads all enabled flows from `<config_dir>/flow/*.yml`
2. For each enabled flow with `hide.tool: false` (default), a dedicated tool is registered with the name `flow_<name>`
3. The tool's description is taken from the flow's metadata
4. When the LLM calls a flow tool, the flow engine executes the entire flow with the provided message
5. The flow tool returns a success message upon completion
6. Flow tools are marked as sequential (`OptionSequential()`) since they are long-running operations

### Usage Example

If you have a flow defined as:

```yaml
name: code-review
description: "Automated code review: find bugs, check style, suggest improvements"
transitions:
  - task_type: "code-review"
    state: "new"
    agent: reviewer
    prompt: |
      Review the code:
      {{task.description}}
```

The generated tool will be:
- **Name**: `flow_code_review`
- **Description**: "Automated code review: find bugs, check style, suggest improvements"
- **Parameters**: `message` (string)

The LLM can invoke this tool when it determines that a structured code review process is needed:

```text
User: Can you review the auth module for issues?
Agent: [Uses flow_code_review tool to invoke the code-review flow]
```

### Flow Tools vs Chat Commands

| Aspect | Flow Tool (`flow_<name>`) | Chat Command (`/<name>`) |
|---|---|---|
| Invoked by | LLM during conversation | User directly in the REPL |
| Input | `message` parameter | Text after the command |
| Use case | LLM decides a flow is appropriate | User explicitly wants to run a flow |
| Result | Returned to LLM for further processing | Displayed in terminal |

### Implementation Details

- **Normalization**: `internal/flow/normalize.go` provides `NormalizeFlowName()` which replaces hyphens with underscores for OpenAI tool naming compatibility
- **Tool registration**: `internal/plugins/flow/plugin.go` iterates through `FlowStore.List()` and registers a `FlowTool` for each enabled flow
- **Execution**: `FlowTool.Exec()` calls `FlowStore.Exec()` which runs the complete flow engine
- **Activity tracking**: The TUI spinner shows the flow name during execution

## Human-in-the-Loop

The flow engine supports human-in-the-loop workflows through the `human_check` field on transitions. When enabled, the engine prompts the user for approval after the agent completes, before finalizing the state transition.

### Configuration

Add `human_check: true` to any transition that requires human approval:

```yaml
name: dev-workflow
description: "Development workflow with human approval"

transitions:
  - task_type: "dev-workflow"
    state: "new"
    agent: explorer
    prompt: |
      Research the task:
      {{task.description}}
      
      Use task_state to update state.

  - task_type: "dev-workflow"
    state: "explored"
    agent: gocoder
    prompt: |
      Implement the feature:
      {{task.context}}
      
      Use task_state to update state.

  - task_type: "dev-workflow"
    state: "implemented"
    agent: reviewer
    human_check: true  # Human approves after reviewer completes
    prompt: |
      Review the implementation:
      {{task.context}}
      
      Use task_state to set state to "approved" or "needs_fix".

  - task_type: "dev-workflow"
    state: "approved"
    agent: gocoder
    prompt: |
      Finalize:
      {{task.context}}
      
      Use task_state to mark complete.
```

### How It Works

When a transition has `human_check: true`:

1. **Agent execution**: The agent executes and performs its work
2. **Approval prompt**: After the agent completes, the engine displays task information and prompts the user
3. **User input**: The user can approve or provide adjustments/clarifications
4. **Approval responses**: `yes`, `y`, `ok`, `approve` (case-insensitive) continue the flow
5. **Rejection with feedback**: Any other response is treated as rejection, but the user's feedback is saved to the task context with source `approval_rejected`

This allows the human to review the agent's actual work and provide feedback before approving the transition.

### Approval Prompt

The approval prompt includes:
- Task ID
- Task type
- Current state
- Agent name
- Task description
- Task context (if available)

Example prompt:
```
Human approval required for task task-000001
Task type: dev-workflow
Current state: implemented
Agent: reviewer
Description: Implement YAML config support

Task context:
1. [explorer]: Found 3 files to modify: config.go, config_test.go, main.go
2. [gocoder]: Implemented YAML parser with validation support

Approve this transition? (yes or specify adjustments):
```

### Use Cases

**Code Review Approval**: Require human approval after the reviewer agent completes
```yaml
- task_type: "dev-workflow"
  state: "implemented"
  agent: reviewer
  human_check: true
  prompt: "Review: {{task.context}}"
```

**Deployment Approval**: Require human approval after the deployer agent completes
```yaml
- task_type: "deploy-workflow"
  state: "ready"
  agent: deployer
  human_check: true
  prompt: "Deploy to production: {{task.context}}"
```

**Budget Approval**: Require human approval for expensive operations
```yaml
- task_type: "analysis-workflow"
  state: "estimated"
  agent: executor
  human_check: true
  prompt: "Estimated cost: $500. Proceed? {{task.context}}"
```

### Handling Approval Rejection

When approval is rejected (any response other than yes/y/ok/approve), the user's feedback is **always saved to the task context** with source `approval_rejected`. This ensures user adjustments and clarifications are preserved regardless of whether the flow continues or stops.

#### Default Behavior (Stop Flow with Feedback Preserved)

When `reject_state` is not set (or empty), rejection stops the flow with `ErrApprovalRejected`, but the user's feedback is saved to context before stopping:

```go
err := engine.Run(ctx, "task")
if errors.Is(err, flow.ErrApprovalRejected) {
    // User feedback is available in task.Context with source "approval_rejected"
    log.Println("User rejected the transition")
}
```

**Example context after rejection (without reject_state):**

```
Task context:

1. **explorer**: Found 3 files to modify: config.go, config_test.go, main.go
2. **gocoder**: Implemented YAML parser with validation support
3. **approval_rejected**: The implementation looks incomplete, need to add error handling for edge cases
```

#### Graceful Rejection with `reject_state`

Set `reject_state` to specify an alternative state when approval is rejected. The flow continues, and the user's response is saved to the task context:

```yaml
name: dev-workflow
description: "Development workflow with graceful approval rejection"

transitions:
  - task_type: "dev-workflow"
    state: "new"
    agent: explorer
    prompt: |
      Research the task:
      {{task.description}}
      
      Use task_state to update state.

  - task_type: "dev-workflow"
    state: "explored"
    agent: gocoder
    prompt: |
      Implement the feature:
      {{task.context}}
      
      Use task_state to update state.

  - task_type: "dev-workflow"
    state: "implemented"
    agent: reviewer
    human_check: true
    reject_state: "rejected"  # Transition to "rejected" state if approval fails
    prompt: |
      Review the implementation:
      {{task.context}}
      
      Use task_state to set state to "approved" or "needs_fix".

  - task_type: "dev-workflow"
    state: "rejected"
    agent: mediator
    prompt: |
      The user rejected the review transition.
      
      User feedback:
      {{task.context}}
      
      Analyze the feedback and decide:
      - Should we proceed with review anyway? Set state to "implemented".
      - Should we skip review? Set state to "approved".
      - Should we abort? Set state to "aborted".
      
      Use task_state to update state.

  - task_type: "dev-workflow"
    state: "approved"
    agent: gocoder
    prompt: |
      Finalize:
      {{task.context}}
      
      Use task_state to mark complete.
```

**How it works:**

1. User rejects approval (any response other than yes/y/ok/approve)
2. User is informed: "Your response will be saved as feedback for the next step"
3. Task state changes to the value of `reject_state` (e.g., "rejected")
4. User's response text is added to task context with source "approval_rejected"
5. Flow continues by finding a transition for the new state
6. The next agent can read the user's feedback via `{{task.context}}`

**Note:** User feedback is always saved to context when approval is rejected, regardless of whether `reject_state` is set. This ensures feedback is preserved even when the flow stops.

**Example context after rejection:**

```
Task context:

1. **explorer**: Found 3 files to modify: config.go, config_test.go, main.go
2. **gocoder**: Implemented YAML parser with validation support
3. **approval_rejected**: The implementation looks incomplete, need to add error handling for edge cases
```

**Use cases:**

- **Mediator agent**: An agent analyzes user feedback and decides the next step
- **Retry with modifications**: Allow user to provide feedback before retrying
- **Alternative workflow**: Branch to a different workflow path based on rejection
- **Graceful degradation**: Skip the rejected step and continue with remaining steps

### Transition Counter Behavior on Rejection

When approval is rejected, the flow engine properly handles transition counters to ensure rejected transitions don't count against the limit:

1. **Original state counter is rolled back**: The transition counter for the state the task was in before agent execution is restored to its saved value. This means rejected transitions don't increment the counter.

2. **Target state counter is never incremented**: If the agent called `task_state` to transition to a target state (e.g., "implemented"), but approval is rejected, the counter for that target state is never incremented because the flow never actually reaches it.

**Example scenario:**

```yaml
transitions:
  - task_type: "dev-workflow"
    state: "new"
    agent: gocoder
    human_check: true
    reject_state: "rejected"
    prompt: "Implement feature"

  - task_type: "dev-workflow"
    state: "rejected"
    agent: mediator
    prompt: "Handle rejection"

  - task_type: "dev-workflow"
    state: "implemented"
    agent: reviewer
    prompt: "Review implementation"
```

**Flow execution:**
1. Task starts in "new" state, counter for "new" is 0
2. Agent executes and calls `task_state("implemented")`
3. Approval is requested (human_check: true)
4. User rejects approval
5. Counter for "new" state is rolled back to 0 (not incremented)
6. State changes to "rejected" (via reject_state)
7. Counter for "implemented" state remains 0 (never incremented, flow never reached it)
8. Flow continues with the "rejected" state transition

This behavior ensures that:
- Rejected transitions don't contribute to the stuck detection limit
- The transition limit accurately reflects only approved transitions
- Users can reject multiple times without prematurely triggering stuck detection

### Implementation Details

- Approval is checked in `Run()` after the agent completes execution
- Approval routing depends on the installed `plugin.AskService` (`Engine.SetAskService` / `Store.SetAskService`):
  - **Terminal modes (TUI/CLI)**: no service is installed into the flow store — the `printer.Ask()` method reads free-text user input from the terminal. The user can approve (`yes`/`y`/`ok`/`approve`) **or type adjustment feedback**, which is saved to task context with source `approval_rejected` and passed to the `reject_state` step
  - **ACP mode**: `acpFlow` installs the ACP `AskService` into the flow store, so approvals are requested via an outgoing `session/request_permission` request — the human approves in the IDE. The terminal printer is never used (stdin carries the JSON-RPC protocol stream). The ACP permission response is a boolean option selection, so a rejection carries **no free-text feedback**: `reject_state` still works, but no `approval_rejected` context entry is created. To give textual feedback in ACP mode, reject the transition and send the adjustments as the next prompt (or use a flow whose `reject_state` step asks the agent to request clarification). Cancellation, client rejection and stream shutdown all deny (fail-closed)
- Approval prompts include full task context for informed decision-making
- When `reject_state` is set:
  - Task state changes to the specified value
  - User's response is saved to context with source "approval_rejected"
  - User is informed that their response will be saved as feedback
  - Flow continues (no error returned)
  - Transition counter for the original state is rolled back
- When `reject_state` is empty (default):
  - Rejected transitions return `ErrApprovalRejected` and stop the flow
  - Transition counter for the original state is rolled back
- The approval check does not count against transition limits

## Saving Task Results

Transitions support saving the full task context to disk for later inspection or external processing.

### Configuration

Add `save: true` to any transition to persist the task context after the agent completes:

```yaml
transitions:
  - task_type: "scan-workflow"
    state: "analyzed"
    agent: analyzer
    save: true
    prompt: |
      Analyze the scan results:
      {{task.description}}

      Use task_state to mark analysis complete.
```

When `save: true`, the engine writes the entire `task.Context` (all `ContextEntry` records concatenated) to `.flow/<flow-name>-YYYY-MM-DD-HH-MM/<task-id>-<state>.txt` in the current working directory. The `.flow/<flow-name>-YYYY-MM-DD-HH-MM/` directory is created automatically if it does not exist. The timestamp is captured when the flow starts executing.

**File naming**: `<task-id>-<state>.txt`, where `<state>` is the transition's `state` field (the state that triggered the transition, not the state the agent may have set via `task_state`).

**Directory naming**: `<flow-name>-YYYY-MM-DD-HH-MM`, where the timestamp is the flow start time. This ensures each flow execution has its own directory, preventing overwrites when running the same flow multiple times.

**Content**: The file contains all context entries joined together — agent responses, `task_state` calls, approval feedback, etc. This ensures that markers or important data in intermediate context entries are not lost.

### Conditional Saving with `save_if`

Use `save_if` to save only when the combined context contains a specific substring:

```yaml
transitions:
  - task_type: "scan-workflow"
    state: "analyzed"
    agent: analyzer
    save: true
    save_if: "VULNERABILITY_FOUND"
    prompt: |
      Analyze the scan results:
      {{task.description}}

      Use task_state to mark analysis complete.
```

**Behavior:**
- `save_if` is checked against the combined text of **all** `task.Context` entries, not just the last agent response
- If `save_if` is empty (default), the context is always saved when `save: true`
- If `save_if` is set, the file is written only when at least one context entry contains the substring

This is important when the agent may call `task_state` with a marker in one context entry, but the final text response may not contain it. Checking the full context prevents missed saves.

### Use Cases

- **Selective artifact collection**: Save only tasks that found vulnerabilities or issues
- **Debugging**: Persist intermediate results for flow troubleshooting
- **External processing**: Feed task outputs to other tools or pipelines
- **Audit trail**: Keep a record of what each agent produced at each step

## Checkpoints

Checkpoints save the complete flow engine state to disk at configurable intervals. They are designed for **debugging, monitoring, and future resume capability**. Checkpoints are optional and disabled by default.

### Overview

When enabled, the flow engine periodically writes a JSON snapshot of its entire state — all tasks, their states, contexts, transition counts, and metadata — to disk. This provides:

- **Debugging**: Inspect the exact state of a flow at any point during execution
- **Monitoring**: Track flow progress externally by reading checkpoint files
- **Future resume**: Checkpoints are designed to support resuming interrupted flows (not yet implemented)

### Configuration

Add a `checkpoint` section to your flow YAML:

```yaml
name: my-flow

checkpoint:
  task: 5        # checkpoint every 5 completed transitions (0 = disabled)
  time: 30s      # checkpoint if 30 seconds passed since last checkpoint (0 = disabled)

transitions:
  - task_type: "my-flow"
    state: "new"
    agent: worker
    prompt: "Do work"
```

#### Parameters

| Parameter | Type | Description |
|---|---|---|
| `task` | int | Checkpoint after every N completed transitions. `0` disables this trigger (default). |
| `time` | duration | Checkpoint if this duration has passed since the last checkpoint. `0` disables this trigger (default). Accepts Go duration strings: `"30s"`, `"1m"`, `"5m"`, etc. |

Both triggers can be used independently or together. If the `checkpoint` section is omitted entirely, no checkpoints are created (backward compatible).

### Checkpoint Location

Checkpoints are saved in the `.flow/` directory in the current working directory, alongside task results saved by the `save` transition flag:

```
.flow/{flow-name}-YYYY-MM-DD-HH-MM/checkpoints/
```

**Filename format:**

```
checkpoint-NNNNNN.json
```

Where `NNNNNN` is a monotonically increasing counter with 6 digits (e.g., `checkpoint-000001.json`, `checkpoint-000002.json`). The timestamp in the directory name is the flow start time. Multiple checkpoints can exist for a single flow execution.

**Example path:**

```
.flow/my-flow-2024-01-15-14-30/checkpoints/checkpoint-000003.json
```

### Checkpoint Content

Each checkpoint is a human-readable, indented JSON file containing the complete engine state:

```json
{
  "flow_name": "my-flow",
  "flow_start_time": "2024-01-15T14:30:00Z",
  "checkpoint_time": "2024-01-15T14:32:15Z",
  "max_transitions": 10,
  "task_counter": 5,
  "stuck_tasks": [],
  "tasks": [
    {
      "id": "task-000001",
      "type": "my-flow",
      "state": "explored",
      "description": "Implement feature X",
      "context": [
        {"source": "explorer", "data": "Found 3 files to modify..."},
        {"source": "task_state", "data": "State changed to explored"}
      ],
      "transition_counts": {
        "my-flow:new:explorer": 1,
        "my-flow:explored:gocoder": 1
      }
    },
    {
      "id": "task-000002",
      "type": "sub-task",
      "state": "completed",
      "description": "Sub-task description",
      "context": [...],
      "transition_counts": {...}
    }
  ]
}
```

**Fields:**

| Field | Description |
|---|---|
| `flow_name` | Name of the flow |
| `flow_start_time` | When the flow started executing |
| `checkpoint_time` | When this checkpoint was saved |
| `max_transitions` | Global transition limit per rule |
| `task_counter` | Internal counter for unique task ID generation |
| `stuck_tasks` | List of task IDs that exceeded their transition limit |
| `tasks` | Complete list of all tasks with their current state, context, and transition counts |

### Trigger Behavior

**Task-based trigger (`task: N`):**
- Counts completed transitions (successful agent executions that did not result in stuck/failed states)
- After every Nth completed transition, a checkpoint is saved
- The transition counter resets to 0 after a checkpoint is saved

**Time-based trigger (`time: duration`):**
- Checks elapsed time since the last checkpoint (or since flow start if no checkpoint has been saved)
- If the specified duration has passed, a checkpoint is saved
- The timer resets after a checkpoint is saved

**Combined behavior:**
- Both triggers work independently — whichever condition is met first fires the checkpoint
- If both conditions are met simultaneously (e.g., the Nth transition also happens after the time threshold), only one checkpoint is saved
- After a checkpoint is saved, both the task counter and the time timer reset

### Examples

#### Example 1: Task-based checkpointing

Checkpoint every 3 transitions — useful for flows with predictable step counts:

```yaml
name: scan-flow

checkpoint:
  task: 3  # checkpoint every 3 transitions

transitions:
  - task_type: "scan-flow"
    state: "new"
    agent: scanner
    prompt: |
      Scan targets:
      {{task.description}}
      Use task_state to update state.

  - task_type: "scan-flow"
    state: "scanned"
    agent: analyzer
    prompt: |
      Analyze results:
      {{task.context}}
      Use task_state to mark complete.
```

#### Example 2: Time-based checkpointing

Checkpoint every 5 minutes — useful for long-running flows where transition count is unpredictable:

```yaml
name: long-running-flow

checkpoint:
  time: 5m  # checkpoint every 5 minutes

transitions:
  - task_type: "long-running-flow"
    state: "new"
    agent: worker
    prompt: |
      Process data:
      {{task.description}}
      Use task_state to update state.
```

#### Example 3: Both triggers

Checkpoint every 10 transitions OR every 2 minutes, whichever comes first — provides both activity-based and time-based safety nets:

```yaml
name: critical-flow

checkpoint:
  task: 10  # checkpoint every 10 transitions
  time: 2m  # or every 2 minutes, whichever comes first

transitions:
  - task_type: "critical-flow"
    state: "new"
    agent: processor
    prompt: |
      Critical processing:
      {{task.description}}
      Use task_state to update state.
```

### Error Handling

Checkpoint save failures are **non-fatal**:

- If a checkpoint cannot be saved (file system errors, permission issues, disk full), the error is logged via the printer's error output
- The flow continues execution normally — checkpoint failures never stop or interrupt the flow
- The task counter and time timer still reset after a failed checkpoint attempt, so the engine does not retry immediately

### Validation

The flow validation layer (`internal/flow/validate.go`) checks checkpoint configuration at load time:

- `checkpoint.task` must be non-negative (≥ 0)
- `checkpoint.time` must be non-negative (≥ 0)

Invalid configurations produce errors like:
```
flow "my-flow": checkpoint.task must be non-negative, got -1
flow "my-flow": checkpoint.time must be non-negative, got -5s
```

### Resuming from Checkpoints

Use the `/flow-restore` chat command to restore a flow from a checkpoint file and continue execution:

```bash
> /flow-restore .flow/my-flow-2024-01-15-14-30/checkpoints/checkpoint-003.json
Flow restored and completed successfully
```

**How it works:**
1. The command reads the checkpoint JSON file
2. A new engine is created with the same flow definition
3. Engine state is restored from the checkpoint (tasks, counters, stuck tasks)
4. Execution continues from where it left off

**Typical scenario:**
1. User starts a flow: `/flow my-flow some task`
2. Flow runs and saves checkpoints
3. User cancels execution (Ctrl+C)
4. Later, user decides to continue
5. User runs: `/flow-restore .flow/my-flow-2024-01-15-14-30/checkpoints/checkpoint-003.json`
6. Flow resumes from the checkpoint state

**Validation:**
- The checkpoint's `flow_name` must match a loaded flow definition
- The flow must not be disabled
- The checkpoint file must be valid JSON

**Programmatic usage:**

```go
engine := NewEngine(flow, agentStore, printer)
err := engine.Restore(".flow/my-flow-2024-01-15-14-30/checkpoints/checkpoint-003.json")
if err != nil {
    return err
}
err = engine.Continue(ctx)
```

## Agent Tools

### `task_state` — change current task state

The `task_state` tool allows agents to change the task state during flow execution.

**Parameters:**

| Parameter | Type | Description |
|---|---|---|
| `state` | string | New task state (required) |
| `context` | string | Optional context data to add to the task history |

**Usage examples:**

```go
// Set state with context message
task_state({
    "state": "explored",
    "context": "Found 3 files to change: config.go, config_test.go, main.go. Using plugin pattern for tool registration."
})

// Set state without context
task_state({
    "state": "implemented"
})

// Set state with error context
task_state({
    "state": "needs_fix",
    "context": "Issues found: 1. Missing test for edge case 2. No error handling for invalid YAML"
})
```

**Context accumulation:**
- Each `task_state` call with a non-empty `context` adds a new `ContextEntry` to the task's context list
- The source is automatically set to `"task_state"` for tool-originated entries
- Agent responses are also added to context with the agent name as source
- Agents can read previous context entries via `{{task.context}}` in prompts
- **Immediate progress update**: When a task transitions to a terminal state (completed, aborted, stuck), the TUI spinner's done count is updated immediately, so the progress indicator reflects the change right away

**CRITICAL: Data Passing Between Steps**

The flow engine automatically saves the **agent's text response** to `task.Context` after each step:

```go
// In internal/flow/engine.go, executeTask():
response, err := agent.Ask(ctx, prompt)
task.Context = append(task.Context, ContextEntry{
    Source: transition.Agent,
    Data:   response,  // Agent's text response is saved here
})
```

The `task_results` tool reads the **last** `ContextEntry` from each completed task:

```go
// In internal/tools/flow/task_results.go:
lastEntry := task.Context[len(task.Context)-1]
sb.WriteString(lastEntry.Data)
```

**Therefore: the agent's text response is the ONLY channel for passing data to subsequent steps.**

When writing flow step prompts that produce output for aggregation:

**CORRECT pattern:**
```yaml
prompt: |
  Analyze the code and find bugs.
  
  Steps:
  1. Read files and analyze for issues.
  2. Return ALL findings as your text response in structured format.
  3. Call task_state with state="completed" (no context parameter needed).
  
  IMPORTANT: Your text response is automatically saved and will be read
  by the aggregation step. Include ALL findings in your response.
```

**INCORRECT pattern (DO NOT USE):**
```yaml
prompt: |
  Analyze the code and find bugs.
  
  Steps:
  1. Read files and analyze for issues.
  2. Call task_state with state="completed" and context="bug reports here".
  3. Return EMPTY response.
  
  # WRONG: task_state context is NOT read by task_results!
  # The agent's text response is what gets passed to the next step.
```

### `task_create` — create a new task dynamically

The `task_create` tool allows agents to create new tasks within the flow during execution. This enables dynamic task generation based on runtime conditions.

**Parameters:**

| Parameter | Type | Description |
|---|---|---|
| `task_type` | string | Type of the task (must match a `task_type` in flow transitions) (required) |
| `description` | string | Task description explaining what needs to be done (required) |
| `state` | string | Initial state of the task (defaults to `"new"` if empty) |

**Usage examples:**

```go
// Create a task with default state "new"
task_create({
    "task_type": "code_review",
    "description": "Review the authentication module for security issues"
})

// Create a task with custom initial state
task_create({
    "task_type": "testing",
    "description": "Write unit tests for the new API endpoints",
    "state": "pending"
})

// Create a sub-task from within an agent
task_create({
    "task_type": "documentation",
    "description": "Update API documentation to reflect the new endpoints"
})
```

**Behavior:**
- The new task is added to the engine's task map and will be picked up by the main execution loop
- Task IDs are automatically generated and guaranteed to be unique (e.g., `task-000002`, `task-000003`, etc.)
- The task must have a matching transition in the flow definition (based on `task_type` and `state`)
- Created tasks are processed in deterministic order (sorted by task ID)
- If no transition matches the task's type and state, the task is marked as `completed` (terminal state)
- **Immediate progress update**: The TUI spinner's total task count is updated immediately when the task is created, so the progress indicator reflects the new task right away

**Use cases:**
- Dynamic task generation based on analysis results
- Creating sub-tasks for complex workflows
- Parallel task creation for independent work items
- Conditional task creation based on runtime conditions

### `task_results` — collect results from completed tasks

The `task_results` tool collects results from all completed tasks of a specified type. This is useful in stage-based workflows where later stages need to aggregate results from earlier stages.

**Parameters:**

| Parameter | Type | Description |
|---|---|---|
| `type` | string | Task type to collect results from (required) |

**Usage examples:**

```go
// Collect results from all completed scanning tasks
task_results({
    "type": "scanning"
})

// Collect results from completed analysis tasks
task_results({
    "type": "analysis"
})
```

**Output format:**

The tool returns formatted output with the last `ContextEntry` from each completed task:

```
Results from 3 completed "scanning" tasks:

--- task-000002 ---
Found 5 vulnerabilities in auth module:
1. SQL injection in login handler
2. XSS in user profile page
...

--- task-000003 ---
Found 2 vulnerabilities in API module:
1. Missing rate limiting
2. Insecure direct object reference

--- task-000004 ---
No vulnerabilities found in public module
```

**Behavior:**
- Returns results only from tasks with `state: "completed"`
- Extracts the last `ContextEntry.Data` from each task (typically the agent's final response)
- Tasks are sorted by ID for deterministic output
- Returns an empty list message if no completed tasks of the specified type exist
- Requires active flow context (cannot be called outside flow execution)

**Use cases:**
- Aggregating results from multiple parallel tasks
- Collecting scan results before analysis
- Summarizing outputs from distributed work items
- Building comprehensive reports from stage outputs

**Example in stage-based workflow:**

```yaml
name: scan-workflow
task_types:
  - scan-workflow
  - scanning
  - analysis

transitions:
  - task_type: analysis
    state: new
    agent: analyzer
    prompt: |
      Analyze all scan results:
      
      {{task.description}}
      
      First, collect results from all completed scanning tasks:
      task_results({"type": "scanning"})
      
      Then provide comprehensive analysis of all findings.
      Use task_state to mark analysis complete.
```

## Engine

### Core Loop

```go
func (e *Engine) Run(ctx context.Context, initialInput string) error {
    // Create initial task with Type = flow.Name, State = "new"
    initialTask := &Task{
        ID:          "task-000001",
        Type:        e.flow.Name,
        State:       "new",
        Description: initialInput,
    }

    for {
        // Check for context cancellation
        select {
        case <-ctx.Done():
            return ctx.Err()
        default:
        }

        // Find active task (not aborted/stuck/completed)
        task := e.findActiveTask()
        if task == nil {
            // All tasks done
            if len(e.stuckTasks) > 0 {
                return error("flow completed with stuck tasks")
            }
            return nil
        }

        // Find transition by task_type + state
        transition := e.findTransition(task)
        if transition == nil {
            // No transition found → terminal state
            task.State = "completed"
            continue
        }

        // Check transition limit (stuck detection)
        if err := e.checkTransitionLimit(task, transition); err != nil {
            // Mark as stuck and continue to next task
            e.stuckTasks = append(e.stuckTasks, task.ID)
            continue
        }

        // Launch agent with prompt
        if err := e.executeTask(ctx, task, transition); err != nil {
            return err
        }
    }
}
```

### Task Execution

When executing a task:
1. The engine retrieves the agent by name from the agent store
2. The prompt template is rendered with task data (placeholders replaced)
3. The engine and task ID are injected into the context (for `task_state` tool access)
4. The running agent's name is shown in the TUI spinner via `printer.SetActivity(transition.Agent)` (cleared with `SetActivity("")` when the step finishes, including on error)
5. The flow progress (completed tasks / total tasks) is reported via `printer.SetFlowProgress(done, total)` and displayed in the TUI spinner as `agent_name (3/7)`
6. The agent's `Ask` method is called with the rendered prompt
7. The agent's response is added to the task's context with the agent name as source
8. If the transition has `human_check: true`, the engine prompts the user for approval AFTER the agent completes, allowing the human to review the agent's work before accepting the transition

**Flow Progress Display:**

The TUI spinner shows the current agent name along with task progress:

```
⠋ agent_name (3/7) · 12s   esc interrupt
```

- `done` = number of tasks in terminal states (completed, aborted, stuck)
- `total` = total number of tasks in the flow
- Progress is only shown when `total > 0` (i.e., during flow execution)
- In non-flow contexts, the display remains unchanged (no progress indicator)

**Progress Updates:**

The flow progress is updated immediately in the following scenarios:

1. **Task creation**: When `task_create` is called, the total count increases immediately
2. **State changes**: When `task_state` changes a task to a terminal state, the done count increases immediately
3. **Before agent execution**: Progress is refreshed before each agent starts processing a task
4. **Flow completion**: Progress is reset to `(0, 0)` when the flow completes (success or error)

This ensures the spinner always reflects the current state of the flow, even when tasks are dynamically created or states change during agent execution.

### Stuck Detection

When a task exceeds the transition limit for a rule:
- The task state is set to `"stuck"`
- The task ID is added to the `stuckTasks` list
- An error is logged via the printer
- The engine continues to the next active task
- When all tasks are processed, if any are stuck, the flow returns an error listing stuck tasks

**No interactive user intervention** — stuck tasks are simply reported.

## Execution Example

```
1. User runs: /flow dev-workflow Implement YAML config support

2. Engine creates task-000001: type="dev-workflow", state="new"
   → transition: dev-workflow + new → explorer
   → explorer researches, calls task_state("explored", "Found files...")
   → explorer response added to context

3. task-000001 in state "explored"
   → transition: dev-workflow + explored → gocoder
   → gocoder implements, calls task_state("implemented", "Modified files...")
   → gocoder response added to context

4. task-000001 in state "implemented"
   → transition: dev-workflow + implemented → reviewer
   → reviewer checks, calls task_state("approved", "All checks passed")

5. task-000001 in state "approved"
   → transition: dev-workflow + approved → gocoder
   → gocoder finalizes, calls task_state("done")

6. task-000001 in state "done"
   → transition: dev-workflow + done → explorer
   → explorer verifies

7. No transition for state "done" (or agent marks it terminal)
   → task-000001 state = "completed"
   → No active tasks → flow complete
```

## Transition Limits

**Purpose:** prevent infinite loops like `gocoder → reviewer → gocoder → reviewer → ...`

**Configuration:**
- Global limit: `max_transitions_per_rule: 3` (in flow YAML, default: 10)
- Per-rule override: `max_transitions: 5` (in specific transition)

**Counter key:** `task_type:state:agent`

**Example:**
```
task-000001: implemented → reviewer (count: 1/3) → needs_fix
task-000001: needs_fix → gocoder (count: 1/5) → implemented
task-000001: implemented → reviewer (count: 2/3) → needs_fix
task-000001: needs_fix → gocoder (count: 2/5) → implemented
task-000001: implemented → reviewer (count: 3/3) → needs_fix
task-000001: needs_fix → gocoder (count: 3/5) → implemented
task-000001: implemented → reviewer (count: 4 > 3) → STUCK → logged, skipped
```

## Task Lifecycle

**Terminal states (no further processing):**
- `completed` — no transition found for current state (natural completion)
- `aborted` — cancelled
- `stuck` — exceeded transition limit

**Intermediate states** are defined by the flow (e.g., `new`, `explored`, `planned`, `implemented`, `approved`, `done`).

**Completion:**
- Engine runs until ALL tasks are in a terminal state
- If any tasks are stuck, the flow returns an error listing them
- Context cancellation (e.g., Ctrl+C) stops the engine immediately

## Chat Commands

### `/flow` — list available flows

```bash
> /flow
Available flows:

- **dev-workflow**: Full development cycle: research → implementation → review
- **code-review**: Automated code review process
```

### Direct flow invocation

Flows can be invoked directly as slash commands using the flow name:

```bash
# Execute a flow with initial input
> /dev-workflow Implement YAML config support
Starting flow: dev-workflow
...
Flow 'dev-workflow' completed successfully

# Execute a flow without input
> /scan-flow
Starting flow: scan-flow
...
```

**Syntax:** `/<flow-name> [message]`

- `/<flow-name>` — executes the flow with an empty initial input
- `/<flow-name> <message>` — executes the flow with the given message as the initial task description
- Matching is case-insensitive (`/Dev-Workflow` works the same as `/dev-workflow`)

### `/flow <name> <input>` — alternative syntax

The original `/flow` command syntax is also supported:

```bash
> /flow dev-workflow Implement YAML config support
```

**Behavior:**
- `/flow` (no args) — lists all enabled flows with name and description (flows with `hide.command: true` are excluded)
- `/flow <name> <input>` — executes the named flow with the given initial task description

### Command priority

Registered chat commands always take precedence over flow names. If a flow has the same name as a built-in command (e.g., `help`), the built-in command is executed. This prevents naming conflicts.

### Command picker integration

Flows appear in the inline command picker (triggered by typing `/`) with a `(flow)` label in the description. Flows with `hide.command: true` are excluded from the picker:

```
Commands
  /dev-workflow    Full development cycle (flow)
  /scan-flow       Security scan workflow (flow)
  /help            Show the list of available chat commands
```

Use ↑/↓ to navigate and Tab to insert the selected command.

## Architecture

### Package Structure

| Package | Responsibility |
|---|---|
| `internal/flow/` | Core types, store, engine, validation, context management, name normalization |
| `internal/tools/flow/` | `task_state`, `task_create`, `task_results`, and `flow_<name>` tool implementations |
| `internal/plugins/flow/` | Plugin that registers flow management tools and dynamically generated flow tools |
| `internal/plugins/chatcmd/flow/` | Plugin that registers the `/flow` chat command |
| `internal/cmd/flow_adapter.go` | Adapter bridging flow engine with the agent system |
| `internal/plugin/flow.go` | `FlowStore` interface and `FlowInfo` type |

### Flow Package Files

| File | Responsibility |
|---|---|
| `types.go` | `Flow`, `Transition`, `Task`, `ContextEntry` types |
| `errors.go` | Error definitions (`ErrFlowNotFound`, `ErrTaskStuck`, etc.) |
| `store.go` | Flow loading from YAML, listing, execution |
| `engine.go` | Execution engine, transition matching, stuck detection |
| `checkpoint.go` | `Checkpoint` and `TaskState` types, JSON serialization/deserialization, checkpoint save logic |
| `validate.go` | Flow validation (required fields, initial transition) |
| `context.go` | Context injection for `task_state` tool access |
| `agent_adapter.go` | `AgentAdapter` and `Agent` interfaces |

### Initialization

Flow storage is initialized in `internal/cmd/cmd.go`:

```go
flowStore := flow.NewStore(currentPrinter, newAgentStoreAdapter(agentStore, state))
flowDir := filepath.Join(root.ConfigDir, "flow")
flowStore.Load(flowDir, "")
state.FlowStore = flowStore
```

### Agent Adapter

The `agentStoreAdapter` (in `internal/cmd/flow_adapter.go`) bridges the flow engine with the chat agent system:
- Implements `flow.AgentAdapter` interface
- Retrieves agent definitions from `chat.Store`
- Creates new agent instances via `chat.New()`
- Wraps agents to implement `flow.Agent` interface

### Plugin Interface

The `plugin.FlowStore` interface (in `internal/plugin/flow.go`) provides:

```go
type FlowStore interface {
    List() []FlowInfo                    // Returns enabled flows
    Exec(ctx context.Context, flowName string, input string) error  // Executes a flow
}
```

The `FlowStore` is accessible via `plugin.State.FlowStore`.

## Validation

Flow validation (`validate.go`) checks:

1. Flow name is not empty
2. At least one transition exists
3. Each transition has non-empty `task_type`, `state`, `agent`, and `prompt`
4. At least one transition matches the initial state: `task_type = flow.Name` and `state = "new"`
5. Checkpoint configuration is valid: `checkpoint.task >= 0` and `checkpoint.time >= 0`

Invalid flows are logged and skipped during loading.

## Error Handling

| Error | Description |
|---|---|
| `ErrFlowNotFound` | Flow with the given name does not exist |
| `ErrFlowDisabled` | The requested flow is disabled |
| `ErrFlowEmptyName` | Flow definition has no name |
| `ErrFlowNoTransitions` | Flow has no transitions defined |
| `ErrTaskStuck` | Task exceeded its transition limit |
| `ErrNoActiveFlow` | `task_state` called outside a flow execution |
| `ErrNoInitialTransition` | No transition found for initial state |
| `ErrApprovalRejected` | Human-in-the-loop approval was rejected by the user |

## Comparison: Manager vs Flow Table

| Aspect | Manager | Flow Table |
|---|---|---|
| Orchestration | LLM decides what to do next | Flow predefined in YAML |
| Context passing | Through manager (token cost) | Direct via task context |
| Tokens on orchestration | High | Zero |
| Predictability | Unpredictable | Repeatable |
| Version control | Not possible | YAML in git |
| Infinite loop protection | Weak (LLM can loop) | Strong (transition limits) |
| Execution model | Sequential with LLM routing | Sequential with engine routing |

## Manager Role

Manager is NOT removed — it remains for **ad-hoc tasks** where flow is unknown:
- "Do something with this code" — manager decides dynamically
- Non-standard tasks requiring dynamic decomposition

But for repeatable workflows (refactoring, features, fixes) — use declarative flow table.

## Flow Composition

A single flow can orchestrate hierarchical workflows by combining multiple task types with priority ordering. This pattern is useful for breaking down complex tasks into manageable sub-tasks that share one transition table.

### Example: Epic → Feature Decomposition

The `go-dev-epic` flow (`.go-magnetar/flows/go-dev-epic.yml`) decomposes large epics into individual features. Exploration happens **once at the epic level**; feature sub-tasks are created directly in state `"explored"` with self-contained descriptions, and the `go-dev-feature` pipeline is **inlined** under the `epic-feature` task type (no per-feature exploration step, no `flow_go_dev_feature` invocation):

```yaml
name: go-dev-epic
description: "Epic development workflow: explore → decompose into features → implement/review/document each feature (no per-feature exploration)"
disable: false

task_types:
  - go-dev-epic      # priority 0: epic-level tasks
  - epic-feature     # priority 1: feature sub-tasks

transitions:
  # ============================================================
  # Epic-level stages (task_type: go-dev-epic)
  # ============================================================

  # Stage 1: Epic exploration
  - task_type: "go-dev-epic"
    state: "new"
    agent: explorer
    human_check: true
    reject_state: "new"
    prompt: |
      Explore the epic and gather all necessary information.

      Epic: {{task.description}}

      Steps:
      1. Find all relevant files, interfaces, and patterns.
      2. Identify the overall scope of the epic, where changes are needed,
         and how the work can be split into independent features.
      3. Summarize your findings in your text response — it is automatically
         saved to the task context and will be used in the decomposition step.
         Include ALL relevant file paths, interfaces, conventions, and edge cases.
      4. Your LAST action MUST be the tool call: task_state(state="explored").

      CRITICAL RULES:
      - task_create and task_state are flow-engine tools and ARE permitted;
        the read-only restriction applies to files and shell commands only.
      - A text-only response does NOT advance the workflow. You MUST end with
        task_state(state="explored").

  # Stage 2: Decomposition into feature sub-tasks
  - task_type: "go-dev-epic"
    state: "explored"
    agent: explorer
    human_check: true
    reject_state: "decomposition_rejected"
    prompt: |
      Decompose the epic into independent feature sub-tasks.

      Epic: {{task.description}}

      Exploration findings: {{task.context}}

      Steps:
      1. Plan the features from the exploration findings above.
      2. For EACH feature, call task_create with EXACTLY these parameters:
         task_create(task_type="epic-feature", state="explored", description="<self-contained feature spec>").
      3. In your text response, list the description of EVERY sub-task you
         created in this step (this list is your record for future retries).
      4. ONLY AFTER every task_create call has succeeded, your LAST action
         MUST be the tool call: task_state(state="decomposed").

      CRITICAL RULES:
      - state="explored" is MANDATORY in every task_create call. Any other
        value (or omitting it) permanently breaks the sub-task — it will
        never be implemented.
      - Sub-tasks start with an EMPTY context. The description is the ONLY
        information the implementer receives. Embed ALL relevant file paths,
        interfaces, conventions, edge cases, and acceptance criteria in EACH
        description. Features must be independent of each other.
      - Do NOT call task_state before ALL sub-tasks are created.
      - Sub-tasks persist even if the human rejects the decomposition (they
        cannot be deleted). There is no task-listing tool: your own previous
        text responses in the context above are the record of what was already
        created. Check them BEFORE creating anything; NEVER create duplicates
        of sub-tasks that already exist from a previous attempt.
      - task_create and task_state are flow-engine tools and ARE permitted;
        the read-only restriction applies to files and shell commands only.
      - A text-only response does NOT advance the workflow. You MUST end with
        task_state(state="decomposed").

  # Stage 2a: Decomposition rejected — adjust the plan based on human feedback
  - task_type: "go-dev-epic"
    state: "decomposition_rejected"
    agent: explorer
    prompt: |
      The user rejected the proposed decomposition.

      Epic: {{task.description}}

      User feedback and your previous responses: {{task.context}}

      In THIS step do NOT call task_create. Task creation happens in the next
      step, where you must create ONLY the missing features, never duplicates.

      Steps:
      1. Read the rejection feedback and your previous responses in the context.
         Sub-tasks you already created still exist and CANNOT be deleted —
         the flow engine has no task-delete tool, and they will be executed.
      2. Output a revised plan in your text response listing:
         (a) already-created sub-tasks to keep (they cannot be deleted);
         (b) features still missing or needing adjustment.
      3. Your LAST action MUST be the tool call: task_state(state="explored").

      CRITICAL RULES:
      - Do NOT call task_create in this step.
      - A text-only response does NOT advance the workflow. You MUST end with
        task_state(state="explored").

  # Stage 3: All feature sub-tasks created — complete the epic task
  - task_type: "go-dev-epic"
    state: "decomposed"
    agent: explorer
    prompt: |
      All feature sub-tasks have been created.
      Do NOT create any new tasks and do NOT explore files.
      Your LAST action MUST be the tool call: task_state(state="completed").
      A text-only response does NOT advance the workflow.

  # ============================================================
  # Feature sub-task stages (task_type: epic-feature)
  # Mirrors go-dev-feature pipeline starting at "explored":
  # exploration findings are embedded in the task description.
  # ============================================================

  # Step 2: Implementation (exploration already done at epic level)
  - task_type: "epic-feature"
    state: "explored"
    agent: gocoder
    max_transitions: 6
    prompt: |
      Implement the feature based on the exploration findings embedded in the task description.
      There is no separate exploration step — the description contains all analysis
      (file paths, interfaces, patterns, conventions, edge cases, test requirements).

      Task: {{task.description}}

      Context: {{task.context}}

      Steps:
      1. Read the relevant files listed in the description.
      2. Implement the feature following existing project patterns.
      3. Write tests. Run tests and linters; fix any failures.
      4. Your text response is automatically saved and is the reviewer's record
         of your changes. List every modified file and the test/lint results.
      5. Your LAST action MUST be the tool call: task_state(state="implemented").

      CRITICAL RULES:
      - A text-only response does NOT advance the workflow. You MUST end with
        task_state(state="implemented").

  # Step 3: Initial review
  - task_type: "epic-feature"
    state: "implemented"
    agent: review
    max_transitions: 6
    prompt: |
      Conduct code review of the implementation.

      Task (requirements and acceptance criteria): {{task.description}}

      Context: {{task.context}}

      Steps:
      1. Check correctness, security, concurrency, and compliance with project style.
      2. Verify the implementation satisfies the requirements and acceptance
         criteria in the task description, and that required tests exist.
      3. Write your review as your text response: document every issue or concern
         (it becomes part of the context for subsequent steps).
      4. Decide the outcome:
         - Any correctness/security/concurrency bug or missing required tests
           → "needs_work".
         - Style-only or minor concerns → "reviewed" (list them as notes in your
           review, do NOT block on them).
      5. Your LAST action MUST be the tool call task_state with exactly one of
         the states below.

      Available states you can set:
      - "reviewed" — if the code passes review with no blocking issues.
      - "needs_work" — if code issues are found that gocoder must fix.

      CRITICAL RULES:
      - Use ONLY these exact state strings, copied verbatim. Any other value
        silently terminates this task.
      - After writing your review, you MUST call task_state with exactly one of
        the states above — a text-only review does NOT advance the workflow.

  # Step 3a: Rework loop — gocoder fixes code issues found by initial review
  - task_type: "epic-feature"
    state: "needs_work"
    agent: gocoder
    max_transitions: 5
    prompt: |
      Fix the issues found during review.

      Task: {{task.description}}

      Review feedback: {{task.context}}

      Steps:
      1. Address all issues mentioned in the review feedback.
      2. Follow existing project patterns. Ensure tests pass.
      3. Summarize the fixes in your text response (it is automatically saved
         for the re-review).
      4. Your LAST action MUST be the tool call: task_state(state="implemented").

      CRITICAL RULES:
      - A text-only response does NOT advance the workflow. You MUST end with
        task_state(state="implemented") for re-review.

  # Step 4: Documentation
  - task_type: "epic-feature"
    state: "reviewed"
    agent: docs-writer
    prompt: |
      Update documentation for the implemented changes.

      Task: {{task.description}}

      Context: {{task.context}}

      Steps:
      1. Update README, docs/, or other relevant files to reflect the changes.
      2. If no documentation changes are needed, say so in your text response
         and still call task_state(state="documented"). Do NOT invent changes.
      3. Your LAST action MUST be the tool call: task_state(state="documented").

      CRITICAL RULES:
      - A text-only response does NOT advance the workflow. You MUST end with
        task_state(state="documented").

  # Step 5: Final review
  # Note: reject_state "explored" sends the task straight back to gocoder
  # for re-implementation with human feedback in context (no explorer step).
  - task_type: "epic-feature"
    state: "documented"
    agent: review
    max_transitions: 4
    human_check: true
    reject_state: "explored"
    prompt: |
      Conduct final review of all changes (code + documentation).

      Task (requirements and acceptance criteria): {{task.description}}

      Context: {{task.context}}

      Steps:
      1. Ensure the code and documentation are correct and complete against
         the task requirements and acceptance criteria.
      2. Write your review as your text response: document any remaining concerns.
      3. Decide the outcome:
         - Blocking code issues (correctness/security bugs, missing required
           tests) → "needs_code_fix".
         - Blocking documentation issues (inaccurate or missing required docs)
           → "needs_doc_review".
         - If BOTH code and documentation issues exist, choose "needs_code_fix".
         - Nitpicks do NOT block: if only minor concerns remain → "completed"
           (list them as notes).
      4. Your LAST action MUST be the tool call task_state with exactly one of
         the states below.

      Available states you can set:
      - "completed" — if everything (code and documentation) passes review.
      - "needs_doc_review" — if documentation issues are found that docs-writer must fix.
      - "needs_code_fix" — if code issues are found that gocoder must fix.

      CRITICAL RULES:
      - Use ONLY these exact state strings, copied verbatim. Any other value
        silently terminates this task.
      - After writing your review, you MUST call task_state — a text-only
        review does NOT advance the workflow.

  # Step 5a: Rework loop — docs-writer fixes documentation issues found by final review
  - task_type: "epic-feature"
    state: "needs_doc_review"
    agent: docs-writer
    max_transitions: 3
    prompt: |
      Fix the documentation issues found during final review.

      Task: {{task.description}}

      Review feedback: {{task.context}}

      Steps:
      1. Address all documentation issues mentioned in the review feedback.
      2. Ensure accuracy, completeness, and consistency with project style.
      3. Your LAST action MUST be the tool call: task_state(state="documented").

      CRITICAL RULES:
      - A text-only response does NOT advance the workflow. You MUST end with
        task_state(state="documented") for re-review.

  # Step 5b: Rework loop — gocoder fixes code issues found by final review
  - task_type: "epic-feature"
    state: "needs_code_fix"
    agent: gocoder
    max_transitions: 3
    prompt: |
      Fix the code issues found during final review.

      Task: {{task.description}}

      Review feedback: {{task.context}}

      Steps:
      1. Address all code issues mentioned in the review feedback.
      2. Follow existing project patterns. Ensure tests pass.
      3. Your LAST action MUST be the tool call: task_state(state="documented").

      CRITICAL RULES:
      - A text-only response does NOT advance the workflow. You MUST end with
        task_state(state="documented") so documentation can be updated if needed.

# Optional: transition limit per rule (protection against loops)
max_transitions_per_rule: 3
```

### How Flow Composition Works

1. **Epic-level analysis**: The explorer agent explores the epic once; findings are saved to the epic task's context via its text response
2. **Parent flow creates sub-tasks**: The explorer uses `task_create` to spawn `epic-feature` tasks directly in state `"explored"`. Since `task_create` has no `context` parameter and sub-tasks start with an empty context, all exploration findings must be embedded in each sub-task's **description**
3. **Inlined feature pipeline**: `epic-feature` transitions mirror the `go-dev-feature` pipeline starting at `"explored"` — implement → review → document → final review — with rework loops (`needs_work`, `needs_doc_review`, `needs_code_fix`)
4. **Priority ordering**: `task_types` ensures epic-level tasks (priority 0) complete before feature tasks (priority 1) execute
5. **Human approval gates**: Epic exploration and decomposition require human approval with graceful rejection handling; the feature-level final review also has `human_check` with `reject_state: "explored"` (straight back to gocoder, no explorer step)

### Key Design Patterns

**Task type priority**: Define execution order with `task_types`:
```yaml
task_types:
  - go-dev-epic      # Priority 0: executes first
  - epic-feature     # Priority 1: executes after epic tasks complete
```

**Skip redundant exploration via initial state**: Create sub-tasks in a non-initial state when the analysis is already done upstream:
```yaml
prompt: |
  For EACH feature, call task_create with EXACTLY these parameters:
  task_create(task_type="epic-feature", state="explored", description="<self-contained feature spec>").
```

**Description as data carrier**: Sub-tasks start with an empty context (`task_create` has no `context` parameter), so the description is the only channel for passing epic-level analysis to the implementer.

**Graceful rejection**: Use `reject_state` to handle human feedback:
```yaml
- task_type: "go-dev-epic"
  state: "explored"
  agent: explorer
  human_check: true
  reject_state: "decomposition_rejected"  # Branch to rejection handler
```

Sub-tasks created before a rejection persist (there is no task-delete tool), so the rejection handler instructs the explorer to reconcile the revised plan with existing sub-tasks — creating only missing or genuinely new features, never duplicates. The rejection step itself is forbidden from calling `task_create`; creation happens only in the retried decomposition step.

**Prompt hardening for weak models**: All transition prompts in `go-dev-epic` use numbered Steps ending with a mandatory literal tool call (e.g., `task_state(state="explored")`) plus a CRITICAL RULES block, because a text-only response does not advance the workflow. Review prompts list the exact allowed state strings and warn that any other value silently auto-completes the task (`internal/flow/engine.go:84-87` — a state with no matching transition is marked `"completed"`), and give explicit decision rules with tie-breakers (blocking bugs → rework, nitpicks → pass, code issues take priority over doc issues). The task description is the sole requirements carrier and is passed to every implement/review/docs step; the docs step has an explicit no-op path (state `"documented"` even when no doc changes are needed).

### Execution Flow

```
1. User invokes: /go-dev-epic Implement user authentication system

2. Epic exploration (priority 0):
   - Explorer agent analyzes the epic scope
   - Human reviews and approves exploration

3. Epic decomposition (priority 0):
   - Explorer agent breaks down into features
   - Creates epic-feature tasks via task_create with state "explored"
     and self-contained descriptions embedding all exploration findings
   - Human reviews and approves decomposition
     (rejection → decomposition_rejected → adjusted plan → retry)
   - Epic task marked as "decomposed", then "completed"

4. Feature execution (priority 1):
   - Each epic-feature task starts at "explored" (no exploration step)
   - Inlined pipeline: gocoder implements → review → docs-writer documents
     → final review (human_check) → completed
   - Rework loops: needs_work → gocoder; needs_doc_review → docs-writer;
     needs_code_fix → gocoder
   - Features execute sequentially in alphabetical order by task ID
```

### Benefits of Flow Composition

- **Single exploration**: Analysis is done once at the epic level and reused by all features
- **Hierarchical decomposition**: Break complex tasks into manageable sub-tasks
- **Deterministic execution**: Priority system ensures correct ordering
- **Human oversight**: Approval gates at critical decision points
- **Self-contained sub-tasks**: Each feature description carries everything the implementer needs

### Alternative: Invoking Child Flows via Tools

Invoking another flow via its `flow_<name>` tool remains a valid composition pattern — a transition prompt can instruct the agent to call, for example, `flow_go_dev_feature`. Two caveats apply:

- The calling agent must have the flow tool (e.g., `flow_go_dev_feature`) enabled in its frontmatter
- The child flow always starts its task at state `"new"`, so per-feature exploration would run again

The implemented `go-dev-epic` avoids both issues by inlining the feature pipeline under `epic-feature` and creating sub-tasks directly in state `"explored"`.

### Flow Visibility

`go-dev-epic` has no `hide` section, so it is registered as the `flow_go_dev_epic` tool and listed in `/flow`. If a flow is only used internally and should not be invoked directly, set `hide.tool: true` to exclude it from the tool registry. Flows invoked as tools by other flows must remain visible (`hide.tool: false`, the default).
