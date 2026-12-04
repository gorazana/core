package apppackages

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/module"
)

func TestManagedUpgradeCapturesMissingOldFactsBeforeAcquisition(t *testing.T) {
	f := newPackageFixture(t)
	path := f.source("github.com/acme/inventory", "inventory", "")
	if err := Add(f.options(), []string{path}); err != nil {
		t.Fatal(err)
	}
	old := f.lock()
	entry := old.Modules["inventory"]
	entry.Observed = nil
	old.Modules["inventory"] = entry
	if err := writeJSON(f.app, "modules.lock.json", old); err != nil {
		t.Fatal(err)
	}
	oldMod, err := os.ReadFile(filepath.Join(f.app, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	f.calls = nil
	var calls int
	f.observed = func(catalogue.Lock) ([]module.Observation, error) {
		calls++
		points := map[string][]string{"widgets.keys": {"shared.kept", "old.actual"}, "core.migrations.scoped": {"parent", "child"}}
		current, err := os.ReadFile(filepath.Join(f.app, "go.mod"))
		if err != nil {
			t.Fatal(err)
		}
		if calls == 1 && !slices.Equal(oldMod, current) {
			t.Fatal("missing old observation captured after acquisition")
		}
		if calls == 2 {
			points = map[string][]string{"widgets.keys": {"new.actual", "shared.kept"}, "core.migrations.scoped": {"child", "new"}}
		}
		return []module.Observation{{Module: "inventory", Points: points}}, nil
	}
	if err := Add(observedVersionUpgrade(t, f, path), []string{path}); err != nil {
		t.Fatal(err)
	}
	after := f.lock()
	got := after.Modules["inventory"].Observed
	left := after.Retired["inventory"]
	if calls != 2 || got == nil || !slices.Equal(got.Names, []string{"new.actual", "shared.kept"}) || !slices.Equal(got.Migrations.Tenant, []string{"child", "new"}) ||
		!left.Leftover || !slices.Equal(left.Names, []string{"old.actual"}) || !slices.Equal(left.Migrations.Tenant, []string{"parent"}) || len(left.Tables.Installation) != 0 {
		t.Fatalf("calls=%d observed=%#v leftover=%#v", calls, got, left)
	}
}

func TestManagedCaptureFailureRestoresFilesAndNeverMigrates(t *testing.T) {
	for _, scenario := range []string{"install", "upgrade", "legacy remove", "legacy upgrade"} {
		t.Run(scenario, func(t *testing.T) {
			f := newPackageFixture(t)
			path := f.source("github.com/acme/inventory", "inventory", "")
			if scenario != "install" {
				if err := Add(f.options(), []string{path}); err != nil {
					t.Fatal(err)
				}
				if strings.HasPrefix(scenario, "legacy") {
					lock := f.lock()
					entry := lock.Modules["inventory"]
					entry.Observed = nil
					lock.Modules["inventory"] = entry
					if err := writeJSON(f.app, "modules.lock.json", lock); err != nil {
						t.Fatal(err)
					}
				}
			}
			before, err := hashTree(f.app)
			if err != nil {
				t.Fatal(err)
			}
			migrations := f.migrations
			f.calls = nil
			f.observed = func(catalogue.Lock) ([]module.Observation, error) { return nil, errors.New("capture failed") }
			if scenario == "legacy remove" {
				err = Remove(f.options(), []string{"inventory"})
			} else {
				opts := f.options()
				if scenario != "install" {
					opts = observedVersionUpgrade(t, f, path)
				}
				err = Add(opts, []string{path})
			}
			if err == nil || !strings.Contains(err.Error(), "module:describe") {
				t.Fatalf("expected capture failure: %v", err)
			}
			after, err := hashTree(f.app)
			if err != nil || !reflect.DeepEqual(before, after) || f.migrations != migrations {
				t.Fatalf("source or operational state changed: %v", err)
			}
			if strings.HasPrefix(scenario, "legacy") && indexCall(f.calls, "npm run types") >= 0 {
				t.Fatal("publication advanced before missing facts could be proved")
			}
		})
	}
}

func TestManagedRemovalCapturesSourceOfExistingLock(t *testing.T) {
	f := newPackageFixture(t)
	path := f.source("github.com/acme/inventory", "inventory", "")
	if err := Add(f.options(), []string{path}); err != nil {
		t.Fatal(err)
	}
	lock := f.lock()
	entry := lock.Modules["inventory"]
	entry.Observed = nil
	lock.Modules["inventory"] = entry
	if err := writeJSON(f.app, "modules.lock.json", lock); err != nil {
		t.Fatal(err)
	}
	f.observed = func(catalogue.Lock) ([]module.Observation, error) {
		if _, err := os.Stat(filepath.Join(f.app, "modules/inventory/module.go")); err != nil {
			t.Fatal("source removed before capture")
		}
		return []module.Observation{{Module: "inventory", Points: map[string][]string{"old.point": {"registered.foreign"}}}}, nil
	}
	if err := Remove(f.options(), []string{"inventory"}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.lock().Retired["inventory"].Names, []string{"registered.foreign"}) {
		t.Fatal("uncaptured lock did not retire actual names")
	}
}

func TestAddingAnotherModuleDoesNotTurnSelectionDriftIntoLeftovers(t *testing.T) {
	f := newPackageFixture(t)
	original := f.source("github.com/acme/alpha", "alpha", "")
	added := f.source("github.com/acme/beta", "beta", "")
	f.observed = func(lock catalogue.Lock) ([]module.Observation, error) {
		if _, ok := lock.Modules["beta"]; ok {
			return []module.Observation{{Module: "alpha", Points: map[string][]string{}}, {Module: "beta", Points: map[string][]string{"sample.point": {"selected.name"}}}}, nil
		}
		return []module.Observation{{Module: "alpha", Points: map[string][]string{"sample.point": {"selected.name"}}}}, nil
	}
	if err := Add(f.options(), []string{original}); err != nil {
		t.Fatal(err)
	}
	before := f.lock().Modules["alpha"]
	if err := Add(f.options(), []string{added}); err != nil {
		t.Fatal(err)
	}
	lock := f.lock()
	if _, exists := lock.Retired["alpha"]; exists || !reflect.DeepEqual(lock.Modules["alpha"], before) {
		t.Fatalf("an unchanged module's selection drift became purge authority: %#v", lock)
	}
}

// Staging go get selects the offered update only through its private modfile.
// The original go.mod still resolves the old version until commit.
func observedVersionUpgrade(t *testing.T, f *packageFixture, path string) Options {
	t.Helper()
	old := f.selected[path]
	next := old
	next.Version = "v0.2.0"
	f.available[path] = next
	before, err := os.ReadFile(filepath.Join(f.app, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	options := f.options()
	options.Run = func(cmd *exec.Cmd) error {
		if len(cmd.Args) == 5 && strings.Join(cmd.Args[1:], " ") == "list -m -json "+path && !strings.Contains(commandEnvValue(cmd, "GOFLAGS"), "-modfile=") {
			current, err := os.ReadFile(filepath.Join(f.app, "go.mod"))
			if err != nil {
				return err
			}
			if slices.Equal(current, before) {
				return json.NewEncoder(cmd.Stdout).Encode(old)
			}
		}
		return f.run(cmd)
	}
	return options
}
