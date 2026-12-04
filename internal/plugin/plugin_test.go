package plugin

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestState_Clone(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		init func() *State
	}{
		{
			name: "nil state",
			init: func() *State {
				return nil
			},
		},
		{
			name: "empty state",
			init: func() *State {
				return &State{}
			},
		},
		{
			name: "state with all fields",
			init: func() *State {
				return &State{
					Config:           nil,
					Root:             nil,
					Printer:          nil,
					ReadOnly:         true,
					ModeServer:       true,
					Stream:           true,
					StreamHandler:    nil,
					SkillStore:       nil,
					ResponseStore:    nil,
					ToolStore:        nil,
					AgentStore:       nil,
					RequesterFactory: nil,
					VectorStore:      nil,
					MaskService:      nil,
					WebProcStore:     nil,
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			original := tt.init()
			cloned := original.Clone()

			if original == nil {
				assert.Nil(t, cloned)
				return
			}

			assert.NotNil(t, cloned)
			assert.NotSame(t, original, cloned)

			assert.Equal(t, original.ReadOnly, cloned.ReadOnly)
			assert.Equal(t, original.ModeServer, cloned.ModeServer)
			assert.Equal(t, original.Stream, cloned.Stream)
			assert.Equal(t, original.Config, cloned.Config)
			assert.Equal(t, original.Root, cloned.Root)
			assert.Equal(t, original.Printer, cloned.Printer)
			assert.Equal(t, original.StreamHandler, cloned.StreamHandler)
			assert.Equal(t, original.SkillStore, cloned.SkillStore)
			assert.Equal(t, original.ResponseStore, cloned.ResponseStore)
			assert.Equal(t, original.ToolStore, cloned.ToolStore)
			assert.Equal(t, original.AgentStore, cloned.AgentStore)
			assert.Equal(t, original.RequesterFactory, cloned.RequesterFactory)
			assert.Equal(t, original.VectorStore, cloned.VectorStore)
			assert.Equal(t, original.MaskService, cloned.MaskService)
			assert.Equal(t, original.WebProcStore, cloned.WebProcStore)

			// Verify that modifying cloned state does not affect original
			cloned.ReadOnly = !original.ReadOnly
			cloned.ModeServer = !original.ModeServer
			cloned.Stream = !original.Stream

			assert.NotEqual(t, original.ReadOnly, cloned.ReadOnly)
			assert.NotEqual(t, original.ModeServer, cloned.ModeServer)
			assert.NotEqual(t, original.Stream, cloned.Stream)
		})
	}
}
