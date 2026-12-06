package apppackages

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/internal/packageownership"
	"github.com/gorazana/core/module/manifest"
)

func TestRemoveRefusesSelectedSecurityProviderBeforeMutations(t *testing.T) {
	f := newPackageFixture(t)
	identity := f.source("github.com/acme/identity", "zauth", "")
	consumer := f.source("github.com/acme/orders", "orders", "")
	writeSecuritySelection(t, f, map[string]string{identity: "zauth"}, consumer)
	if err := Add(f.options(), []string{consumer, identity}); err != nil {
		t.Fatal(err)
	}
	before, err := hashTree(f.app)
	if err != nil {
		t.Fatal(err)
	}
	f.calls = nil
	if err := Remove(f.options(), []string{"zauth"}); err == nil || !strings.Contains(err.Error(), "core.capability.missing") || !strings.Contains(err.Error(), "security.current_identity") || !strings.Contains(err.Error(), "orders") {
		t.Fatalf("expected selected provider refusal, got %v", err)
	}
	for _, call := range f.calls {
		if !strings.HasPrefix(call, "go env") && !strings.HasPrefix(call, "go list") {
			t.Fatalf("provider refusal ran a mutating tool: %s", call)
		}
	}
	after, err := hashTree(f.app)
	if err != nil || !reflect.DeepEqual(after, before) {
		t.Fatalf("provider refusal changed application files: %v", err)
	}
	if err := Remove(f.options(), []string{"zauth", "orders"}); err != nil {
		t.Fatalf("removing provider and consumer failed: %v", err)
	}
}

func TestRemoveAcceptsAnInstalledAlternativeProvider(t *testing.T) {
	f := newPackageFixture(t)
	alpha := f.source("github.com/acme/alpha", "alpha", "")
	beta := f.source("github.com/acme/beta", "beta", "")
	consumer := f.source("github.com/acme/orders", "orders", "")
	writeSecuritySelection(t, f, map[string]string{alpha: "alpha", beta: "beta"}, consumer)
	if err := Add(f.options(), []string{consumer, alpha, beta}); err != nil {
		t.Fatalf("static ambiguity should be advice: %v", err)
	}
	if err := Remove(f.options(), []string{"alpha"}); err != nil {
		t.Fatalf("alternative provider was ignored: %v", err)
	}
	state, err := packageownership.Read(f.app)
	if err != nil || len(state.Packages) != 2 || state.Packages["beta"].ModulePath != beta || state.Packages["orders"].ModulePath != consumer {
		t.Fatalf("remaining selection: %#v, %v", state, err)
	}
	if err := Remove(f.options(), []string{"beta"}); err == nil || !strings.Contains(err.Error(), "core.capability.missing") {
		t.Fatalf("last provider removal passed: %v", err)
	}
}

func writeSecuritySelection(t *testing.T, f *packageFixture, providers map[string]string, consumer string) {
	t.Helper()
	declarations := map[string]manifest.Manifest{}
	for path, key := range providers {
		declaration := testPackageManifest(key, "")
		declaration.Package = path
		declaration.Provides = []manifest.Capability{{Capability: "security.current_identity", Version: manifest.APIVersion{Major: 1}}}
		declarations[path] = declaration
	}
	declaration := testPackageManifest("orders", "")
	declaration.Package = consumer
	declaration.Requires = []manifest.Requirement{{Capability: "security.current_identity", Range: "^1"}}
	declarations[consumer] = declaration
	for path, declaration := range declarations {
		raw, err := json.MarshalIndent(declaration, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.Join(f.available[path].Dir, "module.json")
		if err := os.Chmod(name, 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, raw, 0444); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(name, 0444); err != nil {
			t.Fatal(err)
		}
	}
}
