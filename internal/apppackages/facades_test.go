package apppackages

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestAddPrintsTypedFacadeOffers(t *testing.T) {
	f := newPackageFixture(t)
	path := f.source("github.com/acme/inventory", "inventory", "features")
	file := filepath.Join(f.available[path].Dir, "module.json")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	raw = bytes.Replace(raw, []byte("{"), []byte(`{"facades":{"Service":"inventory.service"},`), 1)
	if err := os.Chmod(file, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, raw, 0644); err != nil {
		t.Fatal(err)
	}
	options := f.options()
	var output bytes.Buffer
	options.Output = &output
	if err := Add(options, []string{path}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(output.Bytes(), []byte("github.com/acme/inventory/facades.Service() resolves inventory.service")) {
		t.Fatalf("missing offer in %s", output.String())
	}
}
