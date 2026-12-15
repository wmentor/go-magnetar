# Flow Table: Declarative Task Orchestration

Status: PROPOSAL

## Problem Statement

Current architecture uses `agent_manager` as an orchestrator that passes context through itself on every step:

```
User → manager → explorer → manager → gocoder → manager → review → user
```

**Problems:**
- Manager consumes tokens on context passing between subagents
- Each subagent receives only what manager decides to pass (information loss)
- Manager must fit entire context in its window
- Double work: manager decomposes task, then each subagent does its part

## Solution: Declarative Flow Table

Instead of LLM-based orchestration, use a **state-driven flow** where transitions are defined as a routing table. The engine (not LLM) routes tasks based on `task_type` + `state`.

### Key Principles

1. **Task = state + context** — a living object, not a pipeline step
2. **Agents change state via tools** — not through return values, but through explicit state management
3. **Transitions = rules** — "if task is of this type in this state, route to this agent with this prompt"
4. **Dynamic decomposition** — tasks can spawn subtasks with their own state
5. **Parallel execution** — subtasks created by an agent execute in parallel

## Task Model

```go
type ContextEntry struct {
    Source string // "user", "explorer", "gocoder", "reviewer", etc.
    Data   string // message/result from this source
}

type Task struct {
    ID               string
    Type             string         // "feature", "subtask", etc.
    State            string         // "new", "explored", "implemented", etc.
    Description      string
    Context          []ContextEntry // ordered list of context entries
    ParentID         string         // empty for root tasks
    
    // Transition counter: key = "task_type:state:agent", value = count
    TransitionCounts map[string]int
}
```

**Context structure:**
- Context is an ordered list of entries, not a map
- Each entry has `source` (who created it) and `data` (message/result)
- Preserves history of who did what
- Agents can see context from previous agents

**Context isolation:**
- Each task has its own context
- Subtasks do NOT inherit parent context
- Context is passed explicitly via `create_task` tool

## Flow Definition (YAML)

```yaml
name: dev-workflow
description: "Full development cycle: research → implementation → review"
disable: false  # set to true to disable this flow

# Global limit of transitions per rule
max_transitions_per_rule: 3

transitions:
  - task_type: "feature"
    state: "new"
    agent: explorer
    prompt: |
      Research the task and find:
      - Which files need to be changed
      - What patterns are used in the project
      
      Task: {{task.description}}
      
      Use task_state tool to update state.
    max_transitions: 1  # override global limit for this rule

  - task_type: "feature"
    state: "explored"
    agent: planner
    prompt: |
      Plan implementation based on research:
      
      Context history:
      {{task.context}}
      
      If task is large, decompose it into subtasks via create_task tool.
      Use task_state to update state.

  - task_type: "feature"
    state: "planned"
    agent: gocoder
    prompt: |
      Implement task according to plan:
      
      Context history:
      {{task.context}}
      
      Use task_state to update state.

  - task_type: "feature"
    state: "implemented"
    agent: reviewer
    prompt: |
      Review implementation:
      
      Context history:
      {{task.context}}
      
      Use task_state to set state to "approved" or "needs_fix".

  - task_type: "feature"
    state: "needs_fix"
    agent: gocoder
    prompt: |
      Fix issues:
      
      Context history:
      {{task.context}}
      
      Use task_state to update state.
    max_transitions: 5  # more cycles for fixing

  - task_type: "subtask"
    state: "new"
    agent: gocoder
    prompt: |
      Implement subtask:
      
      Description: {{task.description}}
      Parent task: {{task.parent_id}}
      
      Use task_state to update state.
```

## Flow Loading

Flows are automatically loaded from two locations:

1. **Global flows**: `<config_dir>/flow/*.yml` (typically `~/.go-magnetar/flow/`)
2. **Project flows**: `.go-magnetar/flow/*.yml` (in current directory)

**Priority:** Project flows override global flows with the same name.

**Loading behavior:**
- All `.yml` files in both directories are loaded at startup
- If a flow with the same `name` exists in both locations, the project flow takes precedence
- Flows with `disable: true` are loaded but not available for execution
- Invalid flows are logged and skipped (other flows continue to load)

**Example directory structure:**
```
~/.go-magnetar/flow/
  dev-workflow.yml      # global flow
  code-review.yml       # global flow

.go-magnetar/flow/
  dev-workflow.yml      # project-specific override (takes priority)
  custom-flow.yml       # project-specific flow
```

## Agent Tools

### 1. `task_state` — change current task state

```go
// Set state with context message
task_state.set("explored", "Found 3 files to change: config.go, config_test.go, main.go. Using plugin pattern for tool registration.")

task_state.set("planned", "Plan: 1. Add YAML parser in config package\n2. Add validation\n3. Write tests")

task_state.set("implemented", "Modified config.go to add YAML support, added config_test.go with 5 test cases")

task_state.set("needs_fix", "Issues found: 1. Missing test for edge case\n2. No error handling for invalid YAML")

task_state.set("approved", "All checks passed, implementation is correct")
```

**Context accumulation:**
- Each `task_state.set()` call adds a new `ContextEntry` to the task's context list
- Source is automatically set to the current agent name
- Agents can read previous context entries to understand what was done before

### 2. `create_task` — create subtask (will execute in parallel)

```go
create_task({
    "type": "subtask",
    "description": "Implement YAML parser",
    "initial_context": [
        {"source": "planner", "data": "Parent task requires YAML parser with validation support"}
    ]
})

create_task({
    "type": "subtask",
    "description": "Add validation",
    "initial_context": [
        {"source": "planner", "data": "Validation should check for required fields and data types"}
    ]
})
```

## Engine

### Core Loop

```go
func (e *Engine) Run() error {
    for {
        // Find active task (not done, not aborted, not stuck)
        task := e.findActiveTask()
        if task == nil {
            e.log("All tasks completed")
            return nil
        }

        // Find transition by task_type + state
        transition := e.flow.FindTransition(task.Type, task.State)
        if transition == nil {
            return fmt.Errorf("no transition for %s:%s", task.Type, task.State)
        }

        // Check transition limit
        if e.isStuck(task, transition) {
            if err := e.handleStuck(task, transition); err != nil {
                return err
            }
            continue // move to next task
        }

        // Launch agent
        agent := e.getAgent(transition.Agent)
        if err := agent.Execute(task, transition.Prompt); err != nil {
            return err
        }

        // If agent created subtasks — execute in parallel
        if subtasks := e.getSubtasks(task.ID); len(subtasks) > 0 {
            e.runParallel(subtasks)
            // Parent can be done while subtasks continue
        }
    }
}
```

### Parallel Execution

```go
func (e *Engine) runParallel(tasks []*Task) {
    var wg sync.WaitGroup
    for _, t := range tasks {
        wg.Add(1)
        go func(task *Task) {
            defer wg.Done()
            e.processTask(task)
        }(t)
    }
    wg.Wait()
}
```

### Stuck Handling

When a task exceeds transition limit for a rule:

```go
func (e *Engine) handleStuck(task *Task, transition *Transition) error {
    question := fmt.Sprintf(
        "Task %s (%s) exceeded transition limit for rule %s:%s → %s.\n\n"+
        "Current state: %s\n"+
        "Transition count: %d\n\n"+
        "What to do?",
        task.ID, task.Type, task.Type, task.State, transition.Agent,
        task.State, task.TransitionCounts[transitionKey(task.Type, task.State, transition.Agent)],
    )

    options := []string{
        "retry",        // reset counter and try again
        "skip",         // mark as done and continue
        "change_agent", // choose different agent
        "abort",        // cancel task
    }

    choice := e.askUser(question, options) // use existing ask mechanism

    switch choice {
    case "retry":
        task.TransitionCounts[transitionKey(task.Type, task.State, transition.Agent)] = 0
        return nil
    case "skip":
        task.State = "done"
        return nil
    case "change_agent":
        newAgent := e.askUser("Choose agent:", e.listAgents())
        transition.Agent = newAgent
        task.TransitionCounts[transitionKey(task.Type, task.State, newAgent)] = 0
        return nil
    case "abort":
        task.State = "aborted"
        return nil
    }
}
```

## Execution Example

```
1. Task "feature-1" in state "new"
   → transition: feature + new → explorer
   → explorer researches, calls task_state.set("explored", {...})
   
2. Task "feature-1" in state "explored"
   → transition: feature + explored → planner
   → planner decomposes:
     - create_task("subtask-1", "Implement parser")
     - create_task("subtask-2", "Add validation")
     - task_state.set("planned", {...})
   
3. Task "subtask-1" in state "new" (parallel)
   → transition: subtask + new → gocoder
   → gocoder implements, task_state.set("done")
   
4. Task "subtask-2" in state "new" (parallel)
   → transition: subtask + new → gocoder
   → gocoder implements, task_state.set("done")
   
5. Task "feature-1" in state "planned"
   → transition: feature + planned → gocoder
   → gocoder aggregates subtask results, task_state.set("implemented")
   
6. Task "feature-1" in state "implemented"
   → transition: feature + implemented → reviewer
   → reviewer checks, task_state.set("approved")
   
7. All tasks in state "done" → completion
```

## Transition Limits

**Purpose:** prevent infinite loops like `gocoder → reviewer → gocoder → reviewer → ...`

**Configuration:**
- Global limit: `max_transitions_per_rule: 3` (in flow YAML)
- Per-rule override: `max_transitions: 5` (in specific transition)

**Counter key:** `task_type:state:agent`

**Example:**
```
feature-1: implemented → reviewer (count: 1/3) → needs_fix
feature-1: needs_fix → gocoder (count: 2/3) → implemented
feature-1: implemented → reviewer (count: 2/3) → needs_fix
feature-1: needs_fix → gocoder (count: 3/3) → implemented
feature-1: implemented → reviewer (count: 3/3) → needs_fix
feature-1: needs_fix → gocoder → EXCEEDED LIMIT (4 > 3) → stuck → ask user
```

## Task Lifecycle

**States:**
- `new` — just created
- `explored`, `planned`, `implemented`, etc. — intermediate states (defined by flow)
- `done` — completed successfully
- `aborted` — cancelled by user
- `stuck` — exceeded transition limit, waiting for user decision

**Completion:**
- Engine runs until ALL tasks are in `done`/`aborted`/`stuck` state
- Parent task can be `done` while subtasks continue processing
- Subtasks can create their own subtasks (recursion)

## Implementation Plan

### Stage 1 — Core (current)

1. **Package `internal/flow/`**
   - `flow.go` — YAML parser, Flow/Transition structures
   - `task.go` — Task structure, state management
   - `engine.go` — execution engine, limit checks, parallelism, ask on stuck

2. **Agent tools**
   - `task_state` — change task state and context
   - `create_task` — create subtasks

3. **Command `/flow`**
   - `/flow` — list all available (enabled) flows in a table
   - `/flow <flowName> <initialTaskDescription>` — launch flow with initial task
   
   **Example:**
   ```bash
   > /flow
   Available flows:
   ┌───────────────┬──────────────────────────────────────────┬─────────┐
   │ Name          │ Description                              │ Status  │
   ├───────────────┼──────────────────────────────────────────┼─────────┤
   │ dev-workflow  │ Full development cycle                   │ enabled │
   │ code-review   │ Automated code review process            │ enabled │
   └───────────────┴──────────────────────────────────────────┴─────────┘
   
   > /flow dev-workflow Implement YAML config support
   Starting flow: dev-workflow
   Task: Implement YAML config support
   ...
   ```

4. **Logging**
   - Log task transitions, state changes, parallel execution
   - No UI visualization yet

### Stage 2 — Persistence (future)

- Save flow state to file
- Restore after crash
- Pause/resume capability

## Comparison: Manager vs Flow Table

| Aspect | Manager (current) | Flow Table (proposed) |
|---|---|---|
| Orchestration | LLM decides what to do next | Flow predefined in YAML |
| Context passing | Through manager (token cost) | Direct (no overhead) |
| Tokens on orchestration | High | Zero |
| Predictability | Unpredictable | Repeatable |
| Version control | Not possible | YAML in git |
| Dynamic decomposition | Yes (via LLM) | Yes (via create_task) |
| Parallel execution | No | Yes (subtasks) |
| Infinite loop protection | Weak (LLM can loop) | Strong (transition limits) |

## Manager Role

Manager is NOT removed — it remains for **ad-hoc tasks** where flow is unknown:
- "Do something with this code" — manager decides dynamically
- Non-standard tasks requiring dynamic decomposition

But for 80% of tasks (refactoring, features, fixes) — use declarative flow table.
