package goenv

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func moduleLookupRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.test/app\n\ngo 1.26.11\n"), 0644); err != nil {
		t.Fatal(err)
	}
	return root
}

func lookupReply(t *testing.T, root, metadata, flags string, calls *[][]string) func(*exec.Cmd) error {
	t.Helper()
	return func(cmd *exec.Cmd) error {
		*calls = append(*calls, cmd.Args[1:])
		if cmd.Dir != root || cmd.Cancel == nil {
			t.Fatalf("lookup lost root/context: dir=%q cancel=%v", cmd.Dir, cmd.Cancel != nil)
		}
		toolchain := strings.TrimPrefix(Toolchain(t.Context(), root), "GOTOOLCHAIN=")
		for key, want := range map[string]string{"GOWORK": "off", "GOTOOLCHAIN": toolchain, "GIT_TERMINAL_PROMPT": "0"} {
			if got := lookupEnv(cmd, key); got != want {
				t.Fatalf("%s=%q, want %q", key, got, want)
			}
		}
		if reflect.DeepEqual(cmd.Args[1:], []string{"env", "GOFLAGS"}) {
			_, err := io.WriteString(cmd.Stdout, flags)
			return err
		}
		if !reflect.DeepEqual(cmd.Args[1:], []string{"list", "-m", "-json", "-mod=readonly", "example.test/dependency"}) {
			t.Fatalf("unexpected lookup command %v", cmd.Args)
		}
		wantFlags := strings.TrimSpace(flags)
		if wantFlags == "" {
			wantFlags = " "
		}
		if got := lookupEnv(cmd, "GOFLAGS"); got != wantFlags {
			t.Fatalf("lookup GOFLAGS=%q, want %q", got, wantFlags)
		}
		_, err := io.WriteString(cmd.Stdout, metadata)
		return err
	}
}

func lookupEnv(cmd *exec.Cmd, key string) string {
	value := ""
	for _, item := range cmd.Env {
		if current, found := strings.CutPrefix(item, key+"="); found {
			value = current
		}
	}
	return value
}

func TestLookupModuleReturnsSelectedAndEffectiveSourceIdentity(t *testing.T) {
	root, source := moduleLookupRoot(t), t.TempDir()
	for _, replaced := range []bool{false, true} {
		t.Run(fmt.Sprint(replaced), func(t *testing.T) {
			metadata := map[string]any{"Path": "example.test/dependency", "Version": "v1.2.3", "Dir": filepath.ToSlash(source), "GoVersion": "1.26.11"}
			want := ModuleSource{Path: "example.test/dependency", Version: "v1.2.3", Dir: source}
			if replaced {
				metadata["Dir"] = filepath.Join(root, "ignored-original")
				metadata["Replace"] = map[string]string{"Path": "example.test/replacement", "Version": "v2.3.4", "Dir": filepath.ToSlash(source)}
				want.ReplacementPath, want.ReplacementVersion = "example.test/replacement", "v2.3.4"
			}
			raw, err := json.Marshal(metadata)
			if err != nil {
				t.Fatal(err)
			}
			var calls [][]string
			got, err := LookupModule(t.Context(), root, "example.test/dependency", lookupReply(t, root, string(raw), "-p=2\n", &calls))
			if err != nil || got != want || len(calls) != 2 {
				t.Fatalf("selection=%#v, calls=%v, error=%v; want %#v", got, calls, err, want)
			}
		})
	}
}

func TestLookupModuleRejectsUnusableMetadata(t *testing.T) {
	root := moduleLookupRoot(t)
	for name, metadata := range map[string]string{
		"wrong path":         `{"Path":"example.test/other","Dir":"/source"}`,
		"module error":       `{"Path":"example.test/dependency","Dir":"/source","Error":{"Err":"private metadata"}}`,
		"missing source":     `{"Path":"example.test/dependency"}`,
		"relative source":    `{"Path":"example.test/dependency","Dir":"../source"}`,
		"empty replacement":  `{"Path":"example.test/dependency","Replace":{"Dir":"/source"}}`,
		"replacement error":  `{"Path":"example.test/dependency","Replace":{"Path":"../source","Dir":"/source","Error":{"Err":"private metadata"}}}`,
		"nested replacement": `{"Path":"example.test/dependency","Replace":{"Path":"../source","Dir":"/source","Replace":{}}}`,
		"malformed metadata": `{"private metadata":`,
		"trailing metadata":  `{"Path":"example.test/dependency","Dir":"/source"} {"private metadata":true}`,
	} {
		t.Run(name, func(t *testing.T) {
			var calls [][]string
			got, err := LookupModule(t.Context(), root, "example.test/dependency", lookupReply(t, root, metadata, "", &calls))
			if err == nil || got != (ModuleSource{}) || strings.Contains(err.Error(), "private metadata") {
				t.Fatalf("invalid metadata accepted or disclosed: %#v, %v", got, err)
			}
		})
	}
}

func TestLookupModuleRejectsSourceRedirectFlags(t *testing.T) {
	root := moduleLookupRoot(t)
	for _, flag := range []string{"-modfile=private.mod", "-overlay=private.json"} {
		for _, persisted := range []bool{false, true} {
			t.Run(fmt.Sprint(flag, persisted), func(t *testing.T) {
				t.Setenv("GOFLAGS", "")
				flags := flag
				if !persisted {
					t.Setenv("GOFLAGS", flag)
					flags = ""
				}
				var calls [][]string
				_, err := LookupModule(t.Context(), root, "example.test/dependency", lookupReply(t, root, "", flags, &calls))
				if err == nil || len(calls) > 1 || !strings.Contains(err.Error(), "GOFLAGS") {
					t.Fatalf("redirect accepted: calls=%v, error=%v", calls, err)
				}
			})
		}
	}
}

func TestLookupModuleRequiresOwnRegularGoModBeforeRunningGo(t *testing.T) {
	parent := moduleLookupRoot(t)
	child := filepath.Join(parent, "child")
	if err := os.Mkdir(child, 0755); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{child, filepath.Join(parent, "missing")} {
		called := false
		_, err := LookupModule(t.Context(), root, "example.test/dependency", func(*exec.Cmd) error { called = true; return nil })
		if err == nil || called {
			t.Fatalf("looked up parent application for %s: called=%v, err=%v", root, called, err)
		}
	}
}

func TestLookupModuleRejectsLinkedApplicationInputs(t *testing.T) {
	parent, source := t.TempDir(), moduleLookupRoot(t)
	linked := filepath.Join(parent, "linked")
	if err := os.Symlink(source, linked); err != nil {
		t.Skipf("creating a directory symlink is unavailable: %v", err)
	}
	root := moduleLookupRoot(t)
	if err := os.Remove(filepath.Join(root, "go.mod")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(source, "go.mod"), filepath.Join(root, "go.mod")); err != nil {
		t.Fatal(err)
	}
	for _, directory := range []string{linked, root} {
		called := false
		_, err := LookupModule(t.Context(), directory, "example.test/dependency", func(*exec.Cmd) error { called = true; return nil })
		if err == nil || called {
			t.Fatalf("linked lookup input accepted: called=%v, err=%v", called, err)
		}
	}
}

func TestLookupModuleCancellationAndDiagnostics(t *testing.T) {
	root := moduleLookupRoot(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := LookupModule(ctx, root, "example.test/dependency", func(*exec.Cmd) error { t.Fatal("ran a canceled lookup"); return nil }); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation = %v", err)
	}
	ctx, cancel = context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	if _, err := LookupModule(ctx, root, "example.test/dependency", func(*exec.Cmd) error {
		calls++
		cancel()
		return nil
	}); !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("cancellation after go env: calls=%d, err=%v", calls, err)
	}
	_, err := LookupModule(t.Context(), root, "example.test/dependency", func(cmd *exec.Cmd) error {
		_, _ = io.WriteString(cmd.Stdout, "private stdout")
		_, _ = io.WriteString(cmd.Stderr, "private stderr")
		return &exec.ExitError{}
	})
	if err == nil || strings.Contains(err.Error(), "private") {
		t.Fatalf("lookup diagnostics leaked process output: %v", err)
	}
}

func TestLookupModuleBoundsBothCommandOutputs(t *testing.T) {
	root := moduleLookupRoot(t)
	for _, command := range []string{"env", "list"} {
		t.Run(command, func(t *testing.T) {
			calls := 0
			got, err := LookupModule(t.Context(), root, "example.test/dependency", func(cmd *exec.Cmd) error {
				calls++
				if cmd.Args[1] == command {
					limit := 1 << 20
					if command == "env" {
						limit = 16 << 10
					}
					// io.Copy must not bypass the writer's bound. Even an executor
					// which drops this error cannot make the lookup accept output.
					_, _ = io.Copy(cmd.Stdout, strings.NewReader(strings.Repeat("private-output", limit/14+2)))
				}
				return nil
			})
			wantCalls := 1
			if command == "list" {
				wantCalls = 2
			}
			if err == nil || !strings.Contains(err.Error(), "exceeds") || strings.Contains(err.Error(), "private-output") || got != (ModuleSource{}) || calls != wantCalls {
				t.Fatalf("oversized %s output: selection=%#v, calls=%d, err=%v", command, got, calls, err)
			}
		})
	}
}

func TestLookupModuleUsesRealLocalReplacementWithoutChangingApplication(t *testing.T) {
	parent := t.TempDir()
	root, source := filepath.Join(parent, "app"), filepath.Join(parent, "dependency")
	for _, dir := range []string{root, source} {
		if err := os.Mkdir(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	appMod := []byte("module example.test/app\n\ngo 1.26.11\n\nrequire example.test/dependency v1.2.3\nreplace example.test/dependency => ../dependency\n")
	for file, raw := range map[string][]byte{
		filepath.Join(root, "go.mod"):    appMod,
		filepath.Join(source, "go.mod"):  []byte("module example.test/dependency\n\ngo 1.26.11\n"),
		filepath.Join(parent, "go.work"): []byte("invalid workspace which the lookup must ignore\n"),
	} {
		if err := os.WriteFile(file, raw, 0644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOSUMDB", "off")
	t.Setenv("GOFLAGS", "-p=2")
	got, err := LookupModule(t.Context(), root, "example.test/dependency", nil)
	if err != nil || got.Path != "example.test/dependency" || got.Version != "v1.2.3" || got.Dir != source || got.ReplacementPath != "../dependency" || got.ReplacementVersion != "" {
		t.Fatalf("actual selected replacement = %#v, %v", got, err)
	}
	after, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil || string(after) != string(appMod) {
		t.Fatalf("lookup changed application go.mod: %q, %v", after, err)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 || entries[0].Name() != "go.mod" {
		t.Fatalf("lookup created application files: %v, %v", entries, err)
	}
}
