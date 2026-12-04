package appupgrade

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/internal/corepublication"
)

// The v0.7.2 catalogue and package management generators produced these two
// goldens from the same lock. Its retired and purged owners deliberately overlap.
const retainedV072Fixture = "testdata/retained-v0.7.2"
const retainedStub = "stubs/" + catalogue.RetiredSourcePath + ".stub"

func historicalRetainedFixture(t *testing.T, prior, variant string) *fixture {
	t.Helper()
	f := setup(t)
	f.previous.version, f.target.version = prior, "v0.8.0"
	putCoreManifest(t, f.previous)
	putCoreManifest(t, f.target)
	put(t, f.root, "go.mod", goMod(prior))
	stub := get(t, retainedV072Fixture, "initial.stub")
	put(t, f.previous.dir, retainedStub, stub)
	put(t, f.target.dir, retainedStub, get(t, "../..", retainedStub))
	if variant == "empty catalogue" {
		put(t, f.root, "modules.lock.json", strings.Replace(get(t, f.root, "modules.lock.json"), "v0.5.0", prior, 1))
		put(t, f.root, catalogue.RetiredSourcePath, strings.Replace(stub, "github.com/gorazana/core/module", "example.org/app/core/module", 1))
		return f
	}
	put(t, f.root, catalogue.RetiredSourcePath, get(t, retainedV072Fixture, variant+".golden"))
	put(t, f.root, "modules.lock.json", strings.Replace(get(t, retainedV072Fixture, "lock.json"), "v0.7.2", prior, 1))
	put(t, f.root, "modules/editor/module.json", installedManifest("editor", "^0.8"))
	f.observe = func(context.Context, string) (map[string]catalogue.Registrations, error) {
		return map[string]catalogue.Registrations{"editor": {ObservedModule: catalogue.ObservedModule{
			Names: []string{"editor.ready"}, Migrations: catalogue.ScopedNames{Installation: []string{}, Tenant: []string{}},
		}}}, nil
	}
	return f
}

func readUpgradeLock(t *testing.T, f *fixture) catalogue.Lock {
	t.Helper()
	lock, err := catalogue.DecodeLock(strings.NewReader(get(t, f.root, "modules.lock.json")))
	if err != nil {
		t.Fatal(err)
	}
	return lock
}

func TestUpgradeRecognizesReleasedV072RetainedSource(t *testing.T) {
	for _, variant := range []string{"catalogue", "package", "empty catalogue"} {
		t.Run(variant, func(t *testing.T) {
			f := historicalRetainedFixture(t, "v0.7.2", variant)
			before := readUpgradeLock(t, f)
			if variant == "package" {
				prior, err := f.previous.files(before.ModulePath)
				if err != nil {
					t.Fatal(err)
				}
				before.Publication = corepublication.Record(f.previous.version, prior)
				if err := saveLock(f.root, &before); err != nil {
					t.Fatal(err)
				}
			}
			if err := f.invoke(t, f.target.version, false); err != nil {
				t.Fatal(err)
			}
			upgraded := readUpgradeLock(t, f)
			if err := catalogue.CheckRetiredSource(f.root, upgraded); err != nil {
				t.Fatal(err)
			}
			if upgraded.Publication.Files[catalogue.RetiredSourcePath] != corepublication.Digest([]byte(get(t, "../..", retainedStub))) ||
				!reflect.DeepEqual(before.Retired, upgraded.Retired) || !reflect.DeepEqual(before.Purged, upgraded.Purged) {
				t.Fatal("upgrade changed retained history or the release publication baseline")
			}
			if len(before.Modules) > 0 {
				observed := upgraded.Modules["editor"].Observed
				if observed == nil || !slices.Equal(observed.Names, []string{"editor.ready"}) {
					t.Fatal("missing upgraded owner capture")
				}
			}
			for _, suffix := range []string{".orig", ".rej"} {
				if _, err := os.Stat(filepath.Join(f.root, catalogue.RetiredSourcePath+suffix)); !os.IsNotExist(err) {
					t.Fatal("unexpected conflict sidecar", err)
				}
			}
		})
	}
}

func TestUpgradePreservesUnverifiedHistoricalRetainedSource(t *testing.T) {
	for _, test := range []string{"edit under generated header", "unrecognized release", "changed prior stub", "different recorded baseline", "lock and generated source disagree"} {
		t.Run(test, func(t *testing.T) {
			version := "v0.7.2"
			if test == "unrecognized release" {
				version = "v0.7.1"
			}
			f := historicalRetainedFixture(t, version, "package")
			local := get(t, f.root, catalogue.RetiredSourcePath)
			switch test {
			case "edit under generated header":
				local += "\n// Retain this application change.\n"
				put(t, f.root, catalogue.RetiredSourcePath, local)
			case "changed prior stub":
				put(t, f.previous.dir, retainedStub, get(t, f.previous.dir, retainedStub)+"\n// different historical template\n")
			case "different recorded baseline":
				lock := readUpgradeLock(t, f)
				prior, err := f.previous.files(lock.ModulePath)
				if err != nil {
					t.Fatal(err)
				}
				prior[catalogue.RetiredSourcePath] = []byte("different publication")
				lock.Publication = corepublication.Record(version, prior)
				if err := saveLock(f.root, &lock); err != nil {
					t.Fatal(err)
				}
			case "lock and generated source disagree":
				put(t, f.root, "modules.lock.json", strings.Replace(get(t, f.root, "modules.lock.json"), "archive_child", "archive_changed", 1))
			}
			lock := get(t, f.root, "modules.lock.json")
			incoming, err := catalogue.RenderRetired(readUpgradeLock(t, f))
			if err != nil {
				t.Fatal(err)
			}
			err = f.invoke(t, f.target.version, false)
			if err == nil || !strings.Contains(err.Error(), "resolve 1 conflicts") || len(f.commands) != 0 ||
				get(t, f.root, "modules.lock.json") != lock || get(t, f.root, catalogue.RetiredSourcePath) != local ||
				get(t, f.root, catalogue.RetiredSourcePath+".orig") != local || get(t, f.root, catalogue.RetiredSourcePath+".rej") != string(incoming) {
				t.Fatalf("unverified source changed or did not reach a conflict: %v, commands %q", err, f.commands)
			}
		})
	}
}

func TestUpgradeRestoresReleasedV072RetainedSourceWhenCaptureFails(t *testing.T) {
	f := historicalRetainedFixture(t, "v0.7.2", "catalogue")
	before := get(t, f.root, "modules.lock.json")
	local := get(t, f.root, catalogue.RetiredSourcePath)
	mod := get(t, f.root, "go.mod")
	put(t, f.root, "go.sum", "previous sums")
	failure := errors.New("fixture observation failed")
	f.observe = func(context.Context, string) (map[string]catalogue.Registrations, error) {
		if err := catalogue.CheckRetiredSource(f.root, readUpgradeLock(t, f)); err != nil {
			t.Fatal(err)
		}
		return nil, failure
	}
	if err := f.invoke(t, f.target.version, false); !errors.Is(err, failure) {
		t.Fatalf("expected capture failure, got %v", err)
	}
	if get(t, f.root, "modules.lock.json") != before || get(t, f.root, catalogue.RetiredSourcePath) != local ||
		get(t, f.root, "go.mod") != mod || get(t, f.root, "go.sum") != "previous sums" || slices.Contains(f.commands, "go run . artisan migrate") {
		t.Fatal("failed observation committed an upgrade change")
	}
}
