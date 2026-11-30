package main

import (
	"runtime/debug"

	"github.com/gorazana/core/internal/corecompat"
)

// A development build can report a local +dirty version that no Go proxy
// can provide. Only pass a published build identity to the installer.
func buildVersion(info *debug.BuildInfo) string {
	return corecompat.PublishedBuildVersion(info)
}
