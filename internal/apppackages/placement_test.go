package apppackages

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/internal/packageownership"
)

func TestFirstInstallPlacementAndExplicitGroup(t *testing.T) {
	for _, group := range []string{"", "records"} {
		t.Run("group="+group, func(t *testing.T) {
			f := newPackageFixture(t)
			first := f.source("example.test/alpha", "alpha", "")
			second := f.source("example.test/beta", "beta", "")
			before := map[string][]byte{}
			for _, modulePath := range []string{first, second} {
				raw, err := os.ReadFile(filepath.Join(f.available[modulePath].Dir, "module.json"))
				if err != nil {
					t.Fatal(err)
				}
				before[modulePath] = raw
			}
			options := f.options()
			options.Group = group
			if err := Add(options, []string{first, second}); err != nil {
				t.Fatal(err)
			}
			state, err := packageownership.Read(f.app)
			if err != nil {
				t.Fatal(err)
			}
			lock := f.lock()
			for _, key := range []string{"alpha", "beta"} {
				record := state.Packages[key]
				if record.Group != group || lock.Modules[key].Group != group {
					t.Fatalf("%s placement disagrees: %#v, %#v", key, record, lock.Modules[key])
				}
				published, err := os.ReadFile(filepath.Join(f.app, "modules", group, key, "module.json"))
				if err != nil || !bytes.Equal(published, before[record.ModulePath]) {
					t.Fatalf("%s publication changed source manifest bytes: %v", key, err)
				}
			}
			// Repeated add with no flag preserves the recorded placement.
			if err := Add(f.options(), []string{first}); err != nil {
				t.Fatal(err)
			}
			if got := f.lock().Modules["alpha"].Group; got != group {
				t.Fatalf("repeated add moved group to %q", got)
			}
			beforeTree, err := hashTree(f.app)
			if err != nil {
				t.Fatal(err)
			}
			options.Group = "another"
			f.calls = nil
			if err := Add(options, []string{first}); err == nil || !strings.Contains(err.Error(), "module:move alpha") {
				t.Fatalf("installed group flag was not refused with move advice: %v", err)
			}
			afterTree, err := hashTree(f.app)
			if err != nil || !reflect.DeepEqual(beforeTree, afterTree) || len(f.calls) != 0 {
				t.Fatalf("refused move changed source or ran tools: %v, %v", err, f.calls)
			}
		})
	}
}

func TestFirstInstallRejectsGroupKeyCollisionWithoutPublication(t *testing.T) {
	f := newPackageFixture(t)
	modulePath := f.source("example.test/alpha", "alpha", "")
	before, err := hashTree(f.app)
	if err != nil {
		t.Fatal(err)
	}
	options := f.options()
	options.Group = "alpha"
	if err := Add(options, []string{modulePath}); err == nil || !strings.Contains(err.Error(), "module key") {
		t.Fatalf("group/key collision was accepted: %v", err)
	}
	after, err := hashTree(f.app)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("group/key refusal changed application source: %v", err)
	}
}

func TestFirstInstallRejectsNewKeyMatchingAnInstalledGroup(t *testing.T) {
	f := newPackageFixture(t)
	first := f.source("example.test/ledger", "ledger", "")
	options := f.options()
	options.Group = "records"
	if err := Add(options, []string{first}); err != nil {
		t.Fatal(err)
	}
	next := f.source("example.test/records", "records", "")
	options.Group = "tools"
	before, err := hashTree(f.app)
	if err != nil {
		t.Fatal(err)
	}
	goFile, err := os.Open(filepath.Join(f.app, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	defer goFile.Close()
	f.calls = nil
	if err := Add(options, []string{next}); err == nil || !strings.Contains(err.Error(), "group") || !strings.Contains(err.Error(), "records") {
		t.Fatalf("installed group accepted as a new module key: %v", err)
	}
	beforeFile, err := goFile.Stat()
	if err != nil {
		t.Fatal(err)
	}
	afterFile, err := os.Stat(filepath.Join(f.app, "go.mod"))
	if err != nil || !os.SameFile(beforeFile, afterFile) || indexCall(f.calls, "npm run") >= 0 {
		t.Fatalf("group collision reached publication: %v, %v", err, f.calls)
	}
	after, err := hashTree(f.app)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("group collision changed the installed application: %v", err)
	}
}
