package testbench

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/gorazana/core/internal/apppackages"
	"github.com/gorazana/core/module/manifest"
	"golang.org/x/mod/modfile"
)

func benchApplicationFixture(t *testing.T, appModule string) string {
	t.Helper()
	app, core := t.TempDir(), t.TempDir()
	put(t, core, "go.mod", "module github.com/gorazana/core\n\ngo 1.26.11\n")
	put(t, core, "providers/module.json", `{"schema":2,"key":"core","package":"github.com/gorazana/core","version":"0.8.0","core":"=0.8.0","title":"Core","summary":"Selected test source"}`)
	put(t, app, "go.mod", "module "+appModule+"\n\ngo 1.26.11\n\nrequire github.com/gorazana/core v0.8.0\nreplace github.com/gorazana/core => "+fmt.Sprintf("%q", core)+"\n")
	benchLinkedLockFixture(t, app)
	put(t, app, "bootstrap/modules.go", bare)
	return app
}

func benchSourceFixture(t *testing.T, key string, provides []manifest.Capability, requires []manifest.Requirement) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	declaration := manifest.Manifest{Schema: 2, Key: key, Package: "example.com/" + key, Version: "1.0.0", Core: "^0.8.0", Title: key, Summary: "Explicit test checkout", Provides: provides, Requires: requires}
	raw, err := json.Marshal(declaration)
	if err != nil {
		t.Fatal(err)
	}
	put(t, dir, "module.json", string(raw))
	put(t, dir, "module.go", "package "+key+"\n")
	put(t, dir, "go.mod", "module "+declaration.Package+"\n\ngo 1.26.11\n")
	return dir
}

// Only Go's read-only selection and local go.mod edits run for real. Build,
// installation, generation and migration commands remain the caller's seam.
func benchExecutor(t *testing.T, next executor) executor {
	t.Helper()
	return func(cmd *exec.Cmd) error {
		if effectiveEnv(cmd.Env, "GOWORK") != "off" {
			t.Fatalf("bench command inherited a workspace: %q", cmd.Args)
		}
		if slices.Equal(cmd.Args, []string{"go", "env", "GOFLAGS"}) || slices.Equal(cmd.Args, []string{"go", "list", "-m", "-json", "-mod=readonly", manifest.CorePackage}) {
			return cmd.Run()
		}
		if next != nil {
			if err := next(cmd); err != nil {
				return err
			}
		}
		if len(cmd.Args) >= 3 && slices.Equal(cmd.Args[:3], []string{"go", "mod", "edit"}) {
			return cmd.Run()
		}
		return nil
	}
}

// Existing placement is an application/lock fact, never source defaultGroup.
func benchInstallFixture(t *testing.T, app, dir, group string) localPackage {
	t.Helper()
	source, err := readPackageSource(dir)
	if err != nil {
		t.Fatal(err)
	}
	p := localPackage{packageSource: source, localGroup: group}
	if err := linkPackage(app, p); err != nil {
		t.Fatal(err)
	}
	updated, err := apppackages.Register([]byte(get(t, app, "bootstrap/modules.go")), p.mod, p.Key, p.name)
	if err != nil {
		t.Fatal(err)
	}
	put(t, app, "bootstrap/modules.go", string(updated))
	appModule, err := modulePath(app)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := readBenchLinkedLock(app, appModule)
	if err != nil {
		t.Fatal(err)
	}
	if err := lock.record(app, p); err != nil {
		t.Fatal(err)
	}
	if err := lock.write(); err != nil {
		t.Fatal(err)
	}
	goMod, err := modfile.Parse("go.mod", []byte(get(t, app, "go.mod")), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := goMod.AddRequire(p.mod, "v0.0.0"); err != nil {
		t.Fatal(err)
	}
	if err := goMod.AddReplace(p.mod, "", p.dir, ""); err != nil {
		t.Fatal(err)
	}
	raw, err := goMod.Format()
	if err != nil {
		t.Fatal(err)
	}
	put(t, app, "go.mod", string(raw))
	return p
}
