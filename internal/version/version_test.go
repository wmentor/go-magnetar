package version

import (
	"testing"
)

func TestGetVersion(t *testing.T) {
	t.Parallel()

	version := GetVersion()
	if version == "" {
		t.Error("GetVersion() returned empty string")
	}
	// In test environment, version should be "devel" or a valid version string
}

func TestIsStable(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		version  string
		expected bool
	}{
		{
			name:     "stable version v1.0.0",
			version:  "v1.0.0",
			expected: true,
		},
		{
			name:     "stable version v2.3.4",
			version:  "v2.3.4",
			expected: true,
		},
		{
			name:     "stable version v10.20.30",
			version:  "v10.20.30",
			expected: true,
		},
		{
			name:     "devel version",
			version:  "devel",
			expected: false,
		},
		{
			name:     "dev version",
			version:  "dev",
			expected: false,
		},
		{
			name:     "version with suffix",
			version:  "v1.0.0-rc1",
			expected: false,
		},
		{
			name:     "version with commit hash",
			version:  "v1.0.0-abc123",
			expected: false,
		},
		{
			name:     "incomplete version",
			version:  "v1.0",
			expected: false,
		},
		{
			name:     "version without v prefix",
			version:  "1.0.0",
			expected: false,
		},
		{
			name:     "empty version",
			version:  "",
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result := IsStable(tt.version)
			if result != tt.expected {
				t.Errorf("IsStable(%q) = %v, want %v", tt.version, result, tt.expected)
			}
		})
	}
}
