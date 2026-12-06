package appui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestManagedUILockCannotDropOwnedFiles(t *testing.T) {
	root := installFixture(t, "npm")
	var calls []string
	options := Options{Dir: root, Kit: "react", Run: fixtureRunner(t, "npm", &calls, ""), Output: io.Discard}
	if _, err := Use(context.Background(), options); err != nil {
		t.Fatal(err)
	}
	lock, err := readLock(root)
	if err != nil {
		t.Fatal(err)
	}
	delete(lock.ManagedFiles, "bootstrap/app.go")
	raw, _ := encodeJSON(lock)
	writeFixture(t, root, LockName, string(raw))
	if _, err := Use(context.Background(), options); err == nil {
		t.Fatal("incomplete ownership lock accepted as a verified no-op")
	}
}

func TestUsePreservesCompatibleCorePatch(t *testing.T) {
	root := installFixture(t, "npm")
	for _, name := range []string{"go.mod", "modules.lock.json"} {
		raw, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		writeFixture(t, root, name, strings.ReplaceAll(string(raw), "v0.8.0", "v0.8.1"))
	}
	var calls []string
	if _, err := Use(context.Background(), Options{Dir: root, Kit: "react", Run: fixtureRunner(t, "npm", &calls, ""), Output: io.Discard}); err != nil {
		t.Fatal(err)
	}
	f, err := readModule(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := requiredVersion(f, "github.com/gorazana/core"); got != "v0.8.1" {
		t.Fatalf("changed compatible Core pin: %s", got)
	}
}

func TestUseNormalizesOnlyLocalCorePlaceholder(t *testing.T) {
	root := installFixture(t, "npm")
	file, err := readModule(root)
	if err != nil {
		t.Fatal(err)
	}
	if err = file.AddRequire("github.com/gorazana/core", "v0.0.0"); err != nil {
		t.Fatal(err)
	}
	checkout := filepath.ToSlash(t.TempDir())
	if err = file.AddReplace("github.com/gorazana/core", "", checkout, ""); err != nil {
		t.Fatal(err)
	}
	raw, err := file.Format()
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "go.mod", string(raw))
	var calls []string
	if _, err = Use(context.Background(), Options{Dir: root, Kit: "react", Run: fixtureRunner(t, "npm", &calls, ""), Output: io.Discard}); err != nil {
		t.Fatal(err)
	}
	after, err := readModule(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := requiredVersion(after, "github.com/gorazana/core"); got != "v0.8.0" {
		t.Fatalf("local placeholder did not normalize to recorded Core publication: %s", got)
	}
	if replacementIdentity(after)["github.com/gorazana/core@"] != checkout+"@" {
		t.Fatal("changed selected local Core source")
	}
}

func TestUsePreservesCorepackManagerIntegrityDeclaration(t *testing.T) {
	root := installFixture(t, "pnpm")
	raw, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "package.json", strings.Replace(string(raw), "pnpm@10.0.0", "pnpm@10.0.0+sha512.abcdef", 1))
	var calls []string
	if _, err = Use(context.Background(), Options{Dir: root, Kit: "react", Run: fixtureRunner(t, "pnpm", &calls, ""), Output: io.Discard}); err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(filepath.Join(root, "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "pnpm@10.0.0+sha512.abcdef") {
		t.Fatal("discarded recorded Corepack integrity metadata")
	}
}

func TestUsePreservesEvolvingModuleTypeScriptPaths(t *testing.T) {
	root := installFixture(t, "npm")
	var calls []string
	options := Options{Dir: root, Kit: "react", Run: fixtureRunner(t, "npm", &calls, ""), Output: io.Discard}
	if _, err := Use(context.Background(), options); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "tsconfig.json"))
	if err != nil {
		t.Fatal(err)
	}
	config, err := jsonObject(raw, "tsconfig.json")
	if err != nil {
		t.Fatal(err)
	}
	compiler, err := objectField(config, "compilerOptions")
	if err != nil {
		t.Fatal(err)
	}
	compiler["paths"] = map[string]any{"@inventory/*": []any{"modules/features/inventory/resources/js/*"}}
	raw, _ = encodeJSON(config)
	writeFixture(t, root, "tsconfig.json", string(raw))
	count := len(calls)
	result, err := Use(context.Background(), options)
	if err != nil || result.Changed || !slices.Equal(calls[count:], coreLookupCommands()) {
		t.Fatalf("normal module paths invalidated UI selection: %+v %v", result, err)
	}
	compiler["types"] = []any{"node"}
	raw, _ = encodeJSON(config)
	writeFixture(t, root, "tsconfig.json", string(raw))
	if _, err = Use(context.Background(), options); err == nil || !strings.Contains(err.Error(), "missing React kit types") {
		t.Fatalf("missing UI wiring accepted: %v", err)
	}
}

func TestPinnedFrameworkCannotBeReplaced(t *testing.T) {
	for _, replacement := range []string{"github.com/goravel/framework => github.com/goravel/framework v1.18.1", "github.com/goravel/framework => ../framework", "github.com/wailsapp/wails/v3 => github.com/wailsapp/wails/v3 v3.0.1"} {
		root := installFixture(t, "npm")
		raw, err := os.ReadFile(filepath.Join(root, "go.mod"))
		if err != nil {
			t.Fatal(err)
		}
		writeFixture(t, root, "go.mod", string(raw)+"\nreplace "+replacement+"\n")
		f, err := readModule(root)
		if err != nil {
			t.Fatal(err)
		}
		if err = checkPins(f); err == nil {
			t.Fatalf("replacement bypassed required pins: %s", replacement)
		}
	}
}

func TestPublishedNodeValidationAndActiveModules(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is unavailable")
	}
	version, err := exec.Command(node, "--version").Output()
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(string(version), "v18.") || strings.HasPrefix(string(version), "v20.") {
		t.Skip("A2 requires Node >=22.12")
	}
	root := t.TempDir()
	packageRoot := filepath.Join(root, "node_modules", "@gorazana", "ui-react")
	err = filepath.WalkDir("testdata/react", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		relative, _ := filepath.Rel("testdata/react", name)
		raw, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		writeFixture(t, packageRoot, filepath.ToSlash(relative), string(raw))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "scripts/gorazana-ui-modules.mjs", activeModulesScript)
	writeFixture(t, root, "scripts/gorazana-ui-contracts.mjs", contractScript)
	writeFixture(t, root, "modules.lock.json", `{"schema":1,"modules":{"described_fixture":{"group":"fixtures"},"legacy":{}}}`)
	declaration, err := os.ReadFile("testdata/react-go/fixture/module.json")
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "modules/fixtures/described_fixture/module.json", string(declaration))
	writeFixture(t, root, "modules/legacy/module.json", `{"schema":2,"key":"legacy","package":"example.test/legacy","version":"1.0.0","core":"^0.8.0","title":"Non-UI module"}`)
	for _, name := range []string{"gorazana-ui-modules.mjs", "gorazana-ui-contracts.mjs"} {
		cmd := exec.Command(node, "--check", filepath.Join(root, "scripts", name))
		if raw, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("invalid generated JavaScript: %s: %v\n%s", name, err, raw)
		}
	}
	run := func() (Manifest, string, error) {
		cmd := exec.Command(node, "--input-type=module", "--eval", validateInstalledScript)
		cmd.Dir = root
		return runNodeValidator(cmd)
	}
	manifest, diagnostics, err := run()
	if err != nil {
		t.Fatalf("published validator refused valid active modules: %v\n%s", err, diagnostics)
	}
	if manifest.ClientContractDigest != ReactClientDigest {
		t.Fatalf("validator did not return pinned contract\n%s", diagnostics)
	}
	writeFixture(t, root, "modules/fixtures/described_fixture/module.json", `{"key":"described_fixture","ui":{"react":[]}}`)
	_, diagnostics, err = run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || !strings.Contains(diagnostics, "module.json.schema") {
		t.Fatalf("published validator accepted the retired schema-1 metadata: %v\n%s", err, diagnostics)
	}
	writeFixture(t, root, "modules/fixtures/described_fixture/module.json", string(declaration))
	writeFixture(t, root, "modules/fixtures/described_fixture/ui/react/Surprise.tsx", "export default function Surprise() { return null }\n")
	_, diagnostics, err = run()
	if !errors.As(err, &exit) || !strings.Contains(diagnostics, "undeclared path") {
		t.Fatalf("A2 accepted arbitrary module UI code: %v\n%s", err, diagnostics)
	}
}

func runNodeValidator(cmd *exec.Cmd) (Manifest, string, error) {
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	raw, err := cmd.Output()
	var manifest Manifest
	if err == nil {
		err = json.Unmarshal(raw, &manifest)
	}
	return manifest, fmt.Sprintf("stdout:\n%s\nstderr:\n%s", raw, stderr.Bytes()), err
}

func TestNodeValidatorAcceptsJSONWithStderrWarning(t *testing.T) {
	manifest, diagnostics, err := runNodeValidator(nodeValidatorChildCommand(t, "warning"))
	if err != nil {
		t.Fatalf("valid stdout JSON rejected: %v\n%s", err, diagnostics)
	}
	if manifest.ClientContractDigest != "fixture-digest" {
		t.Fatalf("stdout JSON was not decoded: %+v", manifest)
	}
	if !strings.Contains(diagnostics, "[UNDICI-EHPA] Warning: validator diagnostic") {
		t.Fatalf("stderr was not retained for assertion diagnostics: %s", diagnostics)
	}
}

func TestNodeValidatorPreservesFailedCommandDiagnostics(t *testing.T) {
	_, diagnostics, err := runNodeValidator(nodeValidatorChildCommand(t, "failure"))
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 23 {
		t.Fatalf("validator exit failure was lost: %v\n%s", err, diagnostics)
	}
	for _, output := range []string{"validator progress", "undeclared path: Surprise.tsx"} {
		if !strings.Contains(diagnostics, output) {
			t.Fatalf("validator diagnostic %q was lost: %s", output, diagnostics)
		}
	}
}

func TestNodeValidatorRejectsInvalidStdout(t *testing.T) {
	for _, scenario := range []string{"stdout-warning", "trailing-json"} {
		t.Run(scenario, func(t *testing.T) {
			_, diagnostics, err := runNodeValidator(nodeValidatorChildCommand(t, scenario))
			var syntax *json.SyntaxError
			if !errors.As(err, &syntax) {
				t.Fatalf("invalid stdout did not fail strict JSON decoding: %v\n%s", err, diagnostics)
			}
			if !strings.Contains(diagnostics, "stdout diagnostic") || !strings.Contains(diagnostics, "stderr diagnostic") {
				t.Fatalf("invalid JSON failure lost process diagnostics: %s", diagnostics)
			}
		})
	}
}

func nodeValidatorChildCommand(t *testing.T, scenario string) *exec.Cmd {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(executable, "-test.run=^TestNodeValidatorProtocolChild$")
	cmd.Env = append(os.Environ(), "GORAZANA_TEST_NODE_VALIDATOR="+scenario)
	return cmd
}

func TestNodeValidatorProtocolChild(t *testing.T) {
	scenario := os.Getenv("GORAZANA_TEST_NODE_VALIDATOR")
	if scenario == "" {
		return
	}
	switch scenario {
	case "warning":
		fmt.Fprintln(os.Stderr, "(node:123) [UNDICI-EHPA] Warning: validator diagnostic")
		fmt.Fprintln(os.Stdout, `{"clientContractDigest":"fixture-digest"}`)
	case "failure":
		fmt.Fprintln(os.Stdout, "validator progress")
		fmt.Fprintln(os.Stderr, "undeclared path: Surprise.tsx")
		os.Exit(23)
	case "stdout-warning":
		fmt.Fprintln(os.Stderr, "stderr diagnostic")
		fmt.Fprintln(os.Stdout, "(stdout diagnostic)")
		fmt.Fprintln(os.Stdout, `{"clientContractDigest":"fixture-digest"}`)
	case "trailing-json":
		fmt.Fprintln(os.Stderr, "stderr diagnostic")
		fmt.Fprintln(os.Stdout, `{"clientContractDigest":"fixture-digest"}{"stdout diagnostic":true}`)
	default:
		t.Fatalf("unexpected validator child scenario: %s", scenario)
	}
	os.Exit(0)
}

func TestUsePreservesEditsAtSnapshotBoundary(t *testing.T) {
	root := installFixture(t, "npm")
	// Keep the initial snapshot busy long enough to deliver an editor's write
	// after the operation lock exists but before bootstrap is copied.
	writeFixture(t, root, "000-before-bootstrap", strings.Repeat("x", 32<<20))
	original, err := os.ReadFile(filepath.Join(root, "bootstrap/app.go"))
	if err != nil {
		t.Fatal(err)
	}
	const marker = "// concurrent application edit retained by the UI transform\n"
	edited := make(chan error, 1)
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		ticker := time.NewTicker(100 * time.Microsecond)
		defer ticker.Stop()
		for {
			if _, err := os.Stat(filepath.Join(root, ".gorazana-packages.lock")); err == nil {
				edited <- os.WriteFile(filepath.Join(root, "bootstrap/app.go"), append(original, []byte(marker)...), 0644)
				return
			}
			select {
			case <-stop:
				return
			case <-timer.C:
				edited <- fmt.Errorf("operation lock was not observed")
				return
			case <-ticker.C:
			}
		}
	}()
	var calls []string
	_, installErr := Use(context.Background(), Options{Dir: root, Kit: "react", Run: fixtureRunner(t, "npm", &calls, ""), Output: io.Discard})
	if err := <-edited; err != nil {
		t.Fatal(err)
	}
	current, err := os.ReadFile(filepath.Join(root, "bootstrap/app.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(current), marker) {
		t.Fatalf("lost app edit; installation returned %v", installErr)
	}
}
