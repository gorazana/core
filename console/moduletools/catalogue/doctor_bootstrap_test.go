package catalogue_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"golang.org/x/mod/modfile"
)

// Compile the actual generated source against this checkout's complete Core
// dependency graph. The application fixture supplies composition and test
// Modules, never a stand-in Core API or a rewritten diagnostics implementation.
func TestGeneratedDatabaseDoctorBootstrap(t *testing.T) {
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the bootstrap acceptance fixture")
	}
	coreRoot := filepath.Clean(filepath.Join(filepath.Dir(source), "..", "..", ".."))
	read := func(name string) []byte {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(coreRoot, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	originalMod, originalSum := read("go.mod"), read("go.sum")
	stub := read("stubs/bootstrap/diagnostics.go.stub")
	parsed, err := modfile.Parse("go.mod", originalMod, nil)
	if err != nil {
		t.Fatal(err)
	}
	coreModule := parsed.Module.Mod.Path
	if err := parsed.AddModuleStmt("example.test/diagnostics-bootstrap"); err != nil {
		t.Fatal(err)
	}
	if err := parsed.AddRequire(coreModule, "v0.0.0"); err != nil {
		t.Fatal(err)
	}
	if err := parsed.AddReplace(coreModule, "", coreRoot, ""); err != nil {
		t.Fatal(err)
	}
	fixtureMod, err := parsed.Format()
	if err != nil {
		t.Fatal(err)
	}
	application := t.TempDir()
	write := func(name string, raw []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(application, name), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", fixtureMod)
	write("go.sum", originalSum)
	write("diagnostics.go", stub)
	fixtures := filepath.Join(filepath.Dir(source), "testdata", "diagnostics-bootstrap")
	entries, err := os.ReadDir(fixtures)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") {
			raw, err := os.ReadFile(filepath.Join(fixtures, entry.Name()))
			if err != nil {
				t.Fatal(err)
			}
			write(entry.Name(), raw)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, "go", "test", "-mod=readonly", "-count=1", "-json", ".")
	command.Dir = application
	command.Env = append(os.Environ(), "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off", "GOSUMDB=off")
	output, runErr := command.CombinedOutput()
	for name, want := range map[string][]byte{"go.mod": fixtureMod, "go.sum": originalSum, "diagnostics.go": stub} {
		got, err := os.ReadFile(filepath.Join(application, name))
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("generated fixture changed %s: %v", name, err)
		}
	}
	if !bytes.Equal(read("go.mod"), originalMod) || !bytes.Equal(read("go.sum"), originalSum) {
		t.Error("bootstrap acceptance changed Core's dependency authority")
	}
	if runErr != nil {
		t.Fatalf("actual generated bootstrap failed against local Core: %v\n%s", runErr, output)
	}
	passed := 0
	for _, line := range bytes.Split(output, []byte{'\n'}) {
		if len(line) == 0 {
			continue
		}
		var event struct{ Action, Test string }
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatalf("invalid nested test event: %v\n%s", err, output)
		}
		if event.Action == "skip" {
			t.Fatalf("generated bootstrap acceptance unexpectedly skipped coverage:\n%s", output)
		}
		if event.Action == "pass" && event.Test != "" {
			passed++
		}
	}
	if passed == 0 {
		t.Fatalf("generated bootstrap fixture ran no acceptance tests:\n%s", output)
	}
	t.Logf("actual generated bootstrap: %d passing test/subtest events, no skips; exact local Core replacement and readonly dependency files", passed)
}
