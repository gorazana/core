package apppackages

import (
	"crypto/sha256"
	"fmt"
	"github.com/gorazana/core/module"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var coreRequirement = regexp.MustCompile(`"core": "\^[^"]*"`)

func TestPackagePreflightKeepsPublishedDefenderTablesAndRejectsOtherOwners(t *testing.T) {
	f := newExplicitSelectionFixture(t)
	core, err := os.ReadFile("../../providers/module.json")
	if err != nil {
		t.Fatal(err)
	}
	// The published Defender v0.5.0 descriptor names the core of its release.
	// A patch release keeps the minor line's own requirement, so replace
	// whatever requirement the current descriptor declares.
	published := coreRequirement.ReplaceAllString(strings.Replace(string(core), `"version": "`+module.CoreVersion+`"`, `"version": "0.8.1"`, 1), `"core": "^0.8.0"`)
	if published == string(core) || !strings.Contains(published, `"core": "^0.8.0"`) {
		t.Fatal("published Defender descriptor fixture did not rewrite the Core version and requirement")
	}
	selectionWrite(t, f.core.Dir, "providers/module.json", published)
	raw, err := os.ReadFile("testdata/manifests/security-provider-r29.json")
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(raw)); got != "b59470f399eee0945e65afdad8af970ff4e88b82598b2485b24d2c19fd834af0" {
		t.Fatalf("published Defender descriptor changed: %s", got)
	}
	const path = "github.com/gorazana/defender"
	dir := manifestPackageDirectory(t, raw, path, "defender")
	pkg, err := readPackage(goModule{Path: path, Version: "v0.5.0", Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	packages := map[string]Package{pkg.Manifest.Key: pkg}
	before := selectionSnapshot(t, dir)
	hostBefore := selectionSnapshot(t, f.root)
	if err := preflightPackages(f.root, f.core, packages, io.Discard); err != nil {
		t.Fatalf("published Defender table names rejected: %v", err)
	}
	other, err := readPackage(f.source("invoices", `"storage":{"scoped":["users"]}`))
	if err != nil {
		t.Fatal(err)
	}
	packages[other.Manifest.Key] = other
	err = preflightPackages(f.root, f.core, packages, io.Discard)
	for _, detail := range []string{"core.storage.duplicate_table", "users", "access,invoices"} {
		if err == nil || !strings.Contains(err.Error(), detail) {
			t.Fatalf("duplicate table preflight lacks %q: %v", detail, err)
		}
	}
	if strings.Contains(err.Error(), "manifest.namespace") || strings.Contains(err.Error(), "manifest.collision") {
		t.Fatalf("host duplicated the shared table ownership diagnostic: %v", err)
	}
	if got := selectionSnapshot(t, dir); !maps.Equal(got, before) {
		t.Fatal("preflight rewrote the package's existing physical table names")
	}
	if got := selectionSnapshot(t, f.root); !maps.Equal(got, hostBefore) {
		t.Fatal("read-only table ownership preflight changed the host")
	}
	if got, err := os.ReadFile(filepath.Join(dir, "module.json")); err != nil || string(got) != string(raw) {
		t.Fatalf("preflight changed the real Defender manifest: %v", err)
	}
}
