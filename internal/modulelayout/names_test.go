package modulelayout

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestNameRulesMatchNodeExport(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "stubs", "scripts", "module-names.json"))
	if err != nil {
		t.Fatalf("run go generate ./internal/modulelayout: %v", err)
	}
	var node NamingRules
	if err := json.Unmarshal(data, &node); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(node, NameRules()) {
		t.Fatal("Go and Node naming rules differ; run go generate ./internal/modulelayout")
	}
}

func TestNameValidationRejectsEmptyAndWhitespace(t *testing.T) {
	for _, name := range []string{"", " ", "alpha ", "alpha\n", "\nalpha"} {
		if err := ValidateKey(name); err == nil {
			t.Errorf("accepted key %q", name)
		}
		if err := ValidateGroup(name); err == nil {
			t.Errorf("accepted group %q", name)
		}
	}
}

func TestNameRulesAreIndependentSnapshots(t *testing.T) {
	rules := NameRules()
	delete(rules.Reserved, "core")
	delete(rules.KeyOnlyReserved, "platform")
	rules.Reserved["api"] = "a synthetic test reservation"
	if ValidateKey("core") == nil || ValidateKey("platform") == nil {
		t.Fatal("mutating an exported snapshot changed key validation")
	}
	if err := ValidateKey("api"); err != nil {
		t.Fatalf("snapshot mutation rejected api: %v", err)
	}
}
