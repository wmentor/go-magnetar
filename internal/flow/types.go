package flow

import "time"

// Flow represents a flow definition loaded from YAML.
// The initial task created when executing a flow has its Type set to the flow's Name.
// Therefore, the first transition should have task_type matching the flow name and state "new".
type Flow struct {
	Name                  string           `yaml:"name"`
	Description           string           `yaml:"description"`
	Disable               bool             `yaml:"disable"`
	MaxTransitionsPerRule int              `yaml:"max_transitions_per_rule"`
	TaskTypes             []string         `yaml:"task_types"`
	Transitions           []Transition     `yaml:"transitions"`
	Hide                  FlowHide         `yaml:"hide"`
	Checkpoint            CheckpointConfig `yaml:"checkpoint"`
}

// CheckpointConfig defines when the flow engine should persist task state to disk.
// Zero values disable the corresponding trigger.
type CheckpointConfig struct {
	Task int           `yaml:"task" jsonschema_description:"Checkpoint every N completed transitions (0 = disabled)"`
	Time time.Duration `yaml:"time" jsonschema_description:"Checkpoint if this duration passed since last checkpoint (0 = disabled)"`
}

// FlowHide controls visibility of a flow in the tool registry and chat command listing.
type FlowHide struct {
	Command bool `yaml:"command"`
	Tool    bool `yaml:"tool"`
}

// Transition represents a single transition rule within a flow.
type Transition struct {
	TaskType       string `yaml:"task_type"`
	State          string `yaml:"state"`
	Agent          string `yaml:"agent"`
	Prompt         string `yaml:"prompt"`
	MaxTransitions int    `yaml:"max_transitions"`
	HumanCheck     bool   `yaml:"human_check"`
	RejectState    string `yaml:"reject_state"`
	Save           bool   `yaml:"save"`
	SaveIf         string `yaml:"save_if"`
}

// Task represents a running task within a flow execution.
type Task struct {
	ID               string
	Type             string
	State            string
	Description      string
	Context          []ContextEntry
	TransitionCounts map[string]int // key: "task_type:state:agent"
}

// ContextEntry represents a single context entry in a task.
type ContextEntry struct {
	Source string `json:"source"`
	Data   string `json:"data"`
}
