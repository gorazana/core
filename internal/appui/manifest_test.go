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
	if manifest.ID != "react" || manifest.KitID != "gorazana.react" || manifest.Version != "0.3.0" || manifest.Core != "^0.9.0" || manifest.ClientContractDigest != "39f4aa255e7edb2318e60af8ce3d6c50c930f6e313a029bed097ac8ce6b9139e" {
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
	if selected.Commit != "acefdff6838c9c26c676699be73ae50d5121ff8e" || selected.Package != "@gorazana/ui-react" || selected.GoModule != "github.com/gorazana/ui-react" {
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
			filename, data := "package-lock.json", `{"lockfileVersion":3,"packages":{"":{"dependencies":{"@gorazana/ui-react":"`+ref+`"}},"node_modules/@gorazana/ui-react":{"version":"0.3.0","resolved":"`+ref+`"}}}`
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

// Kit 0.3.0 changes the published client contract, so a lock or installed
// manifest recording a v0.8.x kit commit is rejected; only the current
// selection, with matching npm and Go identities, verifies.
func TestLockAcceptsOnlyRecordedKitCommits(t *testing.T) {
	raw, err := os.ReadFile("testdata/react/application-lock.json")
	if err != nil {
		t.Fatal(err)
	}
	const previous = "1458b0386555aa820ef76649cd2d4c35fc2ca018"
	for _, test := range []struct {
		name, npm, goCommit string
		ok                  bool
	}{
		{"current selection", ReactCommit, ReactCommit, true},
		{"v0.8.2 selection", previous, previous, false},
		{"v0.8.1 selection", "aa7bc52f5d3d0de323050cd37b2fba4c0257da8c", "aa7bc52f5d3d0de323050cd37b2fba4c0257da8c", false},
		{"other commit", strings.Repeat("a", 40), strings.Repeat("a", 40), false},
		{"diverged Go commit", previous, ReactCommit, false},
		{"diverged npm commit", ReactCommit, previous, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			data := strings.Replace(string(raw), `"commit": "`+ReactCommit+`"`, `"commit": "`+test.npm+`"`, 1)
			data = strings.Replace(data, `"commit": "`+ReactCommit+`"`, `"commit": "`+test.goCommit+`"`, 1)
			lock, err := decodeLock([]byte(data))
			if test.ok != (err == nil) {
				t.Fatalf("decodeLock accepted=%v, want %v: %v", err == nil, test.ok, err)
			}
			if test.ok && (lock.NPM.Commit != test.npm || lock.Go.Commit != test.goCommit) {
				t.Fatalf("decoded identity %+v %+v", lock.NPM, lock.Go)
			}
		})
	}
}

// The installed manifest verifies only against the current selection's
// published contract and Core token source.
func TestRecordedManifestMatchesItsCommitTokenSource(t *testing.T) {
	raw, client := fixtureManifest(t)
	legacy := strings.NewReplacer(
		"086bdb7d46243e0d8d95efbfc52491d011617e44", "784c7511e1cb3638c576a001c7e727b19a134fb8",
		"6dd085a91328bc89877bde0dcfdd835c1bd596b764f58b07bd7991236b6b455f", "4273913fc368ed00a84faffb83d235f5160418406a83556761d76b9a98b7c877",
	).Replace(string(raw))
	if legacy == string(raw) {
		t.Fatal("fixture does not name the current token source")
	}
	for _, test := range []struct {
		name, commit string
		data         []byte
		ok           bool
	}{
		{"current selection", ReactCommit, raw, true},
		{"current selection with earlier tokens", ReactCommit, []byte(legacy), false},
		{"v0.8.2 selection", "1458b0386555aa820ef76649cd2d4c35fc2ca018", raw, false},
		{"v0.8.1 selection", "aa7bc52f5d3d0de323050cd37b2fba4c0257da8c", []byte(legacy), false},
		{"unrecorded commit", strings.Repeat("a", 40), raw, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := decodeRecordedManifest(test.data, client, test.commit); test.ok != (err == nil) {
				t.Fatalf("accepted=%v, want %v: %v", err == nil, test.ok, err)
			}
		})
	}
}
