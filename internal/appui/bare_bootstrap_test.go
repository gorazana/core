package appui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	core "github.com/gorazana/core"
	"github.com/gorazana/core/internal/appinit"
	"github.com/gorazana/core/internal/corepublication"
	"github.com/gorazana/core/module"
)

func TestGeneratedBareApplicationStartup(t *testing.T) {
	root := bareApplication(t)
	binary := buildBareApplication(t, root)
	for _, bench := range []bool{false, true} {
		t.Run(map[bool]string{false: "fresh", true: "testbench"}[bench], func(t *testing.T) {
			if bench {
				writeHostTestFile(t, root, appinit.TestbenchMarker, []byte(appinit.TestbenchMarkerValue))
			}
			if _, err := runBareApplication(t, root, binary, bench, "key:generate"); err != nil {
				t.Fatalf("generate application key without a kit: %v", err)
			}
			env, err := os.ReadFile(filepath.Join(root, ".env"))
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, line := range strings.Split(string(env), "\n") {
				if key, ok := strings.CutPrefix(line, "APP_KEY="); ok && strings.TrimSpace(key) != "" {
					found = true
				}
			}
			if !found {
				t.Fatal("key generation did not populate the application environment")
			}
			output, err := runBareApplication(t, root, binary, bench, "module:describe", "--json", "--observed")
			if err != nil {
				t.Fatalf("boot the bare application: %v\n%s", err, output)
			}
			var observed []module.Observation
			if err := json.Unmarshal(output, &observed); err != nil || len(observed) != 1 || observed[0].Module != "core" {
				t.Fatalf("bare registry did not finalize: %v\n%s", err, output)
			}
		})
	}

	t.Run("described pages require a kit", func(t *testing.T) {
		addBareDescription(t, root)
		binary := buildBareApplication(t, root)
		output, err := runBareApplication(t, root, binary, true, "module:describe", "--json", "--observed")
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 || !strings.Contains(string(output), "core.ui.missing_configuration") {
			t.Fatalf("unconfigured described pages must refuse boot: %v\n%s", err, output)
		}
	})
}

func bareApplication(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	const name = "example.test/bareapp"
	files, err := corepublication.Render(core.Stubs, core.Resources, name)
	if err != nil {
		t.Fatal(err)
	}
	for name, raw := range files {
		writeHostTestFile(t, root, name, raw)
	}
	writeHostTestFile(t, root, ".env", files[".env.example"])
	coreRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	mod, err := os.ReadFile(filepath.Join(coreRoot, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	mod = bytes.Replace(mod, []byte("module "+core.ModulePath), []byte("module "+name), 1)
	mod = append(mod, []byte("\nrequire "+core.ModulePath+" v0.0.0\nreplace "+core.ModulePath+" => "+strconv.Quote(coreRoot)+"\n")...)
	writeHostTestFile(t, root, "go.mod", mod)
	sums, err := os.ReadFile(filepath.Join(coreRoot, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	writeHostTestFile(t, root, "go.sum", sums)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	download := exec.CommandContext(ctx, "go", "mod", "download", "all")
	download.Dir = root
	download.Env = append(os.Environ(), "GOWORK=off", "GOTOOLCHAIN=local")
	if output, err := download.CombinedOutput(); err != nil {
		t.Fatalf("prepare pinned bare application dependencies: %v\n%s", err, output)
	}
	return root
}

func buildBareApplication(t *testing.T, root string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	binary := filepath.Join(t.TempDir(), "bare-app.exe")
	cmd := exec.CommandContext(ctx, "go", "build", "-mod=mod", "-o", binary, ".")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off", "GOSUMDB=off")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile the unchanged published bare bootstrap: %v\n%s", err, output)
	}
	return binary
}

func runBareApplication(t *testing.T, root, binary string, bench bool, args ...string) ([]byte, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, append([]string{"artisan"}, args...)...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "APP_ENV=local", "GORAZANA_TESTBENCH=", "APP_KEY=", "CACHE_STORE=memory", "DB_CONNECTION=sqlite", "DB_DATABASE=storage/database.sqlite")
	if bench {
		cmd.Env = append(cmd.Env, "APP_ENV=testing", "GORAZANA_TESTBENCH=1")
	}
	if args[0] == "key:generate" {
		// As in appinit, a key command never publishes either output stream.
		cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
		return nil, cmd.Run()
	}
	var diagnostics bytes.Buffer
	cmd.Stderr = &diagnostics
	output, err := cmd.Output()
	if err != nil {
		output = append(output, diagnostics.Bytes()...)
	}
	return output, err
}

func addBareDescription(t *testing.T, root string) {
	t.Helper()
	const source = `package bootstrap
import (
 "github.com/goravel/framework/contracts/foundation"
 "github.com/gorazana/core/module"
 "github.com/gorazana/core/ui"
)
func bareDescriptionModule() module.Module {
 return module.New([]byte(` + "`" + `{"schema":2,"key":"described","package":"example.test/described","version":"1.0.0","core":"^0.9.0","title":"described.title","summary":"described.summary","ui":{"pages":true}}` + "`" + `), bareDescriptionProvider{})
}
type bareDescriptionProvider struct{}
func (bareDescriptionProvider) Register(app foundation.Application) {
 ui.Pages.Add(module.For(app, "described"), ui.Module{ID: "described", Version: "1.0.0"})
}
func (bareDescriptionProvider) Boot(foundation.Application) {}
`
	writeHostTestFile(t, root, "bootstrap/description_fixture.go", []byte(source))
	raw, err := os.ReadFile(filepath.Join(root, "bootstrap/modules.go"))
	if err != nil {
		t.Fatal(err)
	}
	const list = "return []module.Module{"
	if !bytes.Contains(raw, []byte(list)) || !bytes.Contains(raw, []byte(`[]string{"core"}`)) {
		t.Fatal("published application composition shape changed")
	}
	raw = bytes.Replace(raw, []byte(list), []byte(list+"\nbareDescriptionModule(),"), 1)
	raw = bytes.Replace(raw, []byte(`[]string{"core"}`), []byte(`[]string{"core", "described"}`), 1)
	writeHostTestFile(t, root, "bootstrap/modules.go", raw)
}
