package appupgrade

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/internal/corepublication"
	"github.com/gorazana/core/internal/packageownership"
)

const r36Module = "github.com/gorazana/defender"

func r36Fixture(t *testing.T) (*fixture, services, map[string]string) {
	t.Helper()
	f := setup(t)
	f.target.version = "v0.8.0"
	putCoreManifest(t, f.target)
	legacy, err := os.ReadFile("../upgradepkg/testdata/schema1/published.json")
	if err != nil {
		t.Fatal(err)
	}
	legacy = bytes.Replace(legacy, []byte(`"version": "0.2.0"`), []byte(`"version": "0.4.0"`), 1)
	paths := map[string]string{"module.json": string(legacy), "README.md": "old release\n", "module.go": "package defender\n"}
	hashes := map[string]string{}
	for k, v := range paths {
		put(t, f.root, "modules/identity/access/"+k, v)
		hashes[k] = corepublication.Digest([]byte(v))
	}
	lock, err := catalogue.DecodeLock(strings.NewReader(get(t, f.root, "modules.lock.json")))
	if err != nil {
		t.Fatal(err)
	}
	lock.Modules["access"] = catalogue.LockedModule{Origin: "local", Version: "0.4.0", Group: "identity", InstalledAt: "2026-12-04", Files: maps.Clone(hashes), Source: catalogue.LockSource{URL: "https://" + r36Module, Ref: "v0.4.0"}}
	if err := saveLock(f.root, &lock); err != nil {
		t.Fatal(err)
	}
	state := packageownership.State{Schema: 1, Packages: map[string]packageownership.Record{"access": {ModulePath: r36Module, Version: "v0.4.0", Name: "defender", Group: "identity", Files: maps.Clone(hashes), SourceFiles: maps.Clone(hashes)}}}
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	put(t, f.root, packageownership.Path, string(raw))
	put(t, f.root, "go.mod", goMod(f.previous.version)+"\nrequire "+r36Module+" v0.4.0\n")
	candidate := t.TempDir()
	put(t, candidate, "go.mod", "module "+r36Module+"\n\ngo 1.26.11\n")
	put(t, candidate, "module.go", "package defender\n")
	put(t, candidate, "README.md", "new release\n")
	put(t, candidate, "module.json", `{"schema":2,"key":"access","package":"github.com/gorazana/defender","version":"0.5.0","core":"^0.8","title":"Access","summary":"Access fixture"}`)
	s := services{
		resolve: func(_ context.Context, p, v string) (release, error) {
			if v == f.previous.version {
				return f.previous, nil
			}
			if v == f.target.version {
				return f.target, nil
			}
			return release{}, fmt.Errorf("unexpected release %s", v)
		},
		versions: func(context.Context, string) ([]string, error) {
			return []string{"v0.5.0", "v1.0.0", "v0.6.0-rc.1"}, nil
		},
		packageRelease: func(_ context.Context, p, v string) (release, error) {
			if p != r36Module || v != "v0.5.0" {
				return release{}, fmt.Errorf("unexpected candidate %s@%s", p, v)
			}
			return release{p, v, candidate}, nil
		},
		selection: func(context.Context, string, string) (map[string]string, error) { return nil, nil },
		changelog: func(context.Context, release, release, io.Writer) {},
		observe: func(context.Context, string) (map[string]catalogue.Registrations, error) {
			return map[string]catalogue.Registrations{"access": {ObservedModule: catalogue.ObservedModule{Names: []string{}, Migrations: catalogue.ScopedNames{Installation: []string{}, Tenant: []string{}}}}}, nil
		},
		run: func(_ context.Context, dir string, _ io.Writer, args ...string) error {
			cmd := strings.Join(args, " ")
			f.commands = append(f.commands, cmd)
			if strings.HasPrefix(cmd, "go get ") {
				put(t, dir, "go.mod", goMod(f.target.version)+"\nrequire "+r36Module+" v0.5.0\n")
				put(t, dir, "go.sum", "new sums")
			}
			if cmd == f.fail {
				return fmt.Errorf("injected failure")
			}
			return nil
		},
	}
	return f, s, paths
}
func r36Snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(name string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			v, e := os.Readlink(name)
			files[name] = v
			return e
		}
		b, e := os.ReadFile(name)
		if e != nil {
			return e
		}
		files[name] = corepublication.Digest(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}
func TestR36PlanApplyRollbackAndResume(t *testing.T) {
	for _, mode := range []string{"dry-run", "apply", "local-edit", "rollback", "resume"} {
		t.Run(mode, func(t *testing.T) {
			f, s, _ := r36Fixture(t)
			if mode == "local-edit" {
				put(t, f.root, "modules/identity/access/README.md", "user edit")
			}
			if mode == "rollback" {
				f.fail = "go mod tidy"
			}
			if mode == "resume" {
				f.fail = "go run . artisan modules:apply"
			}
			before := r36Snapshot(t, f.root)
			err := upgrade(context.Background(), Options{Root: f.root, To: f.target.version, DryRun: mode == "dry-run", Out: &f.out}, s)
			if mode == "local-edit" || mode == "rollback" {
				if err == nil {
					t.Fatal("expected refusal")
				}
				if !maps.Equal(before, r36Snapshot(t, f.root)) {
					t.Fatal("refusal changed app")
				}
				return
			}
			if mode == "dry-run" {
				if err != nil {
					t.Fatal(err)
				}
				if !maps.Equal(before, r36Snapshot(t, f.root)) || len(f.commands) != 0 || !strings.Contains(f.out.String(), "access 0.4.0 → 0.5.0 (schema 1 → 2)") {
					t.Fatal(f.out.String())
				}
				return
			}
			if mode == "resume" {
				if err == nil {
					t.Fatal("expected interruption")
				}
				f.commands = nil
				f.fail = ""
				if err := upgrade(context.Background(), Options{Root: f.root, To: f.target.version, Out: &f.out}, s); err != nil {
					t.Fatal(err)
				}
				if len(f.commands) != 1 || f.commands[0] != "go run . artisan modules:apply" {
					t.Fatal(f.commands)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			lock, err := catalogue.DecodeLock(strings.NewReader(get(t, f.root, "modules.lock.json")))
			if err != nil {
				t.Fatal(err)
			}
			state, err := packageownership.Read(f.root)
			if err != nil {
				t.Fatal(err)
			}
			if lock.Modules["access"].Version != "0.5.0" || lock.Modules["access"].Group != "identity" || state.Packages["access"].Version != "v0.5.0" || lock.Publication.Pending != "" || get(t, f.root, "modules/identity/access/README.md") != "new release\n" {
				t.Fatal("publication or lifecycle incorrect")
			}
			for _, cmd := range f.commands {
				if strings.Contains(cmd, "db:seed") {
					t.Fatal("upgrade seeded")
				}
			}
			before = r36Snapshot(t, f.root)
			f.commands = nil
			if err := upgrade(context.Background(), Options{Root: f.root, To: f.target.version, Out: &f.out}, s); err != nil {
				t.Fatal(err)
			}
			if !maps.Equal(before, r36Snapshot(t, f.root)) || len(f.commands) != 0 || !strings.Contains(f.out.String(), "Already current.") {
				t.Fatal("second upgrade not a no-op")
			}
		})
	}
}
func TestR36BlockersWriteNothing(t *testing.T) {
	for _, mode := range []string{"no-release", "wrong-key", "linked-legacy", "capability"} {
		t.Run(mode, func(t *testing.T) {
			f, s, _ := r36Fixture(t)
			switch mode {
			case "no-release":
				s.versions = func(context.Context, string) ([]string, error) { return []string{"v0.6.0-rc.1", "v1.0.0"}, nil }
			case "wrong-key":
				path := "modules/identity/access/module.json"
				put(t, f.root, path, strings.Replace(get(t, f.root, path), `"key": "access"`, `"key": "wrong"`, 1))
			case "linked-legacy":
				lock, err := catalogue.DecodeLock(strings.NewReader(get(t, f.root, "modules.lock.json")))
				if err != nil {
					t.Fatal(err)
				}
				item := lock.Modules["access"]
				item.Origin = "linked"
				item.From = "missing-checkout"
				item.Files = nil
				lock.Modules["access"] = item
				if err := saveLock(f.root, &lock); err != nil {
					t.Fatal(err)
				}
			case "capability":
				s.selection = func(context.Context, string, string) (map[string]string, error) {
					return map[string]string{"access.unknown": "access"}, nil
				}
			}
			before := r36Snapshot(t, f.root)
			err := upgrade(context.Background(), Options{Root: f.root, To: f.target.version, Out: &f.out}, s)
			if err == nil || len(f.commands) != 0 || !maps.Equal(before, r36Snapshot(t, f.root)) {
				t.Fatalf("%s: %v / %v", mode, err, f.commands)
			}
		})
	}
}
