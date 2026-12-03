package apppackages

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/internal/packageownership"
)

// These complete manifests are the companion repositories' published package
// metadata, including their package identity extension, rather than compact
// synthetic substitutes for the catalogue wire contract.
func TestReadPackageAcceptsPublishedIdentityEnvelopes(t *testing.T) {
	for _, test := range []struct{ file, path, key, name string }{
		{"defender", "github.com/gorazana/defender", "access", "defender"},
		{"tenancy", "github.com/gorazana/tenancy", "tenancy", "tenancymodule"},
	} {
		t.Run(test.file, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("testdata/manifests", test.file+".json"))
			if err != nil {
				t.Fatal(err)
			}
			dir := manifestPackageDirectory(t, raw, test.path, test.name)
			pkg, err := readPackage(goModule{Path: test.path, Version: "v0.1.0", Dir: dir})
			if err != nil {
				t.Fatal(err)
			}
			if pkg.Manifest.Key != test.key || pkg.Name != test.name || pkg.ModulePath != test.path {
				t.Fatalf("wrong package identity: %#v", pkg)
			}
			plain := plainManifestFixture(t, raw, test.path)
			expected, err := catalogue.DecodeManifest(bytes.NewReader(plain))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(pkg.Manifest, expected) {
				t.Fatal("identity extraction changed runtime catalogue metadata")
			}
			// An absent envelope remains valid, as generated new-package
			// manifests contain only the portable catalogue fields.
			if err := os.WriteFile(filepath.Join(dir, "module.json"), plain, 0644); err != nil {
				t.Fatal(err)
			}
			withoutIdentity, err := readPackage(goModule{Path: test.path, Version: "v0.1.0", Dir: dir})
			if err != nil || !reflect.DeepEqual(withoutIdentity.Manifest, expected) {
				t.Fatalf("plain catalogue metadata changed: %v", err)
			}
		})
	}
}

func TestReadPackageIdentityEnvelopeKeepsStrictValidation(t *testing.T) {
	const path = "github.com/gorazana/tenancy"
	raw, err := os.ReadFile("testdata/manifests/tenancy.json")
	if err != nil {
		t.Fatal(err)
	}
	plain := plainManifestFixture(t, raw, path)
	prefix := func(fields string) []byte { return append([]byte("{"+fields+","), bytes.TrimSpace(plain)[1:]...) }
	identity := `"package":"` + path + `"`
	for name, invalid := range map[string][]byte{
		"different package":          prefix(`"package":"github.com/gorazana/defender"`),
		"empty identity":             prefix(`"package":""`),
		"null identity":              prefix(`"package":null`),
		"nonstring identity":         prefix(`"package":42`),
		"duplicate identity":         prefix(identity + "," + identity),
		"escaped duplicate identity": prefix(identity + `,"pack\u0061ge":"` + path + `"`),
		"unknown field":              prefix(identity + `,"future":true`),
		"wrong identity field case":  prefix(`"Package":"` + path + `"`),
		"duplicate catalogue field":  prefix(identity + `,"key":"tenancy"`),
		"wrong catalogue field case": prefix(identity + `,"Schema":1`),
		"unknown nested field":       bytes.Replace(raw, []byte(`"requires": {`), []byte(`"requires": { "future": true,`), 1),
		"duplicate nested field":     bytes.Replace(raw, []byte(`"requires": {`), []byte(`"requires": { "modules": [],`), 1),
		"trailing document":          append(append([]byte{}, raw...), []byte(" {}")...),
		"array instead of object":    append(append([]byte("["), raw...), ']'),
	} {
		t.Run(name, func(t *testing.T) {
			dir := manifestPackageDirectory(t, invalid, path, "tenancymodule")
			if _, err := readPackage(goModule{Path: path, Version: "v0.1.0", Dir: dir}); err == nil {
				t.Fatal("accepted ambiguous or mismatched package manifest")
			}
		})
	}
	t.Run("go.mod identity remains authoritative", func(t *testing.T) {
		dir := manifestPackageDirectory(t, raw, "github.com/acme/other", "tenancymodule")
		if _, err := readPackage(goModule{Path: path, Version: "v0.1.0", Dir: dir}); err == nil || !strings.Contains(err.Error(), "go.mod") {
			t.Fatalf("mismatched source go.mod accepted: %v", err)
		}
	})
}

func TestAddCanonicalizesPublicationWithoutChangingSourceOwnership(t *testing.T) {
	f := newPackageFixture(t)
	path := f.source("github.com/acme/inventory", "inventory", "features")
	file := filepath.Join(f.available[path].Dir, "module.json")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	identity, _ := json.Marshal(path)
	original := append([]byte(`{"package":`+string(identity)+`,`), bytes.TrimSpace(raw)[1:]...)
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
	published, err := os.ReadFile(filepath.Join(f.app, "modules/features/inventory/module.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := catalogue.DecodeManifest(bytes.NewReader(published)); err != nil {
		t.Fatalf("published metadata is not a strict catalogue manifest: %v", err)
	}
	if bytes.Equal(published, original) {
		t.Fatal("identity envelope was left in the publication")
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
		t.Fatal("source ownership hash was taken after publication normalization")
	}
	if record.Files["module.json"] != fmt.Sprintf("sha256:%x", sha256.Sum256(published)) {
		t.Fatal("published ownership hash does not match canonical metadata")
	}
	if err := Remove(f.options(), []string{"inventory"}); err != nil {
		t.Fatalf("unchanged source/publication failed removal ownership checks: %v", err)
	}
}

func TestAddPreservesOrdinaryManifestBytes(t *testing.T) {
	f := newPackageFixture(t)
	path := f.source("github.com/acme/inventory", "inventory", "features")
	original, err := os.ReadFile(filepath.Join(f.available[path].Dir, "module.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := Add(f.options(), []string{path}); err != nil {
		t.Fatal(err)
	}
	published, err := os.ReadFile(filepath.Join(f.app, "modules/features/inventory/module.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(original, published) {
		t.Fatal("ordinary catalogue manifest was unnecessarily rewritten")
	}
}

func manifestPackageDirectory(t *testing.T, raw []byte, path, name string) string {
	t.Helper()
	dir := t.TempDir()
	for file, content := range map[string][]byte{
		"go.mod":      []byte("module " + path + "\n\ngo 1.26.11\n"),
		"module.go":   []byte("package " + name + "\n"),
		"module.json": raw,
	} {
		if err := os.WriteFile(filepath.Join(dir, file), content, 0644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func plainManifestFixture(t *testing.T, raw []byte, path string) []byte {
	t.Helper()
	raw = bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
	suffix := []byte(",\n  \"package\": \"" + path + "\"\n}")
	if !bytes.Contains(raw, suffix) {
		t.Fatal("published fixture identity layout changed")
	}
	return bytes.Replace(raw, suffix, []byte("\n}"), 1)
}

func TestSetCoreRangePreservesCompanionEnvelope(t *testing.T) {
	raw, err := os.ReadFile("testdata/manifests/defender.json")
	if err != nil {
		t.Fatal(err)
	}
	got, err := SetCoreRange(raw, defenderPath, "^0.6")
	if err != nil {
		t.Fatal(err)
	}
	got, err = SetCoreRange(got, defenderPath, "^2.0.0")
	if err != nil {
		t.Fatal(err)
	}
	m, _, err := decodePackageManifest(got, defenderPath)
	if err != nil || m.Core != "^2.0.0" {
		t.Fatalf("updated companion %v: %v", m.Core, err)
	}
	restored := bytes.Replace(got, []byte("\n  \"core\": \"^2.0.0\","), nil, 1)
	if !bytes.Equal(raw, restored) {
		t.Fatalf("other manifest metadata changed")
	}
}
