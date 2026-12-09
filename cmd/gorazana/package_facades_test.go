package main

import (
	"bytes"
	"go/parser"
	"go/token"
	"testing"
)

func TestPackageFacadesKeepEmbeddedManifestAndDescriptorBytes(t *testing.T) {
	descriptor := []byte("package inventorymodule\nimport (\"embed\";\"github.com/gorazana/core/module\")\nvar _ embed.FS\n//go:embed module.json\nvar declaration []byte\nfunc Module() module.Module { return module.New(declaration) }\n")
	manifest := []byte(`{"schema":2,"key":"inventory","package":"example.test/inventory","version":"0.1.0","core":"^0.9.0","title":"Inventory","summary":"Application-owned items."}` + "\n")
	files := map[string][]byte{
		"module.go":   bytes.Clone(descriptor),
		"module.json": bytes.Clone(manifest),
		"README.md":   []byte("# Inventory\n"),
	}
	if err := setPackageFacades(files, "example.test/inventory"); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(files["module.go"], descriptor) || !bytes.Equal(files["module.json"], manifest) {
		t.Fatal("facade generation rewrote the descriptor or its embedded declaration")
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "facades/facades.go", files["facades/facades.go"], 0); err != nil {
		t.Fatalf("generated typed accessor is not valid Go: %v", err)
	}
	for _, text := range []string{"func Controller() (*controllers.Controller, error)", "corefacades.Resolve[*controllers.Controller](providers.ControllerBinding)"} {
		if !bytes.Contains(files["facades/facades.go"], []byte(text)) {
			t.Fatalf("generated facade lost its typed service/error contract: %q", text)
		}
	}
	for _, retired := range []string{"PackageManifest", "facades` map", "`facades` field", "\"facades\""} {
		if bytes.Contains(files["README.md"], []byte(retired)) {
			t.Fatalf("README advertises a retired manifest shape: %q", retired)
		}
	}
	if !bytes.Contains(files["README.md"], []byte("`provides` and `requires`")) {
		t.Fatal("README does not identify the versioned capability declarations")
	}
}
