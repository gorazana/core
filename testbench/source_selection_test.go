package testbench

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func selectionCheckout(t *testing.T, key string, provides []manifest.Capability, requires []manifest.Requirement) packageSource {
	t.Helper()
	dir := sourceCheckout(t)
	declaration := manifest.Manifest{Schema: 2, Key: key, Package: "example.test/" + key, Version: "1.0.0", Core: "^0.8.0", Title: key, Summary: "Explicit checkout", Provides: provides, Requires: requires}
	if err := os.WriteFile(filepath.Join(dir, "module.json"), mustJSON(t, declaration), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module "+declaration.Package+"\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "module.go"), []byte("package "+key+"\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	p, err := readPackageSource(dir)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func selectedCore(t *testing.T, version string) manifest.Manifest {
	t.Helper()
	raw := `{"schema":2,"key":"core","package":"github.com/gorazana/core","version":"` + version + `","core":"=` + version + `","title":"Core","summary":"Selected source declaration"}`
	declaration, err := manifest.Decode(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return declaration
}

func TestSourceSelectionPreservesExplicitOrderAndDoesNotAcquireRequirements(t *testing.T) {
	provider := selectionCheckout(t, "identity", []manifest.Capability{{Capability: "identity.login", Version: manifest.APIVersion{Major: 1}}}, nil)
	consumer := selectionCheckout(t, "notes", nil, []manifest.Requirement{{Capability: "identity.login", Range: "^1.0"}})
	requested, err := readRequestedSources([]string{consumer.dir})
	if err != nil {
		t.Fatal(err)
	}
	_, chosen, err := mergeSourceSelection(nil, requested)
	if err != nil || len(chosen) != 1 || chosen[0].Key != "notes" {
		t.Fatalf("explicit selection changed: %#v, %v", chosen, err)
	}
	if err := checkSourceSelection(selectedCore(t, "0.8.0"), chosen, io.Discard); err == nil {
		t.Fatal("a capability requirement acquired the unrequested provider checkout")
	}
	requested, err = readRequestedSources([]string{consumer.dir, provider.dir})
	if err != nil {
		t.Fatal(err)
	}
	_, chosen, err = mergeSourceSelection(nil, requested)
	if err != nil || len(chosen) != 2 || chosen[0].Key != "notes" || chosen[1].Key != "identity" {
		t.Fatalf("the old dependency graph reordered explicit descriptors: %#v, %v", chosen, err)
	}
	if err := checkSourceSelection(selectedCore(t, "0.8.0"), chosen, io.Discard); err != nil {
		t.Fatal(err)
	}
}

func TestSourceSelectionKeepsActiveOrderAndReplacesOnlyExplicitCheckout(t *testing.T) {
	alpha := selectionCheckout(t, "alpha", nil, nil)
	bravo := selectionCheckout(t, "bravo", nil, nil)
	next := selectionCheckout(t, "alpha", nil, nil)
	charlie := selectionCheckout(t, "charlie", nil, nil)
	selected, ordered, err := mergeSourceSelection([]packageSource{bravo, alpha}, []packageSource{next, charlie, next})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(selected, []packageSource{next, charlie}) || !reflect.DeepEqual(ordered, []packageSource{bravo, next, charlie}) {
		t.Fatalf("active order or requested relink changed: selected=%#v, ordered=%#v", selected, ordered)
	}
	for _, sources := range [][]packageSource{{alpha, next}, {alpha, alpha}} {
		_, _, err := mergeSourceSelection(nil, sources)
		if (err == nil) != (sources[0].dir == sources[1].dir) {
			t.Fatalf("checkout identity collision: %#v, %v", sources, err)
		}
	}
}

func TestSourceSelectionUsesSelectedCoreAndActualRangeChecks(t *testing.T) {
	consumer := selectionCheckout(t, "notes", nil, []manifest.Requirement{{Capability: "identity.login", Range: "^1.2"}})
	provider := selectionCheckout(t, "identity", []manifest.Capability{{Capability: "identity.login", Version: manifest.APIVersion{Major: 1, Minor: 2}}}, nil)
	before := []packageSource{consumer, provider}
	if err := checkSourceSelection(selectedCore(t, "0.8.0"), before, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := checkSourceSelection(selectedCore(t, "0.9.0"), before, io.Discard); err == nil {
		t.Fatal("compiled Core version overrode the selected source declaration")
	}
	provider.Provides[0].Version = manifest.APIVersion{Major: 1, Minor: 1}
	if err := checkSourceSelection(selectedCore(t, "0.8.0"), []packageSource{consumer, provider}, io.Discard); err == nil {
		t.Fatal("capability minor version bypassed the actual Range API")
	}
}

func TestSourceSelectionReportsOnlyCapabilityAmbiguityAsAdvice(t *testing.T) {
	capability := []manifest.Capability{{Capability: "identity.login", Version: manifest.APIVersion{Major: 1}}}
	alpha := selectionCheckout(t, "alpha", capability, nil)
	bravo := selectionCheckout(t, "bravo", capability, nil)
	consumer := selectionCheckout(t, "notes", nil, []manifest.Requirement{{Capability: "identity.login", Range: "^1.0"}})
	var advice bytes.Buffer
	if err := checkSourceSelection(selectedCore(t, "0.8.0"), []packageSource{consumer, alpha, bravo}, &advice); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"core.capability.ambiguous", "identity.login", "core.capabilities", "alpha", "bravo"} {
		if !strings.Contains(advice.String(), text) {
			t.Fatalf("missing provider selection advice %q in %s", text, advice.String())
		}
	}
	// Until a winner is configured, the shared engine reports only advice for
	// that capability. An independent required capability must still fail.
	consumer.Requires = append(consumer.Requires, manifest.Requirement{Capability: "records.search", Range: "^2.0"})
	alpha.Provides = append(alpha.Provides, manifest.Capability{Capability: "records.search", Version: manifest.APIVersion{Major: 1}})
	if err := checkSourceSelection(selectedCore(t, "0.8.0"), []packageSource{consumer, alpha, bravo}, io.Discard); err == nil || !strings.Contains(err.Error(), "core.capability.version") {
		t.Fatalf("ambiguity hid an incompatible required capability: %v", err)
	}
	failure := errors.New("advice output failed")
	if err := checkSourceSelection(selectedCore(t, "0.8.0"), []packageSource{alpha, bravo}, selectionFailedWriter{failure}); !errors.Is(err, failure) {
		t.Fatalf("advice output failure was swallowed: %v", err)
	}
}

type selectionFailedWriter struct{ err error }

func (w selectionFailedWriter) Write([]byte) (int, error) { return 0, w.err }

func TestSourceSelectionPreservesStorageOwnershipChecks(t *testing.T) {
	t.Run("one historical owner", func(t *testing.T) {
		alpha := selectionCheckout(t, "alpha", nil, nil)
		alpha.Storage.Installation = []string{"users"}
		// R29.2 keeps physical names; package rule P-3 owns prefix checks.
		var advice bytes.Buffer
		if err := checkSourceSelection(selectedCore(t, "0.8.0"), []packageSource{alpha}, &advice); err != nil {
			t.Fatalf("existing physical table name rejected: %v", err)
		}
		if advice.Len() != 0 {
			t.Fatalf("table spelling produced host advice: %s", advice.String())
		}
	})
	for _, tc := range []struct {
		name      string
		scoped    bool
		coreOwner bool
		ambiguous bool
	}{
		{name: "selected owners"},
		{name: "selected owners across scopes", scoped: true},
		{name: "Core owner", coreOwner: true},
		{name: "ambiguity does not hide ownership", scoped: true, ambiguous: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			core := selectedCore(t, "0.8.0")
			alpha := selectionCheckout(t, "alpha", nil, nil)
			alpha.Storage.Installation = []string{"users"}
			sources := []packageSource{alpha}
			owners := "alpha,core"
			if tc.coreOwner {
				core.Storage.Installation = []string{"users"}
			} else {
				bravo := selectionCheckout(t, "bravo", nil, nil)
				if tc.scoped {
					bravo.Storage.Scoped = []string{"users"}
				} else {
					bravo.Storage.Installation = []string{"users"}
				}
				if tc.ambiguous {
					capability := []manifest.Capability{{Capability: "identity.login", Version: manifest.APIVersion{Major: 1}}}
					alpha.Provides, bravo.Provides = capability, capability
				}
				sources, owners = []packageSource{bravo, alpha}, "alpha,bravo"
			}
			var advice bytes.Buffer
			err := checkSourceSelection(core, sources, &advice)
			if err == nil {
				t.Fatal("two selected owners claimed the same physical table")
			}
			for _, text := range []string{"core.storage.duplicate_table", `table="users"`, `modules="` + owners + `"`} {
				if !strings.Contains(err.Error(), text) {
					t.Fatalf("missing ownership evidence %q in %v", text, err)
				}
			}
			if tc.ambiguous {
				for _, text := range []string{"core.capability.ambiguous", "identity.login", "alpha", "bravo"} {
					if !strings.Contains(advice.String(), text) {
						t.Fatalf("missing provider selection advice %q in %s", text, advice.String())
					}
				}
				if strings.Contains(err.Error(), "core.capability.ambiguous") {
					t.Fatalf("capability ambiguity became a blocking error: %v", err)
				}
			} else if advice.Len() != 0 {
				t.Fatalf("ownership failure produced advice: %s", advice.String())
			}
		})
	}
}
