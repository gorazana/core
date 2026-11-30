package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorazana/core/internal/clioutput"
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

func TestBuildFrontendUsesDeclaredManager(t *testing.T) {
	dir, manager := selectedManagerFixture(t)
	c := console{out: io.Discard, err: os.Stderr}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := c.buildFrontend(ctx, dir); err != nil {
		t.Fatal(err)
	}
	for _, script := range []string{"types", "glyphs", "build"} {
		value, err := os.ReadFile(filepath.Join(dir, script+".ready"))
		if err != nil || !strings.HasPrefix(string(value), manager+"/") {
			t.Fatalf("%s did not use %s: %q, %v", script, manager, value, err)
		}
	}
	checksums, err := os.ReadFile(filepath.Join(dir, "dist", "frontend", "SHA256SUMS"))
	if err != nil || !strings.Contains(string(checksums), fmt.Sprintf("%x  manifest.json\n", sha256.Sum256([]byte("{}")))) {
		t.Fatalf("frontend checksum: %s, %v", checksums, err)
	}
}

func TestBuildFrontendInstallsDeferredDependencies(t *testing.T) {
	dir, manager := selectedManagerFixture(t)
	manifestPath := filepath.Join(dir, "package.json")
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]any
	if err = json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest["scripts"].(map[string]any)["postinstall"] = "node fixture.cjs install"
	raw, err = json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(manifestPath, raw, 0644); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "fixture.cjs")
	raw, err = os.ReadFile(script)
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw, []byte("if(name==='install'){fs.mkdirSync('node_modules',{recursive:true});fs.appendFileSync('install.count','x');}")...)
	if err = os.WriteFile(script, raw, 0644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	lockArgs := []string{"install", "--package-lock-only", "--ignore-scripts", "--no-audit", "--no-fund"}
	if manager == "pnpm" {
		lockArgs = []string{"install", "--lockfile-only", "--ignore-scripts"}
	}
	argv := managerArgv(manager, lockArgs...)
	lock := clioutput.CommandContext(ctx, argv[0], argv[1:]...)
	lock.Dir = dir
	if output, err := lock.CombinedOutput(); err != nil {
		t.Fatalf("prepare dependency-free lockfile: %v\n%s", err, output)
	}
	if err = os.RemoveAll(filepath.Join(dir, "node_modules")); err != nil {
		t.Fatal(err)
	}
	c := console{out: io.Discard, err: os.Stderr}
	for build := 0; build < 2; build++ {
		if err = c.buildFrontend(ctx, dir); err != nil {
			t.Fatal(err)
		}
		installed, err := os.ReadFile(filepath.Join(dir, "install.ready"))
		if err != nil || !strings.HasPrefix(string(installed), manager+"/") {
			t.Fatalf("deferred dependencies were not installed with %s: %q, %v", manager, installed, err)
		}
		count, err := os.ReadFile(filepath.Join(dir, "install.count"))
		if err != nil || string(count) != "x" {
			t.Fatalf("existing dependencies were reinstalled: %q, %v", count, err)
		}
	}
	lockfile := "package-lock.json"
	if manager == "pnpm" {
		lockfile = "pnpm-lock.yaml"
	}
	locked, err := os.ReadFile(filepath.Join(dir, lockfile))
	if err != nil {
		t.Fatal(err)
	}
	dependency := filepath.Join(dir, "fixture-child")
	if err = os.Mkdir(dependency, 0755); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dependency, "package.json"), []byte(`{"name":"fixture-child","version":"1.0.0"}`), 0644); err != nil {
		t.Fatal(err)
	}
	manifest["dependencies"] = map[string]string{"fixture-child": "file:./fixture-child"}
	raw, err = json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(manifestPath, raw, 0644); err != nil {
		t.Fatal(err)
	}
	if err = os.RemoveAll(filepath.Join(dir, "node_modules")); err != nil {
		t.Fatal(err)
	}
	if err = c.buildFrontend(ctx, dir); err == nil {
		t.Fatal("build installed dependencies that were absent from the frozen lockfile")
	}
	after, err := os.ReadFile(filepath.Join(dir, lockfile))
	if err != nil || !bytes.Equal(after, locked) {
		t.Fatalf("build changed a stale lockfile: %v", err)
	}
}

func TestBuildStepQuietSuccessAndFailureDiagnostics(t *testing.T) {
	for _, verbose := range []int{0, 1} {
		for _, fail := range []bool{false, true} {
			t.Run(fmt.Sprintf("verbose=%d/fail=%t", verbose, fail), func(t *testing.T) {
				var out, diagnostics bytes.Buffer
				c := console{out: &out, err: &diagnostics}
				clioutput.Configure(&clioutput.Settings{Out: &out, Err: &diagnostics, Verbosity: verbose, NoColor: true})
				defer clioutput.Configure(nil)
				script := `process.stdout.write("child stdout\n"); process.stderr.write("child stderr\n");`
				if fail {
					script += "process.exitCode=3;"
				}
				err := c.buildStep(context.Background(), t.TempDir(), "Fixture", nil, "node", "-e", script)
				if (err != nil) != fail {
					t.Fatalf("unexpected build status: %v", err)
				}
				if !fail && verbose == 0 && (strings.Contains(out.String(), "child stdout") || strings.Contains(diagnostics.String(), "child stderr")) {
					t.Fatalf("successful build leaked child output: %s %s", &out, &diagnostics)
				}
				if verbose > 0 && (!strings.Contains(out.String(), "child stdout") || !strings.Contains(diagnostics.String(), "child stderr")) {
					t.Fatalf("verbose build did not stream both outputs: %s %s", &out, &diagnostics)
				}
				if fail && verbose == 0 && (!strings.Contains(err.Error(), "child stdout") || !strings.Contains(err.Error(), "child stderr")) {
					t.Fatalf("failed build lost diagnostics: %v", err)
				}
			})
		}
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
