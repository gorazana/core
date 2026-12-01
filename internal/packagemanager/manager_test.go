package packagemanager

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManagerDeclaration(t *testing.T) {
	for _, name := range []string{"npm", "pnpm"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "package.json")
			if err := os.WriteFile(path, []byte("{\n  \"scripts\": {\"types\": \"npm run routes\"}\n}\n"), 0644); err != nil {
				t.Fatal(err)
			}
			if err := Record(root, name+"@10.1.0"); err != nil {
				t.Fatal(err)
			}
			got, err := Name(root)
			if err != nil || got != name {
				t.Fatalf("%s %v", got, err)
			}
			raw, _ := os.ReadFile(path)
			if !strings.Contains(string(raw), name+" run routes") {
				t.Fatal(string(raw))
			}
		})
	}
	root := t.TempDir()
	if name, err := Name(root); name != "npm" || err != nil {
		t.Fatal(name, err)
	}
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte("{\"packageManager\":\"bun@1.0.0\"}"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Name(root); err == nil {
		t.Fatal("accepted Bun")
	}
}
