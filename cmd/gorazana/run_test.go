package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gorazana/core/internal/clioutput"
)

func TestRunArgumentMapping(t *testing.T) {
	for _, test := range []struct {
		only  string
		jobs  bool
		names []string
	}{
		{"", true, []string{"server", "vite", "worker"}},
		{"", false, []string{"server", "vite"}},
		{"server", true, []string{"server"}},
		{"vite", false, []string{"vite"}},
		{"worker", false, []string{"worker"}},
	} {
		procs := devProcesses("/app", "app", "pnpm", test.only, test.jobs)
		var names []string
		for _, p := range procs {
			names = append(names, p.Name)
			if p.Dir != "/app" {
				t.Fatal("wrong working directory")
			}
			if p.Name == "vite" && !strings.Contains(strings.Join(p.Command, " "), "pnpm run dev:vite") {
				t.Fatalf("wrong manager: %v", p.Command)
			}
			if p.Name == "worker" && !reflect.DeepEqual(p.Command, []string{"app", "artisan", "jobs:work"}) {
				t.Fatalf("wrong worker: %v", p.Command)
			}
		}
		if !reflect.DeepEqual(names, test.names) {
			t.Fatalf("%s: %v", test.only, names)
		}
	}
	if validateDev("unknown", false) == nil || validateDev("server", true) == nil {
		t.Fatal("accepted incompatible options")
	}
}

func TestServeDisablesEmbeddedWorker(t *testing.T) {
	t.Setenv("JOBS_WORKER", "true")
	for _, command := range []string{"serve", "worker"} {
		t.Run(command, func(t *testing.T) {
			dir := cliFixture(t)
			if command == "worker" {
				if err := os.Mkdir(filepath.Join(dir, "public"), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "public", "hot"), []byte("http://localhost:5173"), 0644); err != nil {
					t.Fatal(err)
				}
			}
			path := filepath.Join(dir, "main.go")
			source, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			source = bytes.ReplaceAll(source, []byte(`[]byte("ready")`), []byte(`[]byte(os.Getenv("JOBS_WORKER")+"|"+os.Getenv("APP_ENV")+"|"+os.Getenv("APP_DEBUG"))`))
			if err := os.WriteFile(path, source, 0644); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			c := console{out: io.Discard, err: os.Stderr}
			root := c.root()
			root.SetArgs([]string{command, "--dir", dir})
			done := make(chan error, 1)
			go func() { done <- root.ExecuteContext(ctx); close(done) }()
			defer func() {
				cancel()
				select {
				case err := <-done:
					if err != nil {
						t.Errorf("%s failed: %v", command, err)
					}
				case <-time.After(10 * time.Second):
					t.Error("production process did not stop")
				}
				clioutput.Configure(nil)
			}()
			name, want := "server", "false|production|false"
			if command == "worker" {
				name, want = "worker", "true|production|false"
			}
			for {
				value, _ := os.ReadFile(filepath.Join(dir, name+".ready"))
				if len(value) > 0 {
					if string(value) != want {
						t.Fatalf("%s environment = %q, want %q", command, value, want)
					}
					break
				}
				select {
				case err := <-done:
					t.Fatalf("%s exited before readiness: %v", command, err)
				case <-ctx.Done():
					t.Fatalf("%s did not become ready", command)
				case <-time.After(10 * time.Millisecond):
				}
			}
		})
	}
}

func TestServeRefusesViteHotFileBeforeBuild(t *testing.T) {
	for _, kind := range []string{"file", "empty", "symlink", "dangling symlink"} {
		t.Run(kind, func(t *testing.T) {
			dir := cliFixture(t)
			// A compiler failure would hide the actual repair. serve must refuse
			// the hot file before attempting to build or run application code.
			if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\nfunc main( {\n"), 0644); err != nil {
				t.Fatal(err)
			}
			public := filepath.Join(dir, "public")
			if err := os.Mkdir(public, 0755); err != nil {
				t.Fatal(err)
			}
			hot := filepath.Join(public, "hot")
			value := "http://localhost:5173\n"
			if kind == "empty" {
				value = ""
			}
			var target string
			if strings.Contains(kind, "symlink") {
				target = filepath.Join(t.TempDir(), "vite-hot")
				if kind != "dangling symlink" {
					if err := os.WriteFile(target, []byte(value), 0644); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.Symlink(target, hot); err != nil {
					if runtime.GOOS == "windows" {
						t.Skipf("symbolic links require Developer Mode or equivalent privileges: %v", err)
					}
					t.Fatal(err)
				}
			} else if err := os.WriteFile(hot, []byte(value), 0644); err != nil {
				t.Fatal(err)
			}
			before, err := os.Lstat(hot)
			if err != nil {
				t.Fatal(err)
			}
			defer clioutput.Configure(nil)
			var output bytes.Buffer
			c := console{out: &output, err: &output}
			root := c.root()
			root.SetArgs([]string{"serve", "--dir", dir, "--no-ansi", "-n"})
			err = root.Execute()
			for _, fix := range []string{hot, "stop gorazana dev", "Vite", "remove", "gorazana serve"} {
				if err == nil || !strings.Contains(err.Error(), fix) {
					t.Fatalf("hot file needs an exact repair before compilation (%s): %v\n%s", fix, err, &output)
				}
			}
			if strings.Contains(output.String(), "Building application") {
				t.Fatal("serve compiled the app before refusing the Vite hot file")
			}
			after, err := os.Lstat(hot)
			if err != nil || !os.SameFile(before, after) {
				t.Fatalf("serve removed or replaced the application's hot file: %v", err)
			}
			if target != "" {
				if actual, err := os.Readlink(hot); err != nil || actual != target {
					t.Fatalf("serve modified the hot-file symlink: %q, %v", actual, err)
				}
			}
			if kind != "dangling symlink" {
				if actual, err := os.ReadFile(hot); err != nil || string(actual) != value {
					t.Fatalf("serve modified the hot file or its target: %q, %v", actual, err)
				}
			}
		})
	}
}

func selectedManagerFixture(t *testing.T) (string, string) {
	t.Helper()
	manager := os.Getenv("GORAZANA_TEST_PM")
	if manager == "" {
		manager = "npm"
	}
	if manager != "npm" && manager != "pnpm" {
		t.Fatalf("unsupported fixture package manager %q", manager)
	}
	version, ok := systemProbe(context.Background())(manager, "--version")
	if !ok || version == "" {
		t.Fatalf("install %s to run the selected-manager execution tests", manager)
	}
	dir := cliFixture(t)
	manifestPath := filepath.Join(dir, "package.json")
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]any
	if err = json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest["packageManager"] = manager + "@" + version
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
	raw = []byte(strings.ReplaceAll(string(raw), "fs.writeFileSync(name+'.ready','ready');", "fs.writeFileSync(name+'.ready',process.env.npm_config_user_agent||'');"))
	if err = os.WriteFile(script, raw, 0644); err != nil {
		t.Fatal(err)
	}
	return dir, manager
}

func TestDevDeclaredManagerReloadsGoProcesses(t *testing.T) {
	t.Setenv("APP_ENV", "local")
	dir, manager := selectedManagerFixture(t)
	sourcePath := filepath.Join(dir, "main.go")
	source, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	writeGeneration := func(generation string) {
		t.Helper()
		updated := strings.ReplaceAll(string(source), `[]byte("ready")`, `[]byte("`+generation+`")`)
		if err := os.WriteFile(sourcePath, []byte(updated), 0644); err != nil {
			t.Fatal(err)
		}
	}
	writeGeneration("first")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	done := make(chan error, 1)
	c := console{out: io.Discard, err: os.Stderr}
	go func() { done <- c.develop(ctx, dir, ""); close(done) }()
	defer func() {
		cancel()
		select {
		case <-done:
		case <-time.After(30 * time.Second):
			t.Error("development processes did not stop")
		}
	}()
	waitGeneration := func(generation string) {
		t.Helper()
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			server, _ := os.ReadFile(filepath.Join(dir, "server.ready"))
			worker, _ := os.ReadFile(filepath.Join(dir, "worker.ready"))
			vite, _ := os.ReadFile(filepath.Join(dir, "vite.ready"))
			if string(server) == generation && string(worker) == generation && strings.HasPrefix(string(vite), manager+"/") {
				return
			}
			select {
			case err := <-done:
				t.Fatalf("development exited before %s generation: %v", generation, err)
			case <-ctx.Done():
				t.Fatalf("%s generation timed out: server=%q worker=%q vite=%q", generation, server, worker, vite)
			case <-ticker.C:
			}
		}
	}
	waitGeneration("first")
	writeGeneration("second")
	waitGeneration("second")
	cancel()
	if err = <-done; err != nil {
		t.Fatal(err)
	}
}

type compilerDiagnosticWriter struct {
	bytes.Buffer
	wrote chan struct{}
}

func (w *compilerDiagnosticWriter) Write(data []byte) (int, error) {
	n, err := w.Buffer.Write(data)
	select {
	case w.wrote <- struct{}{}:
	default:
	}
	return n, err
}

func TestDevFailedCompileShowsDiagnosticsWhileWatching(t *testing.T) {
	t.Setenv("APP_ENV", "local")
	dir := cliFixture(t)
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\nfunc main( {\n"), 0644); err != nil {
		t.Fatal(err)
	}
	diagnostics := &compilerDiagnosticWriter{wrote: make(chan struct{}, 1)}
	c := console{out: io.Discard, err: diagnostics}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- c.develop(ctx, dir, "server") }()
	select {
	case <-diagnostics.wrote:
		cancel()
	case err := <-done:
		t.Fatalf("development exited instead of watching: %v", err)
	case <-ctx.Done():
		t.Fatal("compiler diagnostics were not reported")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(diagnostics.String(), "syntax error") || !strings.Contains(diagnostics.String(), "Watching for the next source change") {
		t.Fatalf("failed compile lost its diagnostics: %s", diagnostics.String())
	}
}

func TestGoReloadFingerprint(t *testing.T) {
	dir := t.TempDir()
	write := func(name, value string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("main.go", "package main")
	first, err := goSourceFingerprint(dir)
	if err != nil {
		t.Fatal(err)
	}
	write("node_modules/ignore.go", "ignored")
	write("storage/cache.go", "ignored")
	second, err := goSourceFingerprint(dir)
	if err != nil || second != first {
		t.Fatal("cache triggered a rebuild")
	}
	write("main.go", "package app ")
	third, err := goSourceFingerprint(dir)
	if err != nil || third == first {
		t.Fatal("Go source change missed")
	}
}

func TestRunAppManager(t *testing.T) {
	dir := t.TempDir()
	for _, test := range []struct{ json, want string }{{"{}", "npm"}, {`{"packageManager":"npm@10.9.4"}`, "npm"}, {`{"packageManager":"pnpm@10.0.0"}`, "pnpm"}, {`{"packageManager":"bun@1.0.0"}`, ""}} {
		if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(test.json), 0644); err != nil {
			t.Fatal(err)
		}
		got, err := appManager(dir)
		if got != test.want || (err != nil) != (test.want == "") {
			t.Fatalf("%s: %q %v", test.json, got, err)
		}
	}
}
