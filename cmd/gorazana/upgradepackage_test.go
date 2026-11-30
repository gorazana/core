package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRewriteCoreImportsPreservesOtherSource(t *testing.T) {
	input := "package p\nimport (\n c \"github.com/gorazana/core/module\" // github.com/gorazana/core/comment\n _ \"github.com/gorazana/core/v3/contracts\"\n _ \"github.com/gorazana/core-extra/contracts\"\n)\nconst literal=\"github.com/gorazana/core/module\"\n"
	got, err := rewriteCoreImports("p.go", []byte(input), "github.com/gorazana/core", "github.com/gorazana/core/v2")
	if err != nil || string(got) != strings.Replace(input, "core/module", "core/v2/module", 1) {
		t.Fatalf("unexpected source or error %s %v", got, err)
	}
}

func TestGeneratedPackageMigratesToSimulatedMajor(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "inventory")
	if err := newPackage([]string{"inventory", "--group", "records", "--dir", dir}); err != nil {
		t.Fatal(err)
	}
	// Both core APIs resolve locally. The v2 fixture forwards its API to the
	// checkout so an unimplemented symbol or incorrect import fails a real build.
	cmd := exec.Command("go", "mod", "edit", "-replace=github.com/gorazana/core="+root, "-replace=github.com/gorazana/core/v2="+filepath.Join(root, "testdata", "core-v2"))
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("prepare fixture: %v: %s", err, out)
	}
	if err := migratePackage(dir, "v2"); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{"module.json": `"core": "^2.0.0"`, "go.mod": "github.com/gorazana/core/v2 v2.0.0", "_testbench/feature/items_test.go": "github.com/gorazana/core/v2/facades"} {
		raw, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil || !bytes.Contains(raw, []byte(want)) {
			t.Fatalf("%s lacks %q: %v", path, want, err)
		}
	}
}
