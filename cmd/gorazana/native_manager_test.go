package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// This is the installed contract published by gorazana/native at
// 0e0d27bcfb6bcfeda439faacdd3d85705f57d3db, rendered for the fixture app.
const nativeManagerTaskFixture = `# Keep this application-owned comment.
version: '3'
tasks:
  native:assets:
    desc: Build frontend and prepare the embedded app assets
    cmds:
      - npm run build
      - go run ./cmd/native-assets
  build:
    desc: Compile one production native binary for all configured modes
    deps: [native:assets]
    cmds:
      - mkdir -p bin
      - go build -tags native,production -trimpath -buildvcs=false -o bin/cli-fixture-native ./cmd/native
  run:
    desc: Open the built native application (requires a desktop session)
    cmds:
      - ./bin/cli-fixture-native
  dev:
    desc: Watch and rebuild the native entry without a frontend proxy
    cmds:
      - wails3 dev -config ./build/native/config.yml
  test:
    desc: Run headless Native tests
    cmds:
      - go test github.com/gorazana/native/...
`

const nativeManagerConfigFixture = `# Preserve this custom application title and comment.
version: '3'
info:
  companyName: "Application owner"
  productName: "cli-fixture"
  productIdentifier: "app.cli-fixture"
  description: "Custom application title"
  version: "0.1.0"
dev_mode:
  root_path: .
  log_level: warn
  debounce: 1000
  ignore:
    dir: [.git, node_modules, bin, storage, internal/nativeassets/data]
    watched_extension: ['*.go', '*.tsx', '*.ts', '*.css']
    git_ignore: true
  executes:
    - cmd: wails3 task --taskfile Taskfile.native.yml build
      type: blocking
    - cmd: wails3 task --taskfile Taskfile.native.yml run
      type: primary
`

func nativeManagerFixture(t *testing.T) (string, string) {
	t.Helper()
	dir, manager := selectedManagerFixture(t)
	// Absolute task paths and shell substitutions must not break app roots with spaces.
	spaced := filepath.Join(t.TempDir(), "app with spaces")
	if err := os.Rename(dir, spaced); err != nil {
		t.Fatal(err)
	}
	dir = spaced
	files := map[string]string{
		"Taskfile.native.yml":     nativeManagerTaskFixture,
		"build/native/config.yml": nativeManagerConfigFixture,
		"cmd/native-assets/main.go": `package main
import ("os")
func main() {
 data, err := os.ReadFile("build.ready"); if err != nil { panic(err) }
 if err := os.WriteFile("assets.ready", data, 0600); err != nil { panic(err) }
}
`,
		"cmd/native/main.go": `package main
import ("context"; "os"; "os/signal"; "syscall"; "time")
func main() {
 data, err := os.ReadFile("assets.ready"); if err != nil { panic(err) }
 deadline, cancel := context.WithTimeout(context.Background(), time.Minute); defer cancel()
 ctx, stop := signal.NotifyContext(deadline, os.Interrupt, syscall.SIGTERM); defer stop()
 if err := os.WriteFile("native.ready", data, 0600); err != nil { panic(err) }
 ticker := time.NewTicker(10*time.Millisecond); defer ticker.Stop()
 for { select {
 case <-ctx.Done(): return
 case <-ticker.C:
  if _, err := os.Stat("native.probe"); err == nil {
   if err := os.WriteFile("native.alive", []byte("alive"), 0600); err != nil { panic(err) }
  }
 } }
}
`,
	}
	for path, content := range files {
		path = filepath.Join(dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return dir, manager
}

func requireNativeManagerWails(t *testing.T) {
	t.Helper()
	path, err := exec.LookPath("wails3")
	if err != nil {
		t.Skip("real native-manager execution requires the pinned Wails v3.0.0 CLI")
	}
	version, err := exec.Command("go", "version", "-m", path).CombinedOutput()
	if err != nil || !pinnedWails(string(version)) {
		t.Fatalf("native-manager execution requires Wails v3.0.0: %v\n%s", err, version)
	}
}

func assertNativeManagerOriginals(t *testing.T, dir string) {
	t.Helper()
	for path, want := range map[string]string{
		"Taskfile.native.yml": nativeManagerTaskFixture, "build/native/config.yml": nativeManagerConfigFixture,
	} {
		got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(path)))
		if err != nil || !bytes.Equal(got, []byte(want)) {
			t.Errorf("application-owned %s changed: %v\n%s", path, err, got)
		}
	}
	leftovers, err := filepath.Glob(filepath.Join(dir, ".gorazana-native-*.yml"))
	if err != nil || len(leftovers) != 0 {
		t.Errorf("temporary native adapters remain: %v (%v)", leftovers, err)
	}
}

func TestNativeManagerRealBuild(t *testing.T) {
	requireNativeManagerWails(t)
	dir, manager := nativeManagerFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	c := console{out: io.Discard, err: os.Stderr}
	if err := c.runNativeTask(ctx, dir, "build"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"build.ready", "assets.ready"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || !strings.HasPrefix(string(data), manager+"/") {
			t.Fatalf("%s did not use %s before asset preparation: %v %q", name, manager, err, data)
		}
	}
	// This legacy Taskfile passes an explicit -o filename, which Go preserves
	// verbatim on Windows as well. Packaging has its own OS-specific filenames.
	if _, err := os.Stat(filepath.Join(dir, "bin", "cli-fixture-native")); err != nil {
		t.Fatal(fmt.Errorf("legacy native build did not produce its binary: %w", err))
	}
	assertNativeManagerOriginals(t, dir)
}

func TestNativeManagerRejectsUnknownContractsBeforeWriting(t *testing.T) {
	for _, test := range []struct {
		name, file, before, after, field string
	}{
		{"frontend command", nativeTaskfile, "npm run build", "npm --prefix elsewhere run build", "tasks.native:assets.cmds"},
		{"command mapping", nativeTaskfile, "- npm run build", "- cmd: npm run build", "tasks.native:assets.cmds"},
		{"extra dependency", nativeTaskfile, "deps: [native:assets]", "deps: [native:assets, custom]", "tasks.build.deps"},
		{"custom dev config", nativeTaskfile, "-config ./build/native/config.yml", "-config ./custom.yml", "tasks.dev.cmds"},
		{"included tasks", nativeTaskfile, "version: '3'", "version: '3'\nincludes: {custom: other.yml}", "root.includes"},
		{"anchored commands", nativeTaskfile, "cmds:", "cmds: &custom", "anchors or aliases"},
		{"duplicate keys", nativeTaskfile, "version: '3'", "version: '3'\nversion: '3'", "unique string keys"},
		{"multiple documents", nativeTaskfile, "# Keep this application-owned comment.", "version: '3'\n---", "one YAML document"},
		{"different root", nativeConfigFile, "root_path: .", "root_path: ./other", "dev_mode.root_path"},
		{"nested task bypass", nativeConfigFile, "Taskfile.native.yml build", "CustomTaskfile.yml build", "dev_mode.executes[0]"},
		{"extra background", nativeConfigFile, "dev_mode:", "dev_mode:\n  background: {cmd: npm run build}", "dev_mode.background"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			originals := map[string]string{
				nativeTaskfile: nativeManagerTaskFixture, nativeConfigFile: nativeManagerConfigFixture,
				"package.json": `{"packageManager":"pnpm@10.11.0"}`,
			}
			originals[test.file] = strings.Replace(originals[test.file], test.before, test.after, 1)
			for path, content := range originals {
				full := filepath.Join(dir, filepath.FromSlash(path))
				if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, []byte(content), 0644); err != nil {
					t.Fatal(err)
				}
			}
			adapter, err := prepareNativeManager(dir)
			if adapter != nil {
				defer adapter.close()
			}
			if err == nil || !strings.Contains(err.Error(), test.file) || !strings.Contains(err.Error(), test.field) || !strings.Contains(err.Error(), "restore") {
				t.Fatalf("unknown contract needs an exact repair, got %v", err)
			}
			for path, want := range originals {
				got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(path)))
				if err != nil || string(got) != want {
					t.Fatalf("refused adapter changed %s: %v", path, err)
				}
			}
			leftovers, _ := filepath.Glob(filepath.Join(dir, ".gorazana-native-*.yml"))
			if len(leftovers) != 0 {
				t.Fatalf("refused adapter left temporary files: %v", leftovers)
			}
		})
	}
}

func TestNativeManagerPreservesCRLFAndCustomMetadata(t *testing.T) {
	dir := t.TempDir()
	originals := map[string]string{
		nativeTaskfile:   nativeManagerTaskFixture + "  custom:\n    desc: Keep this unrelated task\n    cmds: ['echo untouched']\n",
		nativeConfigFile: nativeManagerConfigFixture,
		"package.json":   `{"packageManager":"pnpm@10.11.0"}`,
	}
	for path, content := range originals {
		content = strings.ReplaceAll(content, "\n", "\r\n")
		originals[path] = content
		full := filepath.Join(dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0640); err != nil {
			t.Fatal(err)
		}
	}
	adapter, err := prepareNativeManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer adapter.close()
	tasks, err := os.ReadFile(adapter.taskfile)
	if err != nil || !strings.Contains(string(tasks), strings.Join(managerArgv("pnpm", "run", "build"), " ")) || !strings.Contains(string(tasks), "echo untouched") {
		t.Fatalf("adapted Taskfile lost the selected manager or unrelated task: %v\n%s", err, tasks)
	}
	config, err := os.ReadFile(adapter.config)
	if err != nil || !strings.Contains(string(config), "Custom application title") || strings.Contains(string(config), "Taskfile.native.yml") {
		t.Fatalf("adapted config lost metadata or retains an original-task bypass: %v\n%s", err, config)
	}
	for _, path := range []string{adapter.taskfile, adapter.config} {
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() || runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
			t.Fatalf("temporary adapter is not private and regular: %s (%v)", path, err)
		}
	}
	if err := adapter.close(); err != nil {
		t.Fatal(err)
	}
	for path, want := range originals {
		got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(path)))
		if err != nil || string(got) != want {
			t.Fatalf("adapter changed application bytes in %s: %v", path, err)
		}
	}
	leftovers, _ := filepath.Glob(filepath.Join(dir, ".gorazana-native-*.yml"))
	if len(leftovers) != 0 {
		t.Fatalf("temporary files survived cleanup: %v", leftovers)
	}
}

func TestNativeManagerAcceptsPortableApplicationNames(t *testing.T) {
	for _, tc := range []struct {
		name  string
		valid bool
	}{
		{"MyApp", true}, {"my.app", true},
		{"my app", false}, {"my;app", false}, {"my$app", false}, {"my/app", false}, {"my&app", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for path, raw := range map[string]string{
				nativeTaskfile: nativeManagerTaskFixture, nativeConfigFile: nativeManagerConfigFixture,
				"package.json": `{"packageManager":"npm@10.9.4"}`,
			} {
				full := filepath.Join(dir, filepath.FromSlash(path))
				if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, []byte(strings.ReplaceAll(raw, "cli-fixture", tc.name)), 0644); err != nil {
					t.Fatal(err)
				}
			}
			adapter, err := prepareNativeManager(dir)
			if !tc.valid {
				if err == nil || !strings.Contains(err.Error(), "info.productName") {
					t.Fatalf("unsafe name accepted by Native template adapter: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("published Native template with application name %s: %v", tc.name, err)
			}
			defer adapter.close()
			data, err := os.ReadFile(adapter.taskfile)
			if err != nil || !strings.Contains(string(data), "bin/"+tc.name+"-native") {
				t.Fatalf("native task lost the application name: %v\n%s", err, data)
			}
		})
	}
}

func TestNativeManagerRealBuildFailureCleansAdapter(t *testing.T) {
	requireNativeManagerWails(t)
	dir, _ := nativeManagerFixture(t)
	if err := os.WriteFile(filepath.Join(dir, "fixture.cjs"), []byte("throw new Error('native frontend fixture failure');\n"), 0644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	c := console{out: io.Discard, err: os.Stderr}
	err := c.runNativeTask(ctx, dir, "build")
	if err == nil || !strings.Contains(err.Error(), "native frontend fixture failure") {
		t.Fatalf("native build failure lost diagnostics: %v", err)
	}
	assertNativeManagerOriginals(t, dir)
}

func TestNativeManagerRealDevCleansAdapterOnCancel(t *testing.T) {
	requireNativeManagerWails(t)
	dir, manager := nativeManagerFixture(t)
	logPath := filepath.Join(dir, "native.log")
	log, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	c := console{out: log, err: log}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	done := make(chan error, 1)
	go func() { done <- c.runNativeTask(ctx, dir, "dev"); close(done) }()
	defer func() {
		cancel()
		select {
		case <-done:
		case <-time.After(30 * time.Second):
			t.Error("native dev process did not stop")
		}
	}()
	for {
		data, _ := os.ReadFile(filepath.Join(dir, "native.ready"))
		if len(data) > 0 {
			if !strings.HasPrefix(string(data), manager+"/") {
				t.Fatalf("nested native dev build used another manager: %q", data)
			}
			break
		}
		select {
		case err := <-done:
			output, _ := os.ReadFile(logPath)
			t.Fatalf("native dev ended before the app ran: %v\n%s", err, output)
		case <-ctx.Done():
			output, _ := os.ReadFile(logPath)
			t.Fatalf("native dev never started the app:\n%s", output)
		case <-time.After(20 * time.Millisecond):
		}
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		output, _ := os.ReadFile(logPath)
		t.Fatalf("native dev cancellation did not stop its child:\n%s", output)
	}
	assertNativeManagerOriginals(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "native.probe"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	// A surviving app acknowledges this request even if its stdout was closed.
	time.Sleep(400 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(dir, "native.alive")); err == nil {
		t.Fatal("native application survived cancellation of Wails dev")
	}
}
