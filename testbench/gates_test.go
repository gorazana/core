package testbench

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func gateFixture(t *testing.T) (string, localPackage) {
	t.Helper()
	app, source := t.TempDir(), t.TempDir()
	put(t, source, "go.mod", "module example.com/access\n")
	put(t, source, "module.go", "package access\n")
	put(t, source, "module.json", `{"key":"access","defaultGroup":"identity","package":"example.com/access","requires":{"modules":[]}}`)
	put(t, source, "_testbench/feature/check_test.go", "package feature\nimport _ \"app/bootstrap\"\n")
	p, err := readPackage(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := linkPackage(app, p); err != nil {
		t.Fatal(err)
	}
	composition, err := register([]byte(bare), p.mod, p.Key, p.name)
	if err != nil {
		t.Fatal(err)
	}
	put(t, app, "bootstrap/modules.go", string(composition))
	put(t, app, "go.mod", "module example.com/bench\nrequire "+p.mod+" v0.0.0\nreplace "+p.mod+" => "+fmt.Sprintf("%q", p.dir)+"\n")
	benchLinkedLockFixture(t, app)
	put(t, app, "tests/packages/access/keep.txt", "previous copied tests")
	return app, p
}

func effectiveEnv(env []string, name string) string {
	for i := len(env) - 1; i >= 0; i-- {
		if value, ok := strings.CutPrefix(env[i], name+"="); ok {
			return value
		}
	}
	return ""
}

// Keep gate-order assertions about the requested tool while checking that
// Windows frontend tools retain the required noninteractive command shim.
func gateArguments(t *testing.T, cmd *exec.Cmd) []string {
	t.Helper()
	args := cmd.Args
	if runtime.GOOS == "windows" {
		if len(args) > 0 && args[0] == "cmd.exe" {
			if len(args) < 5 || !slices.Equal(args[:4], []string{"cmd.exe", "/d", "/v:off", "/c"}) || !slices.Contains([]string{"npm", "pnpm", "npx"}, args[4]) {
				t.Fatalf("unexpected frontend command shim: %q", args)
			}
			return args[4:]
		}
		if len(args) > 0 && slices.Contains([]string{"npm", "pnpm", "npx"}, args[0]) {
			t.Fatalf("frontend tool bypassed the Windows command shim: %q", args)
		}
	}
	return args
}

func TestTestPackagePreparesFreshAssetsBeforeAllGates(t *testing.T) {
	t.Setenv("GOWORK", filepath.Join(t.TempDir(), "outer.work"))
	t.Setenv("TESTBENCH_WORKERS", "")
	app, p := gateFixture(t)
	put(t, p.dir, "resources/js/current.ts", "export const changedAfterAdd = true\n")
	var calls []string
	err := testPackage(app, p.dir, func(cmd *exec.Cmd) error {
		if cmd.Dir != app || effectiveEnv(cmd.Env, "GOWORK") != "off" {
			t.Fatalf("command escaped app/workspace: %q in %s", cmd.Args, cmd.Dir)
		}
		if slices.Equal(cmd.Args, []string{"go", "env", "GOFLAGS"}) {
			return nil
		}
		label := strings.Join(gateArguments(t, cmd), " ")
		calls = append(calls, label)
		if label == "npm run types" {
			if got := get(t, app, "modules/identity/access/resources/js/current.ts"); !strings.Contains(got, "changedAfterAdd") {
				t.Fatal("preparation cannot see current checkout source")
			}
			for _, file := range []string{"vitest.setup.ts", "public/site.webmanifest"} {
				if _, err := os.Stat(filepath.Join(app, file)); err != nil {
					t.Fatalf("missing required asset before frontend preparation: %s: %v", file, err)
				}
			}
		}
		if label == "npm run build" {
			put(t, app, "public/build/manifest.json", `{"built":true}`)
		}
		if cmd.Args[0] == "go" {
			if _, err := os.Stat(filepath.Join(app, "public/build/manifest.json")); err != nil {
				t.Fatal("Go gate ran without production frontend assets")
			}
		}
		if label == "go test -count=1 ./tests/packages/access/..." {
			if got := get(t, app, "tests/packages/access/feature/check_test.go"); !strings.Contains(got, `"example.com/bench/bootstrap"`) {
				t.Fatalf("feature gate used stale or unrevised tests: %s", got)
			}
			if _, err := os.Stat(filepath.Join(app, "tests/packages/access/keep.txt")); !os.IsNotExist(err) {
				t.Fatal("feature gate retained stale copied tests")
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"npm run types", "npm run glyphs", "npm run build",
		"go vet example.com/access/...", "go test -count=1 example.com/access/...",
		"go test -count=1 ./tests/packages/access/...",
		"npx vitest run modules/identity/access --exclude **/.testbench/** --maxWorkers=2 --minWorkers=1",
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("gates = %q, want %q", calls, want)
	}
	if got := get(t, p.dir, "_testbench/feature/check_test.go"); !strings.Contains(got, `"app/bootstrap"`) {
		t.Fatal("test gate modified package source")
	}
}

func TestTestPackageRejectsDivergentGoSelectionBeforePreparation(t *testing.T) {
	for _, scenario := range []string{"not required", "missing replace", "remote replace", "versioned replace", "extra version override", "another checkout", "missing descriptor", "another linked checkout"} {
		t.Run(scenario, func(t *testing.T) {
			app, p := gateFixture(t)
			other := t.TempDir()
			mod := "module example.com/bench\nrequire " + p.mod + " v0.0.0\n"
			replace := "replace " + p.mod + " => " + fmt.Sprintf("%q", p.dir) + "\n"
			switch scenario {
			case "not required":
				mod = "module example.com/bench\n"
			case "missing replace":
				replace = ""
			case "remote replace":
				replace = "replace " + p.mod + " => example.com/remote v0.1.0\n"
			case "versioned replace":
				replace = "replace " + p.mod + " v0.0.0 => " + fmt.Sprintf("%q", p.dir) + "\n"
			case "extra version override":
				replace += "replace " + p.mod + " v0.1.0 => " + fmt.Sprintf("%q", other) + "\n"
			case "another checkout":
				replace = "replace " + p.mod + " => " + fmt.Sprintf("%q", other) + "\n"
			case "missing descriptor":
				put(t, app, "bootstrap/modules.go", bare)
			case "another linked checkout":
				link := filepath.Join(app, "modules", p.Group, p.Key)
				if err := os.Remove(link); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(other, link); err != nil {
					t.Fatal(err)
				}
			}
			put(t, app, "go.mod", mod+replace)
			err := testPackage(app, p.dir, func(cmd *exec.Cmd) error {
				t.Fatalf("rejected checkout executed %q", cmd.Args)
				return nil
			})
			if err == nil {
				t.Fatal("accepted a gate that can test a different or inactive checkout")
			}
			if got := get(t, app, "tests/packages/access/keep.txt"); got != "previous copied tests" {
				t.Fatal("rejected checkout replaced feature tests")
			}
			if _, err := os.Stat(filepath.Join(app, "vitest.setup.ts")); !os.IsNotExist(err) {
				t.Fatal("rejected checkout prepared assets")
			}
		})
	}
}

func TestTestPackageAcceptsRelativeReplacementAndCheckoutAlias(t *testing.T) {
	t.Setenv("TESTBENCH_WORKERS", "6")
	app, p := gateFixture(t)
	relative, err := filepath.Rel(app, p.dir)
	if err != nil {
		t.Fatal(err)
	}
	put(t, app, "go.mod", "module example.com/bench\nrequire "+p.mod+" v0.0.0\nreplace (\n"+p.mod+" => "+fmt.Sprintf("%q", relative)+"\n)\n")
	alias := filepath.Join(t.TempDir(), "checkout alias")
	if err := os.Symlink(p.dir, alias); err != nil {
		t.Fatal(err)
	}
	vitest := false
	if err := testPackage(app, alias, func(cmd *exec.Cmd) error {
		args := gateArguments(t, cmd)
		if args[0] == "npx" {
			vitest = true
			if !slices.Contains(args, "--maxWorkers=6") || !slices.Contains(args, "--minWorkers=1") {
				t.Fatalf("worker override ignored: %q", cmd.Args)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !vitest {
		t.Fatal("the React gate did not run")
	}
}

func TestTestPackageBuildFailureStopsGoAndFeatureReplacement(t *testing.T) {
	app, p := gateFixture(t)
	failure := errors.New("frontend build failed")
	err := testPackage(app, p.dir, func(cmd *exec.Cmd) error {
		if slices.Equal(cmd.Args, []string{"go", "env", "GOFLAGS"}) {
			return nil
		}
		args := gateArguments(t, cmd)
		if args[0] != "npm" {
			t.Fatalf("gate ran after failed frontend build: %q", cmd.Args)
		}
		if slices.Equal(args, []string{"npm", "run", "build"}) {
			return failure
		}
		return nil
	})
	if !errors.Is(err, failure) {
		t.Fatalf("build failure lost: %v", err)
	}
	if got := get(t, app, "tests/packages/access/keep.txt"); got != "previous copied tests" {
		t.Fatal("failed build changed copied feature tests")
	}
}

func TestServeUsesTheSameFrontendPreparationAndIsolatedGoEnvironment(t *testing.T) {
	t.Setenv("GOWORK", filepath.Join(t.TempDir(), "outer.work"))
	t.Setenv("APP_HOST", "0.0.0.0")
	t.Setenv("APP_PORT", "3012")
	app := t.TempDir()
	var calls []string
	if err := serve(app, func(cmd *exec.Cmd) error {
		if slices.Equal(cmd.Args, []string{"go", "env", "GOFLAGS"}) {
			return nil
		}
		calls = append(calls, strings.Join(gateArguments(t, cmd), " "))
		if effectiveEnv(cmd.Env, "GOWORK") != "off" {
			t.Fatalf("serve inherited an outer workspace: %q", cmd.Args)
		}
		if cmd.Args[0] == "go" && (effectiveEnv(cmd.Env, "APP_HOST") != "127.0.0.1" || effectiveEnv(cmd.Env, "APP_PORT") != "3012") {
			t.Fatal("serve lost its loopback address or requested port")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"npm run types", "npm run glyphs", "npm run build", "go run ."}; !reflect.DeepEqual(calls, want) {
		t.Fatalf("serve = %q, want %q", calls, want)
	}
}
