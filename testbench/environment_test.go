package testbench

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestBenchRejectsSourceRedirectingFlagsBeforePreparationOrMutation(t *testing.T) {
	for _, operation := range []string{"test", "add", "serve"} {
		for _, source := range []string{"environment", "saved go env"} {
			for _, flag := range []string{"-modfile=/another/go.mod", "-overlay=/another/overlay.json", "-mod=vendor"} {
				t.Run(operation+"/"+source+"/"+strings.SplitN(flag, "=", 2)[0], func(t *testing.T) {
					t.Setenv("GOFLAGS", "")
					if source == "environment" {
						t.Setenv("GOFLAGS", flag)
					}
					app, p := gateFixture(t)
					before := get(t, app, "bootstrap/modules.go")
					execute := func(cmd *exec.Cmd) error {
						if !slices.Equal(cmd.Args, []string{"go", "env", "GOFLAGS"}) {
							t.Fatalf("source-redirecting flags reached %q", cmd.Args)
						}
						if effectiveEnv(cmd.Env, "GOWORK") != "off" || effectiveEnv(cmd.Env, "GOTOOLCHAIN") != "local" {
							t.Fatal("flag inspection escaped its local environment")
						}
						fmt.Fprintln(cmd.Stdout, flag)
						return nil
					}
					var err error
					switch operation {
					case "test":
						err = testPackage(app, p.dir, execute)
					case "add":
						err = addPackages(app, []string{p.dir}, execute)
					case "serve":
						err = serve(app, execute)
					}
					if err == nil || !strings.Contains(err.Error(), strings.SplitN(flag, "=", 2)[0]) {
						t.Fatalf("redirecting flag accepted or unexplained: %v", err)
					}
					if get(t, app, "bootstrap/modules.go") != before || get(t, app, "tests/packages/access/keep.txt") != "previous copied tests" {
						t.Fatal("rejected flags changed application composition or feature tests")
					}
					if _, err := os.Stat(filepath.Join(app, "vitest.setup.ts")); !os.IsNotExist(err) {
						t.Fatal("rejected flags prepared assets")
					}
				})
			}
		}
	}
}

func TestBenchPinsCheckedFlagsForGoAndNpmChildren(t *testing.T) {
	for _, saved := range []string{"-tags=bench -trimpath", ""} {
		t.Run(map[bool]string{true: "saved flags", false: "empty flags"}[saved != ""], func(t *testing.T) {
			t.Setenv("GOFLAGS", "")
			app, p := gateFixture(t)
			children := 0
			if err := testPackage(app, p.dir, func(cmd *exec.Cmd) error {
				if slices.Equal(cmd.Args, []string{"go", "env", "GOFLAGS"}) {
					fmt.Fprintln(cmd.Stdout, saved)
					// A later environment change must not alter the checked selection.
					t.Setenv("GOFLAGS", "-modfile=/changed/after/inspection.mod")
					return nil
				}
				children++
				want := saved
				if want == "" {
					want = " " // an empty value would re-enable a saved go env setting
				}
				if got := effectiveEnv(cmd.Env, "GOFLAGS"); got != want || effectiveEnv(cmd.Env, "GOWORK") != "off" {
					t.Fatalf("%q lost checked Go environment: GOFLAGS=%q", cmd.Args, got)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if children == 0 {
				t.Fatal("no package gates ran")
			}
		})
	}
}

func TestBenchRejectsAutomaticVendoringBeforePreparation(t *testing.T) {
	t.Setenv("GOFLAGS", "")
	for _, operation := range []string{"test", "add", "serve"} {
		t.Run(operation, func(t *testing.T) {
			app, p := gateFixture(t)
			put(t, app, "go.mod", strings.Replace(get(t, app, "go.mod"), "module example.com/bench\n", "module example.com/bench\ngo 1.26.11\n", 1))
			put(t, app, "vendor/modules.txt", "# example.com/access v0.0.0 => "+p.dir+"\n## explicit\nexample.com/access\n")
			put(t, app, "vendor/example.com/access/old.go", "package access\n// Stale source without checkout tests.\n")
			before := get(t, app, "bootstrap/modules.go")
			execute := func(cmd *exec.Cmd) error {
				t.Fatalf("automatic vendoring reached %q", cmd.Args)
				return nil
			}
			var err error
			switch operation {
			case "test":
				err = testPackage(app, p.dir, execute)
			case "add":
				err = addPackages(app, []string{p.dir}, execute)
			case "serve":
				err = serve(app, execute)
			}
			if err == nil || !strings.Contains(err.Error(), "vendor") {
				t.Fatalf("vendored source could replace the selected checkout: %v", err)
			}
			if get(t, app, "bootstrap/modules.go") != before || get(t, app, "tests/packages/access/keep.txt") != "previous copied tests" {
				t.Fatal("rejected vendor tree changed composition or copied tests")
			}
			if _, err := os.Stat(filepath.Join(app, "vitest.setup.ts")); !os.IsNotExist(err) {
				t.Fatal("rejected vendor tree prepared assets")
			}
		})
	}
}
