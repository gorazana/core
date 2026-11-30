package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildOutputOwnershipAndChecksums(t *testing.T) {
	var out bytes.Buffer
	c := console{out: &out}
	dir := t.TempDir()
	build := func(value string) error {
		return c.publishBuild(dir, "server/linux-amd64", func(stage string) error { return os.WriteFile(filepath.Join(stage, "app"), []byte(value), 0755) })
	}
	if err := build("first"); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "dist", "server", "linux-amd64")
	checksum, err := os.ReadFile(filepath.Join(target, "SHA256SUMS"))
	if err != nil || string(checksum) != fmt.Sprintf("%x  app\n", sha256.Sum256([]byte("first"))) {
		t.Fatalf("checksum: %s %v", checksum, err)
	}
	if err = c.publishBuild(dir, "server/linux-amd64", func(string) error { return fmt.Errorf("simulated failure") }); err == nil {
		t.Fatal("expected failure")
	}
	data, err := os.ReadFile(filepath.Join(target, "app"))
	if err != nil || string(data) != "first" {
		t.Fatal("lost previous build")
	}
	if err = build("second"); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(filepath.Join(target, "app"))
	if err != nil || string(data) != "second" {
		t.Fatal("new artifact not published")
	}
	if err = os.Remove(filepath.Join(target, buildMarker)); err != nil {
		t.Fatal(err)
	}
	if err = build("third"); err == nil || !strings.Contains(err.Error(), "unmanaged") {
		t.Fatal("overwrote unmanaged build")
	}
}

func TestBuildNativeArgumentMapping(t *testing.T) {
	for _, goos := range []string{"windows", "darwin", "linux"} {
		for _, mode := range []string{"local", "client", "remote-db", "synced"} {
			if err := validateNativeBuild(goos, mode); err != nil {
				t.Fatal(err)
			}
		}
	}
	if validateNativeBuild("android", "local") == nil || validateNativeBuild("linux", "bad") == nil {
		t.Fatal("accepted invalid native target")
	}
	if !pinnedWails("mod\tgithub.com/wailsapp/wails/v3\tv3.0.0\th1:fixture") || pinnedWails("mod\tgithub.com/wailsapp/wails/v3\tv3.0.0-alpha.1") {
		t.Fatal("incorrect Wails version check")
	}
}

func TestBuildCommandHelp(t *testing.T) {
	for _, args := range [][]string{{"build", "--help"}, {"build", "server", "--help"}, {"build", "frontend", "--help"}, {"build", "native", "--help"}, {"build", "mobile", "--help"}, {"build", "docker", "--help"}} {
		out, err := executeCLI(t, "", false, args...)
		if err != nil || !strings.Contains(out, "Examples") || !strings.Contains(out, "Usage") {
			t.Fatalf("%v: %v %s", args, err, out)
		}
	}
}
