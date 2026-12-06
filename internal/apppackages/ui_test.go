package apppackages

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestAddRefusesIncompatibleOrMissingSpecialPagesWithoutPublishing(t *testing.T) {
	for _, scenario := range []string{"unsupported", "empty support", "missing named page", "missing dependency page", "symlink page", "directory page"} {
		t.Run(scenario, func(t *testing.T) {
			f := newPackageFixture(t)
			path := f.source("github.com/acme/inventory", "inventory", "features")
			request := []string{path}
			ui := map[string][]string{"react": {"Designer"}}
			want := "Designer"
			if scenario == "unsupported" {
				ui, want = map[string][]string{"vue": {}}, "react"
			}
			if scenario == "empty support" {
				ui, want = map[string][]string{}, "react"
			}
			if scenario == "missing dependency page" {
				path = f.source("github.com/gorazana/defender", "access", "identity")
				request = []string{f.source("github.com/gorazana/tenancy", "tenancy", "platform", "access"), path}
			}
			dir := f.available[path].Dir
			setSourceUI(t, dir, ui)
			writeTestFile(t, dir, "ui/react/Other.tsx", "export default function Other() { return null }\n")
			if scenario == "symlink page" {
				outside := filepath.Join(t.TempDir(), "Designer.tsx")
				writeTestFile(t, filepath.Dir(outside), "Designer.tsx", "export default null\n")
				if err := os.Symlink(outside, filepath.Join(dir, "ui/react/Designer.tsx")); err != nil {
					t.Fatal(err)
				}
			}
			if scenario == "directory page" {
				if err := os.Mkdir(filepath.Join(dir, "ui/react/Designer.tsx"), 0755); err != nil {
					t.Fatal(err)
				}
			}
			before, err := hashTree(f.app)
			if err != nil {
				t.Fatal(err)
			}
			err = Add(f.options(), request)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("UI refusal = %v, want the missing kit/page %q", err, want)
			}
			after, err := hashTree(f.app)
			if err != nil || !reflect.DeepEqual(before, after) {
				t.Fatalf("UI refusal changed the app: %v", err)
			}
			if f.migrations != 0 || indexCall(f.calls, "npm run") >= 0 || indexCall(f.calls, "go build") >= 0 {
				t.Fatalf("UI refusal ran publication gates or migrations: %v", f.calls)
			}
		})
	}
}

func TestAddAcceptsAbsentEmptyAndPresentSpecialPages(t *testing.T) {
	for _, scenario := range []string{"absent", "empty", "special"} {
		t.Run(scenario, func(t *testing.T) {
			f := newPackageFixture(t)
			path := f.source("github.com/acme/inventory", "inventory", "features")
			dir := f.available[path].Dir
			switch scenario {
			case "empty":
				setSourceUI(t, dir, map[string][]string{"react": {}})
			case "special":
				setSourceUI(t, dir, map[string][]string{"react": {"admin/Designer"}})
				writeTestFile(t, dir, "ui/react/admin/Designer.tsx", "export default function Designer() { return null }\n")
			}
			if err := Add(f.options(), []string{path}); err != nil {
				t.Fatal(err)
			}
			if scenario == "special" {
				if _, err := os.Stat(filepath.Join(f.app, "modules/inventory/ui/react/admin/Designer.tsx")); err != nil {
					t.Fatal("declared page was not published", err)
				}
			}
		})
	}
}

func setSourceUI(t *testing.T, dir string, ui map[string][]string) {
	t.Helper()
	name := filepath.Join(dir, "module.json")
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		t.Fatal(err)
	}
	object["ui"], err = json.Marshal(map[string]any{"special": ui})
	if err != nil {
		t.Fatal(err)
	}
	raw, err = json.Marshal(object)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(name, 0644); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, dir, "module.json", string(raw))
}
