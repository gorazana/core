package corecompat

import (
	"runtime/debug"
	"strings"

	"golang.org/x/mod/semver"
)

// PublishedBuildVersion returns an identity that Go can resolve from a module
// repository. A source checkout can receive an inferred pseudo-version from
// Go's VCS stamping, even for a shallow PR merge that is never published.
func PublishedBuildVersion(info *debug.BuildInfo) string {
	if info == nil || info.Main.Path != ModulePath || !semver.IsValid(info.Main.Version) || strings.HasSuffix(info.Main.Version, "+dirty") {
		return ""
	}
	for _, setting := range info.Settings {
		if setting.Key == "vcs.revision" {
			return ""
		}
	}
	return info.Main.Version
}
