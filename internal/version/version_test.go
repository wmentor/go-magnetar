package version

import (
	"runtime/debug"
	"testing"
)

func TestGetVersion(t *testing.T) {
	t.Parallel()

	version := GetVersion()
	if version == "" || version == "(devel)" {
		t.Errorf("GetVersion() = %q, want non-empty version without (devel) placeholder", version)
	}
}

func TestResolveVersion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		info *debug.BuildInfo
		ok   bool
		want string
	}{
		{
			name: "build info unavailable",
			info: nil,
			ok:   false,
			want: "devel",
		},
		{
			name: "nil build info with ok true",
			info: nil,
			ok:   true,
			want: "devel",
		},
		{
			name: "empty main version",
			info: &debug.BuildInfo{},
			ok:   true,
			want: "devel",
		},
		{
			name: "devel placeholder",
			info: &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}},
			ok:   true,
			want: "devel",
		},
		{
			name: "tagged release version",
			info: &debug.BuildInfo{Main: debug.Module{Version: "v1.2.3"}},
			ok:   true,
			want: "v1.2.3",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := resolveVersion(tt.info, tt.ok); got != tt.want {
				t.Errorf("resolveVersion() = %q, want %q", got, tt.want)
			}
		})
	}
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
