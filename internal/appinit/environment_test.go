package appinit

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCreateTestbenchRejectsRedirectingFlagsBeforeCreatingDirectory(t *testing.T) {
	for _, source := range []string{"environment", "saved go env"} {
		for _, flag := range []string{"-modfile=/another/go.mod", "-overlay=/another/overlay.json", "-mod=vendor"} {
			t.Run(source+"/"+strings.SplitN(flag, "=", 2)[0], func(t *testing.T) {
				t.Setenv("GOFLAGS", "")
				if source == "environment" {
					t.Setenv("GOFLAGS", flag)
				}
				app := filepath.Join(t.TempDir(), "app")
				err := create(Options{Dir: app, Testbench: true}, func(cmd *exec.Cmd) error {
					if !slices.Equal(cmd.Args, []string{"go", "env", "GOFLAGS"}) {
						t.Fatalf("redirecting flags reached %q", cmd.Args)
					}
					fmt.Fprintln(cmd.Stdout, flag)
					return nil
				})
				if err == nil || !strings.Contains(err.Error(), strings.SplitN(flag, "=", 2)[0]) {
					t.Fatalf("redirecting flags accepted or unexplained: %v", err)
				}
				if _, err := os.Stat(app); !os.IsNotExist(err) {
					t.Fatal("rejected flags reserved an application directory")
				}
			})
		}
	}
}

func TestCreateTestbenchPinsEffectiveFlagsForEveryChild(t *testing.T) {
	t.Setenv("GOFLAGS", "")
	t.Setenv("GOWORK", "/outer/workspace.work")
	app := filepath.Join(t.TempDir(), "app")
	var calls []string
	fake := fakeTools(t, app, &calls, "")
	if err := create(Options{Dir: app, Version: "v0.1.0", Testbench: true}, func(cmd *exec.Cmd) error {
		if slices.Equal(cmd.Args, []string{"go", "env", "GOFLAGS"}) {
			fmt.Fprintln(cmd.Stdout, "-tags=bench -trimpath")
			return nil
		}
		if lastEnvValue(cmd.Env, "GOFLAGS") != "-tags=bench -trimpath" || lastEnvValue(cmd.Env, "GOWORK") != "off" {
			t.Fatalf("child %q lost checked Go environment", cmd.Args)
		}
		return fake(cmd)
	}); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("GOFLAGS") != "" || os.Getenv("GOWORK") != "/outer/workspace.work" {
		t.Fatal("testbench changed the caller's process environment")
	}
}
