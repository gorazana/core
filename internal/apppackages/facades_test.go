package apppackages

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAddRejectsRemovedManifestFacadeOffers(t *testing.T) {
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
	if err := Add(options, []string{path}); err == nil || !strings.Contains(err.Error(), "manifest.facades is an unknown field") {
		t.Fatalf("obsolete facade offer must be refused before installation: %v", err)
	}
	if bytes.Contains(output.Bytes(), []byte("facades.Service()")) || indexCall(f.calls, "go run . artisan migrate") >= 0 {
		t.Fatalf("rejected facade offer was advertised or installed: %s, %v", output.String(), f.calls)
	}
}
