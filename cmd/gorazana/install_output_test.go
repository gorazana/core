package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCLIInstallPreservesQuietFailureDiagnostics(t *testing.T) {
	// Compile a portable dependency-tool fixture before putting it on PATH.
	// Installation still publishes its real files and invokes its real runner.
	toolDir := t.TempDir()
	source := filepath.Join(toolDir, "failure.go")
	if err := os.WriteFile(source, []byte(`package main
import("fmt";"os")
func main(){fmt.Fprintln(os.Stderr,"\x1b[31mfixture.go:1: undefined: BrokenAPI\x1b[0m");os.Exit(2)}
`), 0600); err != nil {
		t.Fatal(err)
	}
	name := "go"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	build := exec.Command("go", "build", "-o", filepath.Join(toolDir, name), source)
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("compile dependency-tool fixture: %v\n%s", err, output)
	}
	t.Setenv("PATH", toolDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, mode := range []string{"default", "quiet", "verbose", "dry-run"} {
		t.Run(mode, func(t *testing.T) {
			app := t.TempDir()
			if err := os.WriteFile(filepath.Join(app, "go.mod"), []byte("module example.test/install\n\ngo 1.26.11\n\nrequire github.com/goravel/framework v1.18.0\n"), 0644); err != nil {
				t.Fatal(err)
			}
			args := []string{"--no-ansi", "install", "--dir", app}
			switch mode {
			case "quiet":
				args = append(args, "-q")
			case "verbose":
				args = append(args, "-v")
			case "dry-run":
				args = append(args, "--dry-run")
			}
			out, err := executeCLI(t, "", false, args...)
			if mode == "dry-run" {
				if err != nil || !strings.Contains(out, "Dry run: nothing changed.") {
					t.Fatalf("dry-run did not show its plan: %v\n%s", err, out)
				}
				return
			}
			if err == nil {
				t.Fatal("failed dependency installation succeeded")
			}
			if strings.Count(out+err.Error(), "fixture.go:1: undefined: BrokenAPI") != 1 {
				t.Fatalf("dependency diagnostic was lost or repeated: %v\n%s", err, out)
			}
			if strings.ContainsAny(out+err.Error(), "\x1b\x07") {
				t.Fatalf("installation escaped plain output: %q, %q", out, err)
			}
			if mode == "quiet" && out != "" {
				t.Fatalf("quiet install printed progress: %q", out)
			}
			if mode != "verbose" && strings.Contains(out, "BrokenAPI") {
				t.Fatalf("silent dependency output was printed before the error: %q", out)
			}
		})
	}
}
