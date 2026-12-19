package flow

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizeFlowName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "no hyphens",
			input: "scan",
			want:  "scan",
		},
		{
			name:  "single hyphen",
			input: "code-review",
			want:  "code_review",
		},
		{
			name:  "multiple hyphens",
			input: "my-complex-flow-name",
			want:  "my_complex_flow_name",
		},
		{
			name:  "empty string",
			input: "",
			want:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			result := NormalizeFlowName(tt.input)
			assert.Equal(t, tt.want, result)
		})
	}
}
