package main

import (
	"runtime/debug"
	"testing"
)

func TestNewBuildVersion(t *testing.T) {
	for version, want := range map[string]string{"(devel)": "", "v0.1.1-0.20260102030405-abcdef012345+dirty": "", "v0.1.1-0.20260102030405-abcdef012345": "v0.1.1-0.20260102030405-abcdef012345", "v0.2.0": "v0.2.0"} {
		info := &debug.BuildInfo{Main: debug.Module{Path: "github.com/gorazana/core", Version: version}}
		if got := buildVersion(info); got != want {
			t.Errorf("build version %q selected %q, want %q", version, got, want)
		}
	}
}
