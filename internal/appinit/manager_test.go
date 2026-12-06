package appinit

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gorazana/core/internal/packagemanager"
)

func TestApplicationCommandUsesDeclaredManager(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(`{"packageManager":"pnpm@10.11.0"}`), 0644); err != nil {
		t.Fatal(err)
	}
	cmd := Command(root, "npm", "run", "build")
	want := packagemanager.Argv("pnpm", "run", "build")
	if !slices.Equal(cmd.Args, want) {
		t.Fatalf("app selected pnpm, got %q; want %q", cmd.Args, want)
	}
	cmd = Command(root, "npm", "ci", "--no-audit", "--no-fund")
	want = packagemanager.Argv("pnpm", "install", "--frozen-lockfile")
	if !slices.Equal(cmd.Args, want) {
		t.Fatalf("frozen install got %q; want %q", cmd.Args, want)
	}
}

func TestCreateRejectsUnsupportedManagerBeforeToolsOrFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app")
	calls := 0
	err := create(Options{Dir: dir, PackageManager: "bun@1.0.0"}, func(*exec.Cmd) error { calls++; return errors.New("tool should not run") })
	if err == nil || calls != 0 {
		t.Fatalf("unsupported manager: calls=%d err=%v", calls, err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("unsupported manager created app: %v", err)
	}
}

func TestCreateRecordsManagerAndFrozenCI(t *testing.T) {
	for _, declaration := range []string{"npm@10.9.2", "pnpm@10.11.0", "pnpm@11.25.0"} {
		t.Run(declaration, func(t *testing.T) {
			app := filepath.Join(t.TempDir(), "app")
			var calls []string
			fake := fakeTools(t, app, &calls, "")
			err := create(Options{Dir: app, Version: "v0.6.0", PackageManager: declaration, SkipFrontend: true}, func(cmd *exec.Cmd) error {
				if err := fake(cmd); err != nil {
					return err
				}
				args := fixtureArgs(cmd.Args)
				if strings.Contains(strings.Join(args, " "), " install ") {
					for name, content := range map[string]string{
						"package.json":      `{"name":"fixture","scripts":{},"overrides":{"minimatch@^10":"^11.0.1"}}`,
						"package-lock.json": `{"lockfileVersion":3}`,
					} {
						if err := os.WriteFile(filepath.Join(app, name), []byte(content), 0644); err != nil {
							return err
						}
					}
				}
				if len(args) > 1 && args[0] == "pnpm" && args[1] == "import" {
					return os.WriteFile(filepath.Join(app, "pnpm-lock.yaml"), []byte("lockfileVersion: '9.0'\n"), 0644)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			manager, _, _ := strings.Cut(declaration, "@")
			workflow, err := os.ReadFile(filepath.Join(app, ".github", "workflows", "gorazana.yml"))
			if err != nil {
				t.Fatalf("new app has no manager-aware CI: %v", err)
			}
			lock := "package-lock.json"
			if manager == "pnpm" {
				lock = "pnpm-lock.yaml"
				if _, err := os.Stat(filepath.Join(app, "package-lock.json")); !os.IsNotExist(err) {
					t.Fatalf("pnpm app retains npm lockfile: %v", err)
				}
			}
			for _, want := range []string{declaration, "cache: " + manager, "cache-dependency-path: " + lock, strings.Join(append([]string{manager}, packagemanager.InstallArgs(manager)...), " ")} {
				if !strings.Contains(string(workflow), want) {
					t.Fatalf("workflow does not use %q:\n%s", want, workflow)
				}
			}
			if _, err := os.Stat(filepath.Join(app, lock)); err != nil {
				t.Fatal(err)
			}
			assertGorazanaReadme(t, app, manager)
		})
	}
}
