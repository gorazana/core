package installer

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/internal/corepublication"
)

func TestInstalledLockFingerprintsPublishedBytes(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.org/custom\nrequire github.com/goravel/framework v1.18.0\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Install(Options{Dir: root, Version: "v0.5.0", SkipGoTidy: true, Out: io.Discard}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "modules.lock.json"))
	if err != nil {
		t.Fatal(err)
	}
	lock, err := catalogue.DecodeLock(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if lock.Publication.Version != "v0.5.0" {
		t.Fatalf("version %s", lock.Publication.Version)
	}
	for _, name := range []string{"main.go", "bootstrap/modules.go", "config/app.go", "package.json", "tools/modules/main.go"} {
		if lock.Publication.Files[name] == "" {
			t.Fatalf("no baseline for %s", name)
		}
	}
	for name, want := range lock.Publication.Files {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil || corepublication.Digest(raw) != want {
			t.Fatalf("baseline mismatch at %s: %v", name, err)
		}
	}
}
