package packagemanager

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLockedInertiaCoreUsesSelectedPNPMGraph(t *testing.T) {
	const lock = `lockfileVersion: '9.0'
importers:
  .:
    dependencies:
      '@inertiajs/react':
        specifier: ^3.3.1
        version: 3.11.0(react@19.2.1)
packages:
  '@inertiajs/react@3.11.0':
    resolution: {integrity: sha512-react}
  '@inertiajs/core@3.11.0':
    resolution: {integrity: sha512-core}
  '@inertiajs/core@4.0.0':
    resolution: {integrity: sha512-unrelated}
snapshots:
  '@inertiajs/react@3.11.0(react@19.2.1)':
    dependencies:
      '@inertiajs/core': 3.11.0(axios@1.15.2)
  '@inertiajs/core@3.11.0(axios@1.15.2)': {}
`
	for _, test := range []struct{ name, raw, want string }{
		{"selected graph", lock, "3.11.0"},
		{"missing selected snapshot", strings.Replace(lock, "'@inertiajs/react@3.11.0(react@19.2.1)':", "'@inertiajs/react@3.12.0(react@19.2.1)':", 1), ""},
		{"missing selected package", strings.Replace(lock, "'@inertiajs/core@3.11.0':", "'@inertiajs/core@3.10.0':", 1), ""},
		{"unsupported lock format", strings.Replace(lock, "'9.0'", "'6.0'", 1), ""},
		{"non-version selection", strings.ReplaceAll(lock, "3.11.0(axios@1.15.2)", "https://example.invalid/core.tgz"), ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "pnpm-lock.yaml")
			if err := os.WriteFile(path, []byte(test.raw), 0644); err != nil {
				t.Fatal(err)
			}
			got, err := LockedInertiaCore(root, "pnpm")
			if got != test.want || (err != nil) != (test.want == "") {
				t.Fatalf("locked selection = %q, %v; want %q", got, err, test.want)
			}
			if after, _ := os.ReadFile(path); string(after) != test.raw {
				t.Fatal("version lookup modified the app lock")
			}
		})
	}
}

func TestLockedInertiaCoreUsesActualNPMTemplate(t *testing.T) {
	root := t.TempDir()
	raw, err := os.ReadFile(filepath.Join("..", "..", "stubs", "package-lock.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "package-lock.json"), raw, 0644); err != nil {
		t.Fatal(err)
	}
	want := readDependencyDocument(t, root, "package-lock.json")["packages"].(map[string]any)["node_modules/@inertiajs/core"].(map[string]any)["version"].(string)
	if got, err := LockedInertiaCore(root, "npm"); err != nil || got != want {
		t.Fatalf("locked npm selection = %q, %v; want %q", got, err, want)
	}
}
