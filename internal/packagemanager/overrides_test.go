package packagemanager

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestRecordPreservesTemplateOverridesForSelectedManager(t *testing.T) {
	before, err := os.ReadFile(filepath.Join("..", "..", "stubs", "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	lock, err := os.ReadFile(filepath.Join("..", "..", "stubs", "package-lock.json"))
	if err != nil {
		t.Fatal(err)
	}
	var original map[string]json.RawMessage
	if err := json.Unmarshal(before, &original); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"eslint-plugin-jsx-a11y>eslint": "$eslint", "minimatch@^10": "^11.0.1"}
	for _, declaration := range []string{"npm@10.9.4", "pnpm@10.11.0", "pnpm@11.0.0", "pnpm@11.0.0-rc.1", "pnpm@12.0.0"} {
		t.Run(declaration, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "package.json")
			if err := os.WriteFile(path, before, 0644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "package-lock.json"), lock, 0644); err != nil {
				t.Fatal(err)
			}
			if err := Record(root, declaration); err != nil {
				t.Fatal(err)
			}
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var manifest map[string]json.RawMessage
			if err := json.Unmarshal(after, &manifest); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(manifest["overrides"], original["overrides"]) {
				t.Fatalf("changed original npm overrides: %s", manifest["overrides"])
			}
			workspace, workspaceErr := os.ReadFile(filepath.Join(root, "pnpm-workspace.yaml"))
			var pnpm struct {
				Overrides map[string]string `json:"overrides" yaml:"overrides"`
			}
			switch {
			case strings.HasPrefix(declaration, "npm@"):
				if len(manifest["pnpm"]) != 0 || !os.IsNotExist(workspaceErr) {
					t.Fatal("npm selection created pnpm configuration")
				}
				return
			case strings.HasPrefix(declaration, "pnpm@10."):
				if err := json.Unmarshal(manifest["pnpm"], &pnpm); err != nil {
					t.Fatalf("pnpm 10 needs manifest overrides: %v", err)
				}
				if !os.IsNotExist(workspaceErr) {
					t.Fatalf("pnpm 10 unexpectedly created a workspace: %v", workspaceErr)
				}
			default:
				if workspaceErr != nil {
					t.Fatalf("pnpm 11+ needs workspace overrides: %v", workspaceErr)
				}
				if err := yaml.Unmarshal(workspace, &pnpm); err != nil {
					t.Fatal(err)
				}
				if len(manifest["pnpm"]) != 0 {
					t.Fatal("pnpm 11+ was given ignored manifest configuration")
				}
			}
			if !reflect.DeepEqual(pnpm.Overrides, want) {
				t.Fatalf("converted overrides = %#v, want %#v", pnpm.Overrides, want)
			}
		})
	}
}

func TestRecordRejectsUnsafeOverrideConversionBeforeWrites(t *testing.T) {
	for _, tc := range []struct {
		name, declaration, manifest, workspace string
	}{
		{"nested graph", "pnpm@10.11.0", `{"overrides":{"parent":{"child":{"grandchild":"2.0.0"}}}}`, ""},
		{"descendant scope", "pnpm@11.0.0", `{"overrides":{"parent":{"child":"2.0.0"}}}`, ""},
		{"self override", "pnpm@11.0.0", `{"overrides":{"parent":{".":"2.0.0"}}}`, ""},
		{"invalid override", "pnpm@10.11.0", `{"overrides":{"child":null}}`, ""},
		{"missing reference", "pnpm@11.0.0", `{"overrides":{"child":"$missing"}}`, ""},
		{"existing pnpm config", "pnpm@10.11.0", `{"pnpm":{"overrides":{"child":"3.0.0"}},"overrides":{"child":"2.0.0"}}`, ""},
		{"ignored old pnpm config", "pnpm@11.0.0", `{"pnpm":{"onlyBuiltDependencies":["esbuild"]},"overrides":{"child":"2.0.0"}}`, ""},
		{"existing workspace", "pnpm@11.0.0", `{"overrides":{"child":"2.0.0"}}`, "# owner comment\npackages:\n  - packages/*\n"},
		{"workspace conflicts with manifest", "pnpm@10.11.0", `{"overrides":{"child":"2.0.0"}}`, "overrides:\n  child: '3.0.0'\n"},
		{"unsupported older pnpm", "pnpm@9.15.0", `{"overrides":{"child":"2.0.0"}}`, ""},
		{"invalid scripts after overrides", "pnpm@11.0.0", `{"overrides":{"child":"2.0.0"},"scripts":{"build":null}}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "package.json")
			if err := os.WriteFile(path, []byte(tc.manifest), 0644); err != nil {
				t.Fatal(err)
			}
			workspacePath := filepath.Join(root, "pnpm-workspace.yaml")
			if tc.workspace != "" {
				if err := os.WriteFile(workspacePath, []byte(tc.workspace), 0644); err != nil {
					t.Fatal(err)
				}
			}
			if err := Record(root, tc.declaration); err == nil {
				t.Fatal("unsupported conversion succeeded")
			} else if tc.name != "invalid scripts after overrides" && !strings.Contains(err.Error(), "npm") {
				t.Fatalf("conversion error lacks package-manager guidance: %v", err)
			}
			if after, err := os.ReadFile(path); err != nil || string(after) != tc.manifest {
				t.Fatalf("failed conversion modified package.json: %s, %v", after, err)
			}
			after, err := os.ReadFile(workspacePath)
			if tc.workspace == "" {
				if !os.IsNotExist(err) {
					t.Fatalf("failed conversion created a workspace: %q, %v", after, err)
				}
			} else if err != nil || string(after) != tc.workspace {
				t.Fatalf("failed conversion changed owned workspace: %q, %v", after, err)
			}
		})
	}
}

func TestRecordKeepsExistingWorkspaceWhenNoOverridesNeedConversion(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(`{"scripts":{"build":"npm run types"}}`), 0644); err != nil {
		t.Fatal(err)
	}
	workspace := "# owned workspace\npackages:\n  - packages/*\n"
	path := filepath.Join(root, "pnpm-workspace.yaml")
	if err := os.WriteFile(path, []byte(workspace), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Record(root, "pnpm@11.0.0"); err != nil {
		t.Fatal(err)
	}
	if after, err := os.ReadFile(path); err != nil || string(after) != workspace {
		t.Fatalf("changed unrelated workspace: %q, %v", after, err)
	}
}
