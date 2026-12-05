package appui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixtureManifest(t *testing.T) ([]byte, []byte) {
	t.Helper()
	manifest, err := os.ReadFile("testdata/react/dist/install.json")
	if err != nil {
		t.Fatal(err)
	}
	client, err := os.ReadFile("testdata/react/dist/renderers/generated/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	return manifest, client
}

func TestPublishedReactManifestIdentityAndPaths(t *testing.T) {
	raw, client := fixtureManifest(t)
	manifest, err := decodeManifest(raw, client)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.ID != "react" || manifest.KitID != "gorazana.react" || manifest.Version != "0.2.0" || manifest.Core != "^0.8.0" || manifest.ClientContractDigest != "7158036c07242d04e5dd8c9da827e8166dbe2792e6b35d25d3ec99709ccdc741" {
		t.Fatalf("wrong published identity: %+v", manifest)
	}
	if len(manifest.Assets) != 77 || len(manifest.Plugins) != 7 || len(manifest.Templates) != 3 {
		t.Fatalf("incomplete published manifest")
	}
	for _, mutate := range []func(map[string]any){
		func(m map[string]any) { m["schema"] = 2 },
		func(m map[string]any) { m["kitId"] = "other.react" },
		func(m map[string]any) { m["core"] = ">=0.3.0" },
		func(m map[string]any) { m["clientContractDigest"] = strings.Repeat("0", 64) },
		func(m map[string]any) { m["unexpected"] = true },
		func(m map[string]any) { m["assets"].([]any)[0].(map[string]any)["destination"] = "../outside.svg" },
		func(m map[string]any) { m["assets"].([]any)[0].(map[string]any)["source"] = "/outside.svg" },
		func(m map[string]any) { m["plugins"].([]any)[0].(map[string]any)["entry"] = "./untrusted.js" },
	} {
		var changed map[string]any
		if err := json.Unmarshal(raw, &changed); err != nil {
			t.Fatal(err)
		}
		mutate(changed)
		data, _ := json.Marshal(changed)
		if _, err := decodeManifest(data, client); err == nil {
			t.Fatalf("accepted altered manifest: %s", data)
		}
	}
	if _, err := decodeManifest(append(raw, []byte("{}")...), client); err == nil {
		t.Fatal("accepted trailing JSON")
	}
	duplicate := strings.Replace(string(raw), `"schema": 1`, `"schema": 1, "schema": 1`, 1)
	if _, err := decodeManifest([]byte(duplicate), client); err == nil {
		t.Fatal("accepted repeated property")
	}
	var altered map[string]any
	if err := json.Unmarshal(client, &altered); err != nil {
		t.Fatal(err)
	}
	altered["types"].([]any)[0].(map[string]any)["optionsContract"] = strings.Repeat("a", 64)
	changedClient, _ := json.Marshal(altered)
	if _, err := decodeManifest(raw, changedClient); err == nil {
		t.Fatal("accepted altered client types under an unchanged contract digest")
	}
}

func TestKitSelectorPinsPublishedCandidate(t *testing.T) {
	selected, err := Select("react")
	if err != nil {
		t.Fatal(err)
	}
	if selected.Commit != "aa7bc52f5d3d0de323050cd37b2fba4c0257da8c" || selected.Package != "@gorazana/ui-react" || selected.GoModule != "github.com/gorazana/ui-react" {
		t.Fatalf("unpublished selection: %+v", selected)
	}
	for _, kit := range []string{"", "vue", "react@main", "../react", "react;echo unsafe"} {
		if _, err := Select(kit); err == nil || !strings.Contains(err.Error(), "react") {
			t.Fatalf("unsupported %q diagnostic: %v", kit, err)
		}
	}
}

func TestDependencyLockMustResolveExactKitCommit(t *testing.T) {
	for _, manager := range []string{"npm", "pnpm"} {
		t.Run(manager, func(t *testing.T) {
			root := t.TempDir()
			ref := "git+https://github.com/gorazana/ui-react.git#" + ReactCommit
			filename, data := "package-lock.json", `{"lockfileVersion":3,"packages":{"":{"dependencies":{"@gorazana/ui-react":"`+ref+`"}},"node_modules/@gorazana/ui-react":{"version":"0.2.0","resolved":"`+ref+`"}}}`
			if manager == "pnpm" {
				filename = "pnpm-lock.yaml"
				data = "lockfileVersion: '9.0'\nimporters:\n  .:\n    dependencies:\n      '@gorazana/ui-react':\n        specifier: " + ref + "\n        version: https://github.com/gorazana/ui-react.git#" + ReactCommit + "\n"
			}
			if err := os.WriteFile(filepath.Join(root, filename), []byte(data), 0644); err != nil {
				t.Fatal(err)
			}
			if err := verifyNPMLock(root, manager, ReactCommit); err != nil {
				t.Fatal(err)
			}
			data = strings.ReplaceAll(data, ReactCommit, strings.Repeat("a", 40))
			if err := os.WriteFile(filepath.Join(root, filename), []byte(data), 0644); err != nil {
				t.Fatal(err)
			}
			if err := verifyNPMLock(root, manager, ReactCommit); err == nil {
				t.Fatal("accepted another Git revision")
			}
		})
	}
}
