package testbench

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func sourceCheckout(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod":      "module example.test/notes\n\ngo 1.26.11\n",
		"module.go":   "package notes\n\nfunc unexpectedExecution() { panic(\"metadata must stay passive\") }\n",
		"module.json": `{"schema":2,"key":"notes","package":"example.test/notes","version":"1.2.3","core":"^0.8.0","title":"Notes","summary":"A source checkout","provides":[{"capability":"notes.search","version":"1.2"}],"requires":[{"capability":"security.current_identity","range":"^1.0"}],"ui":{"special":{"react":["admin/Designer"]}}}`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestReadPackageSourceUsesStrictManifestAndIndependentGoIdentity(t *testing.T) {
	dir := sourceCheckout(t)
	raw, err := os.ReadFile(filepath.Join(dir, "module.json"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := manifest.Decode(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	actual, err := readPackageSource(dir)
	if err != nil {
		t.Fatal(err)
	}
	if actual.dir != dir || actual.mod != "example.test/notes" || actual.name != "notes" || !reflect.DeepEqual(actual.Manifest, want) {
		t.Fatalf("source identity or declaration changed: %#v", actual)
	}
	if after, err := os.ReadFile(filepath.Join(dir, "module.json")); err != nil || string(after) != string(raw) {
		t.Fatalf("source inspection changed authored metadata: %s, %v", after, err)
	}
	alias := filepath.Join(t.TempDir(), "checkout")
	if err := os.Symlink(dir, alias); err != nil {
		t.Fatal(err)
	}
	viaAlias, err := readPackageSource(alias)
	if err != nil || !reflect.DeepEqual(viaAlias, actual) {
		t.Fatalf("checkout alias changed source identity: %#v, %v", viaAlias, err)
	}
}

func TestReadPackageSourceRejectsHistoricalAndAmbiguousMetadata(t *testing.T) {
	for _, field := range []string{
		`"defaultGroup":"records"`, `"permissions":["notes.items.view"]`,
		`"routes":{"web":["/notes"]}`, `"runtimeRequires":["security.current_identity"]`,
		`"legacyNames":["old_notes"]`, `"Key":"notes"`, `"key":"notes"`,
	} {
		t.Run(field, func(t *testing.T) {
			dir := sourceCheckout(t)
			name := filepath.Join(dir, "module.json")
			raw, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(name, []byte(strings.TrimSuffix(string(raw), "}")+","+field+"}"), 0o640); err != nil {
				t.Fatal(err)
			}
			if _, err := readPackageSource(dir); err == nil {
				t.Fatal("historical or ambiguous metadata bypassed manifest.Decode")
			}
		})
	}
	for _, replacement := range []struct {
		field string
		value any
	}{
		{"schema", 1}, {"requires", map[string]any{"modules": []string{"identity"}}},
		{"provides", map[string]any{"bindings": []string{"notes.search"}}}, {"requires", nil},
		{"package", "example.test/different"}, {"key", "n"},
	} {
		t.Run(replacement.field+"/"+string(mustJSON(t, replacement.value)), func(t *testing.T) {
			dir := sourceCheckout(t)
			name := filepath.Join(dir, "module.json")
			raw, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(raw, &fields); err != nil {
				t.Fatal(err)
			}
			fields[replacement.field] = mustJSON(t, replacement.value)
			if err := os.WriteFile(name, mustJSON(t, fields), 0o640); err != nil {
				t.Fatal(err)
			}
			if _, err := readPackageSource(dir); err == nil {
				t.Fatal("invalid source declaration accepted")
			}
		})
	}
}

func TestReadPackageSourceRefusesLinkedIdentityFilesAndExecutablePackages(t *testing.T) {
	for _, filename := range []string{"go.mod", "module.json", "module.go"} {
		t.Run(filename, func(t *testing.T) {
			dir := sourceCheckout(t)
			name := filepath.Join(dir, filename)
			outside := filepath.Join(t.TempDir(), filename)
			if err := os.Rename(name, outside); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, name); err != nil {
				t.Fatal(err)
			}
			if _, err := readPackageSource(dir); err == nil || !strings.Contains(err.Error(), filename) {
				t.Fatalf("linked source identity was accepted or unlocated: %v", err)
			}
		})
	}
	dir := sourceCheckout(t)
	if err := os.WriteFile(filepath.Join(dir, "module.go"), []byte("package main\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := readPackageSource(dir); err == nil {
		t.Fatal("an executable was accepted as a package descriptor")
	}
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
