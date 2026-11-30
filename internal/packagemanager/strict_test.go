package packagemanager

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNameRequiresAnExactSupportedDeclaration(t *testing.T) {
	for _, test := range []struct {
		name, manifest, want string
	}{
		{"legacy", `{}`, "npm"},
		{"npm", `{"packageManager":"npm@10.9.4"}`, "npm"},
		{"pnpm", `{"packageManager":"pnpm@10.1.0"}`, "pnpm"},
		{"prerelease", `{"packageManager":"pnpm@10.1.0-rc.1+sha512.abcd"}`, "pnpm"},
		{"bun", `{"packageManager":"bun@1.0.0"}`, ""},
		{"empty", `{"packageManager":""}`, ""},
		{"name only", `{"packageManager":"pnpm"}`, ""},
		{"tag", `{"packageManager":"npm@latest"}`, ""},
		{"range", `{"packageManager":"npm@^10.9.4"}`, ""},
		{"major", `{"packageManager":"npm@10"}`, ""},
		{"minor", `{"packageManager":"npm@10.9"}`, ""},
		{"leading zero", `{"packageManager":"npm@010.9.4"}`, ""},
		{"prerelease zero", `{"packageManager":"npm@10.9.4-01"}`, ""},
		{"version prefix", `{"packageManager":"npm@v10.9.4"}`, ""},
		{"null declaration", `{"packageManager":null}`, ""},
		{"number declaration", `{"packageManager":10}`, ""},
		{"null manifest", `null`, ""},
		{"array manifest", `[]`, ""},
		{"trailing document", `{} {}`, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(test.manifest), 0644); err != nil {
				t.Fatal(err)
			}
			got, err := Name(root)
			if test.want == "" {
				if err == nil {
					t.Fatalf("accepted invalid package.json: %s", test.manifest)
				}
			} else if err != nil || got != test.want {
				t.Fatalf("Name = %q, %v; want %q", got, err, test.want)
			}
		})
	}
}

func TestRecordRejectsInvalidDeclarationsBeforeWriting(t *testing.T) {
	for _, declaration := range []string{"bun@1.0.0", "npm", "npm@latest", "pnpm@^10.1.0", "pnpm@10", "pnpm@10.1", "npm@01.2.3", "npm@1.2.3-01", "npm@1.2.3 ", "npm@1.2.3&&echo"} {
		t.Run(declaration, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "package.json")
			before := []byte("{\n  \"scripts\": {\"types\": \"npm run routes\"}\n}\n")
			if err := os.WriteFile(path, before, 0644); err != nil {
				t.Fatal(err)
			}
			if err := Record(root, declaration); err == nil {
				t.Fatalf("accepted %q", declaration)
			}
			after, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatalf("invalid declaration changed package.json: %s, %v", after, err)
			}
		})
	}
}

func TestRecordChangesOnlyScriptCommandsAndPreservesFormatting(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "package.json")
	before := "{\r\n\t\"description\" : \"npm run help\",\r\n\t\"scripts\" : {\r\n\t\t\"types\" : \"npm run modules:sync && tygo generate && npm run routes\",\r\n\t\t\"existing\" : \"pnpm run build\",\r\n\t\t\"example\" : \"echo \\\"npm run example && npm run example\\\"\"\r\n\t},\r\n\t\"custom\" : { \"command\" : \"npm run example\", \"number\" : 1e3 }\r\n}\r\n"
	if err := os.WriteFile(path, []byte(before), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Record(root, "pnpm@10.1.0"); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		PackageManager string
		Description    string
		Scripts        map[string]string
		Custom         map[string]any
	}
	if err := json.Unmarshal(after, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.PackageManager != "pnpm@10.1.0" || manifest.Description != "npm run help" || manifest.Custom["command"] != "npm run example" {
		t.Fatalf("unrelated metadata changed: %s", after)
	}
	if got := manifest.Scripts["types"]; got != "pnpm run modules:sync && tygo generate && pnpm run routes" {
		t.Fatalf("nested commands = %q", got)
	}
	if manifest.Scripts["existing"] != "pnpm run build" || manifest.Scripts["example"] != `echo "npm run example && npm run example"` {
		t.Fatalf("rewrote an existing pnpm command or quoted text: %#v", manifest.Scripts)
	}
	restored := strings.Replace(string(after), "\r\n\t\"packageManager\": \"pnpm@10.1.0\",", "", 1)
	restored = strings.Replace(restored, "pnpm run modules:sync && tygo generate && pnpm run routes", "npm run modules:sync && tygo generate && npm run routes", 1)
	if restored != before {
		t.Fatalf("formatting or unrelated bytes changed: %q", after)
	}
}

func TestRecordDoesNotRewriteScriptsForNPM(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "package.json")
	if err := os.WriteFile(path, []byte(`{"scripts":{"types":"npm run routes","other":"pnpm run build"}}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Record(root, "npm@10.9.4"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"scripts":{"types":"npm run routes","other":"pnpm run build"}`) {
		t.Fatalf("rewrote npm scripts: %s", raw)
	}
}
