package corecompat

import (
	"runtime/debug"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func TestPublishedAndCheckoutBuildIdentities(t *testing.T) {
	for _, version := range []string{"v0.6.0", "v0.6.1-0.20261130180323-e90f474d5349"} {
		info := &debug.BuildInfo{Main: debug.Module{Path: manifest.CorePackage, Version: version}}
		if got := PublishedBuildVersion(info); got != version {
			t.Fatalf("downloaded module version = %q, want %q", got, version)
		}
		info.Settings = []debug.BuildSetting{{Key: "vcs.revision", Value: "e90f474d5349"}}
		if got := PublishedBuildVersion(info); got != "" {
			t.Fatalf("checkout VCS identity %q treated as a published module", got)
		}
	}
}
