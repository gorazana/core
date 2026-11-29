package main

import (
	"runtime/debug"
	"testing"
)

func TestNewArguments(t *testing.T) {
	for _, args := range [][]string{nil, {"one", "two"}, {"--skip-frontend"}, {"app", "--core"}, {"app", "--core="}, {"app", "--version", "main"}, {"app", "--unknown"}, {"--core", "--skip-frontend", "demo"}} {
		if _, err := parseNew(args); err == nil {
			t.Errorf("accepted %q", args)
		}
	}
	for _, args := range [][]string{{"demo", "--core", "../core", "--skip-frontend"}, {"--core=../core", "--skip-frontend", "demo"}} {
		o, err := parseNew(args)
		if err != nil || o.Dir != "demo" || o.Core != "../core" || !o.SkipFrontend {
			t.Errorf("%q -> %+v, %v", args, o, err)
		}
	}
}

func TestNewBuildVersion(t *testing.T) {
	for version, want := range map[string]string{"(devel)": "", "v0.1.1-0.20260102030405-abcdef012345+dirty": "", "v0.1.1-0.20260102030405-abcdef012345": "v0.1.1-0.20260102030405-abcdef012345", "v0.2.0": "v0.2.0"} {
		info := &debug.BuildInfo{Main: debug.Module{Path: "github.com/gorazana/core", Version: version}}
		if got := buildVersion(info); got != want {
			t.Errorf("build version %q selected %q, want %q", version, got, want)
		}
	}
}
