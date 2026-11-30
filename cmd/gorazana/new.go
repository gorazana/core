package main

import (
	"runtime/debug"
	"strings"
)

// A development build can report a local +dirty version that no Go proxy
// can provide. Only pass a published build identity to the installer.
func buildVersion(info *debug.BuildInfo) string {
	if info == nil || info.Main.Path != "github.com/gorazana/core" || info.Main.Version == "(devel)" || strings.HasSuffix(info.Main.Version, "+dirty") {
		return ""
	}
	return info.Main.Version
}
