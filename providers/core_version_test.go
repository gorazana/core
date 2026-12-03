package providers

import (
	"bytes"
	"os"
	"testing"

	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

func TestCoreVersionMatchesPublishedDescriptor(t *testing.T) {
	raw, err := os.ReadFile("module.json")
	if err != nil {
		t.Fatal(err)
	}
	m, err := manifest.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if m.Key != "core" || m.Package != manifest.CorePackage || m.Version != module.CoreVersion {
		t.Fatalf("CoreVersion %q differs from Core's descriptor: %#v", module.CoreVersion, m)
	}
	if err := module.CheckManifests([]manifest.Manifest{m}, nil); err != nil {
		t.Fatalf("Core's static declarations are inconsistent: %v", err)
	}
}
