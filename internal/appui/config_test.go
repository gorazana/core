package appui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUIConfigPreservesAppMetadataAndRecordedManager(t *testing.T) {
	for _, manager := range []string{"npm", "pnpm"} {
		t.Run(manager, func(t *testing.T) {
			root := t.TempDir()
			writeFixture(t, root, "package.json", `{"name":"kept-app","packageManager":"`+manager+`@10.0.0","private":true,"custom":{"keep":true,"integer":9007199254740993},"scripts":{"types":"node custom-types.mjs","build":"vite build"},"dependencies":{"react":"^19.2.0"}}`)
			writeFixture(t, root, "vite.config.ts", "import react from '@vitejs/plugin-react'\nexport default { plugins: [react()], server: { host: '127.0.0.1' } }\n")
			writeFixture(t, root, "tsconfig.json", `{"compilerOptions":{"strict":true,"types":["node"]},"include":["custom/**/*"],"exclude":["private"],"metadata":{"integer":9007199254740993}}`)
			selected, _ := Select("react")
			files, err := renderConfig(root, manager, selected)
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"package.json", "tsconfig.json"} {
				if !strings.Contains(string(files[name]), "9007199254740993") {
					t.Fatalf("rounded host metadata in %s: %s", name, files[name])
				}
			}
			var pkg map[string]any
			if err := json.Unmarshal(files["package.json"], &pkg); err != nil {
				t.Fatal(err)
			}
			if pkg["name"] != "kept-app" || pkg["packageManager"] != manager+"@10.0.0" || pkg["custom"].(map[string]any)["keep"] != true {
				t.Fatal("discarded host package metadata")
			}
			if pkg["scripts"].(map[string]any)["types"] != "node custom-types.mjs && "+manager+" run ui:generate" {
				t.Fatalf("wrong manager-aware generation: %v", pkg["scripts"])
			}
			if pkg["dependencies"].(map[string]any)[ReactPackage] != selected.npmReference() {
				t.Fatal("missing immutable dependency")
			}
			if !strings.Contains(string(files["vite.config.ts"]), "reactKit({ activeModules: activeReactModules() })") || !strings.Contains(string(files["vite.config.ts"]), "host: '127.0.0.1'") {
				t.Fatal("discarded Vite options")
			}
			for _, data := range []string{"custom/**/*", "private", "@gorazana/ui-react/vite-client", "ui/generated/**/*"} {
				if !strings.Contains(string(files["tsconfig.json"]), data) {
					t.Fatalf("missing tsconfig value %q", data)
				}
			}
			for name, data := range files {
				writeFixture(t, root, name, string(data))
			}
			again, err := renderConfig(root, manager, selected)
			if err != nil {
				t.Fatal(err)
			}
			for name, data := range files {
				if string(again[name]) != string(data) {
					t.Fatalf("config not idempotent: %s", name)
				}
			}
		})
	}
}

func TestUIConfigRefusesAmbiguousViteWithoutChangingFiles(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "package.json", `{"scripts":{"types":"tsc"}}`)
	writeFixture(t, root, "vite.config.ts", "export default makeCustomConfig()\n")
	writeFixture(t, root, "tsconfig.json", `{}`)
	selection, _ := Select("react")
	if _, err := renderConfig(root, "npm", selection); err == nil || !strings.Contains(err.Error(), "Vite") {
		t.Fatalf("missing actionable Vite refusal: %v", err)
	}
	data, _ := os.ReadFile(filepath.Join(root, "vite.config.ts"))
	if string(data) != "export default makeCustomConfig()\n" {
		t.Fatal("changed unknown Vite config")
	}
}
