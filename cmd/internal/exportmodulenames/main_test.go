package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func TestNameRulesMatchNodeExport(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "stubs", "scripts", "module-names.json"))
	if err != nil {
		t.Fatalf("run go generate ./cmd/internal/exportmodulenames: %v", err)
	}
	var node manifest.Names
	if err := json.Unmarshal(data, &node); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(node, manifest.NameRules()) {
		t.Fatal("Go and Node naming rules differ; run go generate ./cmd/internal/exportmodulenames")
	}
}

func TestNameValidationRejectsEmptyAndWhitespace(t *testing.T) {
	for _, name := range []string{"", " ", "alpha ", "alpha\n", "\nalpha"} {
		if err := manifest.CheckKey(name); err == nil {
			t.Errorf("accepted key %q", name)
		}
		if err := manifest.CheckGroup(name); err == nil {
			t.Errorf("accepted group %q", name)
		}
	}
}

func TestNameRulesAreIndependentSnapshots(t *testing.T) {
	rules := manifest.NameRules()
	delete(rules.Reserved, "core")
	delete(rules.KeyOnlyReserved, "platform")
	rules.Reserved["api"] = "a synthetic test reservation"
	if manifest.CheckKey("core") == nil || manifest.CheckKey("platform") == nil {
		t.Fatal("mutating an exported snapshot changed key validation")
	}
	if err := manifest.CheckKey("api"); err != nil {
		t.Fatalf("snapshot mutation rejected api: %v", err)
	}
}
