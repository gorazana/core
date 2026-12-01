package packagemanager

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecordDeclaresCoreInertiaImportAtItsLockedVersion(t *testing.T) {
	for _, declaration := range []string{"npm@10.9.4", "pnpm@10.11.0", "pnpm@11.25.0"} {
		t.Run(declaration, func(t *testing.T) {
			root := t.TempDir()
			for _, name := range []string{"package.json", "package-lock.json"} {
				raw, err := os.ReadFile(filepath.Join("..", "..", "stubs", name))
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(root, name), raw, 0644); err != nil {
					t.Fatal(err)
				}
			}
			beforeLock, err := os.ReadFile(filepath.Join(root, "package-lock.json"))
			if err != nil {
				t.Fatal(err)
			}
			if err := Record(root, declaration); err != nil {
				t.Fatal(err)
			}
			manifest := readDependencyDocument(t, root, "package.json")
			lock := readDependencyDocument(t, root, "package-lock.json")
			packages := lock["packages"].(map[string]any)
			locked := packages["node_modules/@inertiajs/core"].(map[string]any)["version"]
			if got := manifest["dependencies"].(map[string]any)["@inertiajs/core"]; got != locked {
				t.Fatalf("the Core import is not a direct dependency at its locked version: got %v want %v", got, locked)
			}
			if got := packages[""].(map[string]any)["dependencies"].(map[string]any)["@inertiajs/core"]; got != locked {
				t.Fatalf("npm root lock does not match the manifest: got %v want %v", got, locked)
			}
			// Dependency selection, integrity, unknown metadata and formatting
			// must remain byte-identical apart from the one root declaration.
			afterLock, err := os.ReadFile(filepath.Join(root, "package-lock.json"))
			if err != nil {
				t.Fatal(err)
			}
			addition := []byte("\n        \"@inertiajs/core\": \"" + locked.(string) + "\",")
			if !bytes.Equal(bytes.Replace(afterLock, addition, nil, 1), beforeLock) {
				t.Fatal("recording the direct dependency rewrote unrelated lockfile bytes")
			}
		})
	}
}

func TestRecordPreservesExplicitInertiaDependency(t *testing.T) {
	for _, section := range []string{"dependencies", "devDependencies", "optionalDependencies"} {
		t.Run(section, func(t *testing.T) {
			root := t.TempDir()
			manifest := `{"dependencies":{"@inertiajs/react":"^3.3.1"},"custom":{"number":1e3}}`
			if section == "dependencies" {
				manifest = strings.Replace(manifest, `"@inertiajs/react":"^3.3.1"`, `"@inertiajs/react":"^3.3.1","@inertiajs/core":"~3.3.1"`, 1)
			} else {
				manifest = strings.Replace(manifest, `,"custom"`, `,"`+section+`":{"@inertiajs/core":"~3.3.1"},"custom"`, 1)
			}
			if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(manifest), 0644); err != nil {
				t.Fatal(err)
			}
			if err := Record(root, "pnpm@10.11.0"); err != nil {
				t.Fatal(err)
			}
			after, _ := os.ReadFile(filepath.Join(root, "package.json"))
			if string(bytes.Replace(after, []byte(`"packageManager": "pnpm@10.11.0",`), nil, 1)) != manifest {
				t.Fatal("changed an explicit app dependency or unrelated formatting")
			}
		})
	}
}

func TestRecordPreservesCRLFDependencyMetadata(t *testing.T) {
	root := t.TempDir()
	manifest := "{\r\n  \"dependencies\": {\r\n    \"@inertiajs/react\": \"^3.3.1\"\r\n  },\r\n  \"custom\": 1e3\r\n}\r\n"
	lock := "{\r\n  \"lockfileVersion\": 3,\r\n  \"packages\": {\r\n    \"\": {\r\n      \"dependencies\": {\r\n        \"@inertiajs/react\": \"^3.3.1\"\r\n      }\r\n    },\r\n    \"node_modules/@inertiajs/react\": {\"dependencies\": {\"@inertiajs/core\": \"3.11.0\"}},\r\n    \"node_modules/@inertiajs/core\": {\"version\": \"3.11.0\", \"custom\": 1e3}\r\n  }\r\n}\r\n"
	for name, raw := range map[string]string{"package.json": manifest, "package-lock.json": lock} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(raw), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := Record(root, "pnpm@10.11.0"); err != nil {
		t.Fatal(err)
	}
	afterManifest, _ := os.ReadFile(filepath.Join(root, "package.json"))
	restoredManifest := strings.Replace(string(afterManifest), "\r\n  \"packageManager\": \"pnpm@10.11.0\",", "", 1)
	restoredManifest = strings.Replace(restoredManifest, "\r\n    \"@inertiajs/core\": \"3.11.0\",", "", 1)
	afterLock, _ := os.ReadFile(filepath.Join(root, "package-lock.json"))
	restoredLock := strings.Replace(string(afterLock), "\r\n        \"@inertiajs/core\": \"3.11.0\",", "", 1)
	if restoredManifest != manifest || restoredLock != lock {
		t.Fatal("recording dependencies rewrote CRLF formatting or unrelated number literals")
	}
}

func TestRecordRefusesUnverifiableInertiaLockBeforeChanges(t *testing.T) {
	for _, lock := range []string{
		"",
		`{"lockfileVersion":3,"packages":{}}`,
		`{"lockfileVersion":3,"packages":{"":{"dependencies":{"@inertiajs/react":"^3.3.1"}},"node_modules/@inertiajs/react":{"dependencies":{"@inertiajs/core":"3.11.0"}},"node_modules/@inertiajs/core":{"version":"latest"}}}`,
		`{"lockfileVersion":3,"packages":{"":{"dependencies":{"@inertiajs/react":"^3.3.1"}},"node_modules/@inertiajs/react":{"dependencies":{"@inertiajs/core":"3.11.0"}},"node_modules/@inertiajs/react/node_modules/@inertiajs/core":{"version":"3.11.0"},"node_modules/@inertiajs/core":{"version":"4.0.0"}}}`,
	} {
		root := t.TempDir()
		manifest := `{"dependencies":{"@inertiajs/react":"^3.3.1"},"overrides":{"minimatch@^10":"^11.0.1"}}`
		if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(manifest), 0644); err != nil {
			t.Fatal(err)
		}
		if lock != "" {
			if err := os.WriteFile(filepath.Join(root, "package-lock.json"), []byte(lock), 0644); err != nil {
				t.Fatal(err)
			}
		}
		if err := Record(root, "pnpm@11.25.0"); err == nil || !strings.Contains(err.Error(), "@inertiajs/core") {
			t.Fatalf("accepted unverifiable Core dependency lock: %v", err)
		}
		if after, _ := os.ReadFile(filepath.Join(root, "package.json")); string(after) != manifest {
			t.Fatal("refusal changed package.json")
		}
		if after, _ := os.ReadFile(filepath.Join(root, "package-lock.json")); string(after) != lock {
			t.Fatal("refusal changed package-lock.json")
		}
		if _, err := os.Stat(filepath.Join(root, "pnpm-workspace.yaml")); !os.IsNotExist(err) {
			t.Fatal("refusal published pnpm configuration")
		}
	}
}

func readDependencyDocument(t *testing.T, root, name string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	return result
}
