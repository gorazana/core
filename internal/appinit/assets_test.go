package appinit

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/gorazana/core"
)

func lastEnvValue(env []string, name string) string {
	for i := len(env) - 1; i >= 0; i-- {
		if value, ok := strings.CutPrefix(env[i], name+"="); ok {
			return value
		}
	}
	return ""
}

func TestCreateTestbenchDisablesOuterWorkspaceForEveryChild(t *testing.T) {
	outer := filepath.Join(t.TempDir(), "outer.work")
	t.Setenv("GOWORK", outer)
	for _, bench := range []bool{true, false} {
		t.Run(map[bool]string{true: "testbench", false: "ordinary app"}[bench], func(t *testing.T) {
			app := filepath.Join(t.TempDir(), "app")
			var calls []string
			fake := fakeTools(t, app, &calls, "")
			if err := create(Options{Dir: app, Version: "v0.1.0", Testbench: bench}, func(cmd *exec.Cmd) error {
				want := outer
				if bench {
					want = "off"
				}
				if got := lastEnvValue(cmd.Env, "GOWORK"); got != want {
					t.Fatalf("%q uses GOWORK=%q, want %q", cmd.Args, got, want)
				}
				return fake(cmd)
			}); err != nil {
				t.Fatal(err)
			}
			if bench {
				for _, name := range []string{"vitest.setup.ts", "public/site.webmanifest"} {
					if _, err := os.Stat(filepath.Join(app, name)); err != nil {
						t.Fatalf("old core installation was not repaired: %s: %v", name, err)
					}
				}
			}
		})
	}
}

func TestEnsureTestbenchAssetsUsesCanonicalTemplatesAndPreservesHostFiles(t *testing.T) {
	app := t.TempDir()
	if err := EnsureTestbenchAssets(app); err != nil {
		t.Fatal(err)
	}
	want, err := core.Stubs.ReadFile("stubs/vitest.setup.ts")
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(app, "vitest.setup.ts"))
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("testbench setup differs from the installer's canonical template: %v", err)
	}
	for _, name := range []string{"vitest.setup.ts", "public/site.webmanifest"} {
		if err := os.WriteFile(filepath.Join(app, name), []byte("host owns "+name), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := EnsureTestbenchAssets(app); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"vitest.setup.ts", "public/site.webmanifest"} {
		if got, err := os.ReadFile(filepath.Join(app, name)); err != nil || string(got) != "host owns "+name {
			t.Fatalf("host-owned %s was changed: %q, %v", name, got, err)
		}
	}
}

func TestEnsureTestbenchAssetsRejectsLinkedTargets(t *testing.T) {
	for _, target := range []string{"vitest.setup.ts", "public", "public/site.webmanifest"} {
		t.Run(target, func(t *testing.T) {
			app, outside := t.TempDir(), t.TempDir()
			if target == "public/site.webmanifest" {
				if err := os.Mkdir(filepath.Join(app, "public"), 0755); err != nil {
					t.Fatal(err)
				}
			}
			linkTo := outside
			if target != "public" {
				linkTo = filepath.Join(outside, "owned.txt")
				if err := os.WriteFile(linkTo, []byte("keep"), 0644); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Symlink(linkTo, filepath.Join(app, target)); err != nil {
				t.Fatal(err)
			}
			if err := EnsureTestbenchAssets(app); err == nil {
				t.Fatal("accepted a linked asset destination")
			}
			if target != "public" {
				if got, err := os.ReadFile(linkTo); err != nil || string(got) != "keep" {
					t.Fatal("changed symlink target")
				}
			} else if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
				t.Fatal("wrote outside the application public directory")
			}
		})
	}
}
