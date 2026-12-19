package flow

import "strings"

// NormalizeFlowName converts flow name to valid tool name format.
// Replaces hyphens with underscores for OpenAI tool naming compatibility.
func NormalizeFlowName(name string) string {
	return strings.ReplaceAll(name, "-", "_")
}
