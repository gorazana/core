package corecompat

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"
)

func TestPublishedAndCheckoutBuildIdentities(t *testing.T) {
	for _, version := range []string{"v0.6.0", "v0.6.1-0.20261130180323-e90f474d5349"} {
		info := &debug.BuildInfo{Main: debug.Module{Path: ModulePath, Version: version}}
		if got := PublishedBuildVersion(info); got != version {
			t.Fatalf("downloaded module version = %q, want %q", got, version)
		}
		info.Settings = []debug.BuildSetting{{Key: "vcs.revision", Value: "e90f474d5349"}}
		if got := PublishedBuildVersion(info); got != "" {
			t.Fatalf("checkout VCS identity %q treated as a published module", got)
		}
	}
}

func TestLocalCorePublicationSurvivesMVS(t *testing.T) {
	root := t.TempDir()
	mod := "module app\nrequire github.com/gorazana/core v0.4.0\nreplace github.com/gorazana/core => ../candidate\n"
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte(mod), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "modules.lock.json"), []byte(`{"publication":{"version":"v0.6.0"}}`), 0644); err != nil {
		t.Fatal(err)
	}
	got, err := AppVersion(root)
	if err != nil || got != "v0.6.0" {
		t.Fatalf("local source identity = %q, %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module app\nrequire github.com/gorazana/core v0.4.0\n"), 0644); err != nil {
		t.Fatal(err)
	}
	got, err = AppVersion(root)
	if err != nil || got != "v0.4.0" {
		t.Fatalf("published dependency identity = %q, %v", got, err)
	}
}
