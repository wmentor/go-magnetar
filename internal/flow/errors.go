package flow

import "errors"

var (
	// ErrFlowNotFound is returned when a flow with the given name does not exist.
	ErrFlowNotFound = errors.New("flow not found")

	// ErrFlowDisabled is returned when the requested flow is disabled.
	ErrFlowDisabled = errors.New("flow is disabled")

	// ErrFlowEmptyName is returned when a flow definition has no name.
	ErrFlowEmptyName = errors.New("flow name is empty")

	// ErrFlowNoTransitions is returned when a flow has no transitions defined.
	ErrFlowNoTransitions = errors.New("flow has no transitions")

	// ErrTaskStuck is returned when a task exceeds its transition limit.
	ErrTaskStuck = errors.New("task stuck in transition loop")

	// ErrNoActiveFlow is returned when task_state is called outside a flow execution.
	ErrNoActiveFlow = errors.New("no active flow execution")

	// ErrNoInitialTransition is returned when a flow has no transition matching the initial task state.
	ErrNoInitialTransition = errors.New("no transition found for initial state")

	// ErrApprovalRejected is returned when a human-in-the-loop approval is rejected by the user.
	ErrApprovalRejected = errors.New("approval rejected by user")
)
