package apppackages

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/gorazana/core/internal/packageownership"
	"github.com/gorazana/core/module/manifest"
)

// Full Add/Remove acceptance retains the publication ownership assertions.
// Runtime integration also depends on the approved schema-2 placement and
// observed-contribution lifecycle boundary; source-only tests live separately.
func TestAddPreservesPublishedSchema2IdentityAndSourceOwnership(t *testing.T) {
	f := newPackageFixture(t)
	path := f.source("github.com/acme/inventory", "inventory", "features")
	file := filepath.Join(f.available[path].Dir, "module.json")
	original := []byte(`{ "schema":2, "key":"inventory", "package":"github.com/acme/inventory", "version":"0.5.0", "core":"^0.8.0", "title":"Inventory", "summary":"Inventory module" }` + "\n")
	if err := os.Chmod(file, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, original, 0444); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(file, 0444); err != nil {
		t.Fatal(err)
	}
	if err := Add(f.options(), []string{path}); err != nil {
		t.Fatal(err)
	}
	published, err := os.ReadFile(filepath.Join(f.app, "modules/inventory/module.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manifest.Decode(bytes.NewReader(published)); err != nil {
		t.Fatalf("published metadata is not a strict schema-2 manifest: %v", err)
	}
	if !bytes.Equal(published, original) {
		t.Fatal("published package identity or source formatting was changed")
	}
	source, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(source, original) {
		t.Fatalf("upstream source was rewritten: %v", err)
	}
	state, err := packageownership.Read(f.app)
	if err != nil {
		t.Fatal(err)
	}
	record := state.Packages["inventory"]
	if record.SourceFiles["module.json"] != fmt.Sprintf("sha256:%x", sha256.Sum256(original)) {
		t.Fatal("source ownership hash does not match original metadata")
	}
	if record.Files["module.json"] != fmt.Sprintf("sha256:%x", sha256.Sum256(published)) {
		t.Fatal("published ownership hash does not match original metadata")
	}
	if err := Remove(f.options(), []string{"inventory"}); err != nil {
		t.Fatalf("unchanged source/publication failed removal ownership checks: %v", err)
	}
}

func TestAddPreservesOrdinaryManifestBytes(t *testing.T) {
	f := newPackageFixture(t)
	path := f.source("github.com/acme/inventory", "inventory", "features")
	original := []byte(`{ "schema":2, "key":"inventory", "package":"github.com/acme/inventory", "version":"0.5.0", "core":"^0.8.0", "title":"Inventory", "summary":"Inventory module" }` + "\n")
	name := filepath.Join(f.available[path].Dir, "module.json")
	if err := os.Chmod(name, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, original, 0444); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(name, 0444); err != nil {
		t.Fatal(err)
	}
	if err := Add(f.options(), []string{path}); err != nil {
		t.Fatal(err)
	}
	published, err := os.ReadFile(filepath.Join(f.app, "modules/inventory/module.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(original, published) {
		t.Fatal("schema-2 manifest was unnecessarily rewritten")
	}
}
