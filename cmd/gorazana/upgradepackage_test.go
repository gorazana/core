package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorazana/core/internal/clioutput"
)

func TestRewriteCoreImportsPreservesOtherSource(t *testing.T) {
	input := "package p\nimport (\n c \"github.com/gorazana/core/module\" // github.com/gorazana/core/comment\n _ \"github.com/gorazana/core/v3/contracts\"\n _ \"github.com/gorazana/core-extra/contracts\"\n)\nconst literal=\"github.com/gorazana/core/module\"\n"
	got, err := rewriteCoreImports("p.go", []byte(input), "github.com/gorazana/core", "github.com/gorazana/core/v2")
	if err != nil || string(got) != strings.Replace(input, "core/module", "core/v2/module", 1) {
		t.Fatalf("unexpected source or error %s %v", got, err)
	}
}

func TestGeneratedPackageMigratesToSimulatedMajor(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "inventory")
	if err := newPackage([]string{"inventory", "--installation", "--dir", dir}); err != nil {
		t.Fatal(err)
	}
	// Both core APIs resolve locally. The v2 fixture forwards its API to the
	// checkout so an unimplemented symbol or incorrect import fails a real build.
	cmd := exec.Command("go", "mod", "edit", "-replace=github.com/gorazana/core="+root, "-replace=github.com/gorazana/core/v2="+filepath.Join(root, "testing", "fixtures", "core-v2"))
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("prepare fixture: %v: %s", err, out)
	}
	if err := migratePackage(dir, "v2", ""); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{"module.json": `"core": "^2.0.0"`, "go.mod": "github.com/gorazana/core/v2 v2.0.0", "_testbench/feature/items_test.go": "github.com/gorazana/core/v2/facades"} {
		raw, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil || !bytes.Contains(raw, []byte(want)) {
			t.Fatalf("%s lacks %q: %v", path, want, err)
		}
	}
}

func TestUpgradePackageVerificationOutput(t *testing.T) {
	upgradePackageVerificationTool(t)
	for _, verbose := range []int{0, 1} {
		for _, fail := range []bool{false, true} {
			t.Run(fmt.Sprintf("verbose=%d/fail=%t", verbose, fail), func(t *testing.T) {
				mode := "success"
				if fail {
					mode = "fail"
				}
				t.Setenv("GORAZANA_UPGRADE_TOOL_MODE", mode)
				dir := upgradePackageVerificationFixture(t)
				var out, diagnostics bytes.Buffer
				clioutput.Configure(&clioutput.Settings{Out: &out, Err: &diagnostics, NoColor: true, Verbosity: verbose})
				defer clioutput.Configure(nil)
				err := migratePackage(dir, "v2", "")
				if (err != nil) != fail {
					t.Fatalf("verification result: %v", err)
				}
				if verbose == 0 && (out.Len() != 0 || diagnostics.Len() != 0) {
					t.Fatalf("normal verification leaked child output: %q %q", &out, &diagnostics)
				}
				for _, stage := range []string{"build", "vet", "test"} {
					if verbose > 0 && (!strings.Contains(out.String(), stage+" stdout") || !strings.Contains(diagnostics.String(), stage+" stderr")) {
						t.Fatalf("verbose verification lost %s output: %q %q", stage, &out, &diagnostics)
					}
					if fail && !strings.Contains(err.Error(), "go "+stage+":") {
						t.Fatalf("failure did not identify %s: %v", stage, err)
					}
				}
				message := ""
				if err != nil {
					message = err.Error()
				}
				if fail && !strings.Contains(message+diagnostics.String(), "undefined: BrokenAPI") {
					t.Fatalf("verification discarded the compiler diagnostic: %v; stderr=%q", err, &diagnostics)
				}
				if strings.ContainsAny(out.String()+diagnostics.String()+message, "\x1b\x07") {
					t.Fatal("plain verification output contains terminal controls")
				}
			})
		}
	}
}

func TestUpgradePackageCancellationStopsRemainingVerification(t *testing.T) {
	upgradePackageVerificationTool(t)
	t.Setenv("GORAZANA_UPGRADE_TOOL_MODE", "block")
	dir := upgradePackageVerificationFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var out, diagnostics bytes.Buffer
	clioutput.Configure(&clioutput.Settings{Context: ctx, Out: &out, Err: &diagnostics, NoColor: true})
	defer clioutput.Configure(nil)
	done := make(chan error, 1)
	go func() { done <- migratePackage(dir, "v2", "") }()
	// Let an unmanaged fixture exit on failure too, so a red regression does
	// not leave a child running or race the test's temporary-directory cleanup.
	finished := false
	defer func() {
		cancel()
		if !finished {
			_ = os.WriteFile(filepath.Join(dir, "release"), nil, 0600)
			select {
			case <-done:
			case <-time.After(20 * time.Second):
				t.Error("verification fixture did not exit during cleanup")
			}
		}
	}()
	deadline := time.After(10 * time.Second)
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		if _, err := os.Stat(filepath.Join(dir, "build.started")); err == nil {
			break
		}
		select {
		case err := <-done:
			finished = true
			t.Fatalf("verification exited before its child started: %v", err)
		case <-deadline:
			t.Fatal("verification child did not start")
		case <-ticker.C:
		}
	}
	cancel()
	select {
	case err := <-done:
		finished = true
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("verification lost the cancellation cause: %v", err)
		}
		if strings.Contains(err.Error(), "go vet:") || strings.Contains(err.Error(), "go test:") {
			t.Fatalf("cancellation continued to another verification stage: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancellation did not stop the active verification child")
	}
	for _, stage := range []string{"vet", "test"} {
		if _, err := os.Stat(filepath.Join(dir, stage+".started")); !os.IsNotExist(err) {
			t.Fatalf("%s started after cancellation: %v", stage, err)
		}
	}
}

func upgradePackageVerificationFixture(t *testing.T) string {
	t.Helper()
	// Historical release tests must not change when new-package starts emitting
	// the current schema. The live generator still has its own real major proof.
	dir := t.TempDir()
	raw, err := os.ReadFile("testdata/upgrades/schema1/module.json")
	if err != nil {
		t.Fatal(err)
	}
	writeReleaseTestFile(t, filepath.Join(dir, "module.json"), string(raw))
	writeReleaseTestFile(t, filepath.Join(dir, "go.mod"), "module github.com/gorazana/inventory\n\ngo 1.26.11\n\nrequire github.com/gorazana/core v0.6.0\n")
	writeReleaseTestFile(t, filepath.Join(dir, "module.go"), "package inventory\n")
	return dir
}

func upgradePackageVerificationTool(t *testing.T) {
	t.Helper()
	realGo, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GORAZANA_UPGRADE_REAL_GO", realGo)
	dir := t.TempDir()
	source := `package main
import ("fmt"; "os"; "os/exec"; "strings"; "time")
func main() {
 if len(os.Args) == 3 && os.Args[1] == "env" && os.Args[2] == "GOFLAGS" {
  out, err := exec.Command(os.Getenv("GORAZANA_UPGRADE_REAL_GO"), "env", "GOFLAGS").Output(); if err != nil { panic(err) }; fmt.Print(string(out)); return
 }
 if len(os.Args) != 4 || os.Args[2] != "-mod=mod" || os.Args[3] != "./..." { fmt.Fprintln(os.Stderr, "unexpected verification arguments"); os.Exit(2) }
 stage := os.Args[1]
 if stage != "build" && stage != "vet" && stage != "test" { os.Exit(2) }
 if err := os.WriteFile(stage+".started", nil, 0600); err != nil { panic(err) }
 fmt.Printf("\x1b[36m%s stdout\x1b[0m\n", stage)
 fmt.Fprintf(os.Stderr, "\x1b[31m%s stderr\x1b[0m\n", stage)
 mode := os.Getenv("GORAZANA_UPGRADE_TOOL_MODE")
 if mode == "fail" { fmt.Fprintln(os.Stderr, "fixture.go:1: undefined: BrokenAPI"); os.Exit(2) }
 if mode == "block" && stage == "build" {
  deadline := time.Now().Add(15*time.Second)
  for time.Now().Before(deadline) {
   if _, err := os.Stat("release"); err == nil { return }
   time.Sleep(10*time.Millisecond)
  }
  fmt.Fprintln(os.Stderr, strings.Join(os.Args, " ")+" timed out")
  os.Exit(3)
 }
}
`
	path := filepath.Join(dir, "main.go")
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "build", "-o", filepath.Join(dir, executableName("go")), path)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "GOWORK=off", "GOTOOLCHAIN=local")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile verification tool: %v\n%s", err, output)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
