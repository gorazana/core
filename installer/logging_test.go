package installer

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstalledLoggingExclusionsTestSupportsRenamedApp(t *testing.T) {
	coreRoot, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(t.TempDir(), "myapp")
	if err := os.MkdirAll(app, 0o755); err != nil {
		t.Fatal(err)
	}
	goMod := fmt.Sprintf("module myapp\n\ngo 1.26.11\n\nrequire (\n\tgithub.com/goravel/framework v1.18.0\n\tgithub.com/gorazana/core v0.0.0\n)\n\nreplace github.com/gorazana/core => %q\n", filepath.ToSlash(coreRoot))
	if err := os.WriteFile(filepath.Join(app, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Install(Options{Dir: app, Out: &bytes.Buffer{}, SkipGoTidy: true}); err != nil {
		t.Fatal(err)
	}
	run := func() ([]byte, error) {
		t.Helper()
		// Run the emitted test itself without booting application config.
		cmd := exec.Command("go", "test", "-count=1", "logging_test.go")
		cmd.Dir = filepath.Join(app, "config")
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local")
		return cmd.CombinedOutput()
	}
	if output, err := run(); err != nil {
		t.Fatalf("installed logging test for myapp failed: %v\n%s", err, output)
	}

	// A passing generated test must still reject a key removed from its package.
	logging := filepath.Join(app, "config", "logging.go")
	source, err := os.ReadFile(logging)
	if err != nil {
		t.Fatal(err)
	}
	const existing = "github.com/gorazana/core/http.formKey"
	const missing = "github.com/gorazana/core/http.missingLogContextKey"
	if !bytes.Contains(source, []byte(existing)) {
		t.Fatal("fixture has no HTTP logging context exclusion to invalidate")
	}
	source = bytes.ReplaceAll(source, []byte(existing), []byte(missing))
	if err := os.WriteFile(logging, source, 0o644); err != nil {
		t.Fatal(err)
	}
	if output, err := run(); err == nil || !strings.Contains(string(output), "missingLogContextKey") {
		t.Fatalf("installed logging test accepted a missing context key: %v\n%s", err, output)
	}
}
