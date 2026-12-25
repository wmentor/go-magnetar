package version

import (
	"regexp"
	"runtime/debug"
)

var reStable = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

// GetVersion returns the application version from build info.
// Returns "devel" if build info is not available or contains no release version.
func GetVersion() string {
	info, ok := debug.ReadBuildInfo()
	return resolveVersion(info, ok)
}

func resolveVersion(info *debug.BuildInfo, ok bool) string {
	if !ok || info == nil || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return "devel"
	}
	return info.Main.Version
}

// IsStable checks if the version is a stable release.
// Stable versions match the pattern vMAJOR.MINOR.PATCH (e.g., v1.2.3).
func IsStable(version string) bool {
	return reStable.MatchString(version)
}
