package version

import (
	"regexp"
	"runtime/debug"
)

var reStable = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

// GetVersion returns the application version from build info.
// Returns "devel" if build info is not available.
func GetVersion() string {
	version := "devel"
	if info, ok := debug.ReadBuildInfo(); ok {
		version = info.Main.Version
	}
	return version
}

// IsStable checks if the version is a stable release.
// Stable versions match the pattern vMAJOR.MINOR.PATCH (e.g., v1.2.3).
func IsStable(version string) bool {
	return reStable.MatchString(version)
}
