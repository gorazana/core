package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorazana/core/internal/clioutput"
	"github.com/gorazana/core/module/manifest"
)

func upgradeCoreAuthorityFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "module", "manifest"), 0700); err != nil {
		t.Fatal(err)
	}
	writeReleaseTestFile(t, filepath.Join(dir, "go.mod"), "module github.com/gorazana/core\n\ngo 1.26.11\n")
	writeReleaseTestFile(t, filepath.Join(dir, "module", "manifest", "capabilities.json"), `{"schema":1,"release":"v0.8.0","capabilities":[{"name":"security.permission_checker","version":"1.0","previous_names":[]}]}`)
	return dir
}

func TestUpgradePackageManifestConvertsOnlyAtV080(t *testing.T) {
	packageReleaseTool(t)
	dir := upgradePackageVerificationFixture(t)
	writeReleaseTestFile(t, filepath.Join(dir, "go.sum"), "original sums\n")
	if err := migratePackageRelease(dir, "v0.8.2", "", packageReleaseRules()); err != nil {
		t.Fatal(err)
	}
	raw := []byte(readReleaseTestFile(t, dir, "module.json"))
	m, err := manifest.Decode(bytes.NewReader(raw))
	if err != nil || m.Package != "github.com/gorazana/inventory" || m.Core != "^0.8.2" {
		t.Fatalf("final manifest: %+v, %v", m, err)
	}
	if len(m.Provides) != 1 || m.Provides[0].Capability != "inventory.controller" || m.Provides[0].Version != (manifest.APIVersion{Major: 1}) {
		t.Fatalf("own contract conversion: %+v", m.Provides)
	}
	var want strings.Builder
	for _, stage := range []struct{ pin, schema, core string }{{"v0.7.0", "1", "^0.7.0"}, {"v0.8.0", "2", "^0.8.0"}, {"v0.8.2", "2", "^0.8.2"}} {
		for _, command := range []string{"build", "vet", "test"} {
			want.WriteString(stage.pin + " " + command + " " + stage.schema + " " + stage.core + "\n")
		}
	}
	if got := readReleaseTestFile(t, dir, "manifest-stages.log"); got != want.String() {
		t.Fatalf("manifest and pin did not advance together:\n%s\nwant:\n%s", got, &want)
	}
	if got := readReleaseTestFile(t, dir, "go.sum"); got != "original sums\n" {
		t.Fatalf("authority lookup changed source checksums: %q", got)
	}
}

func TestUpgradePackageManifestUnknownVersionPreservesCompletedStage(t *testing.T) {
	packageReleaseTool(t)
	dir := upgradePackageVerificationFixture(t)
	raw := readReleaseTestFile(t, dir, "module.json")
	raw = strings.Replace(raw, `"bindings": []`, `"bindings": ["external.lookup"]`, 1)
	writeReleaseTestFile(t, filepath.Join(dir, "module.json"), raw)
	writeReleaseTestFile(t, filepath.Join(dir, "go.sum"), "original sums\n")
	file := filepath.Join(dir, "migration.go")
	writeReleaseTestFile(t, file, "package inventory\nimport h \"github.com/gorazana/core/http\"\nfunc id(ctx any) string { return h.CorrelationID(ctx) }\n")
	var out bytes.Buffer
	clioutput.Configure(&clioutput.Settings{Out: &out, NoColor: true})
	defer clioutput.Configure(nil)
	err := migratePackageRelease(dir, "v0.8.0", "", packageReleaseRules())
	if err == nil || !strings.Contains(err.Error(), "module.json:") || !strings.Contains(err.Error(), "external.lookup") || !strings.Contains(err.Error(), "guide:") {
		t.Fatalf("missing located manual diagnostic: %v", err)
	}
	if strings.Contains(out.String(), "Package migrated") {
		t.Fatal("unresolved upgrade was recorded as complete")
	}
	if got := readReleaseTestFile(t, dir, "stages.log"); got != "v0.7.0 build\nv0.7.0 vet\nv0.7.0 test\n" {
		t.Fatalf("verification advanced into unresolved stage: %q", got)
	}
	if got := readReleaseTestFile(t, dir, "module.json"); got != strings.Replace(raw, "^0.6.0", "^0.7.0", 1) {
		t.Fatalf("unresolved stage changed historical manifest:\n%s", got)
	}
	if got := readReleaseTestFile(t, dir, "go.mod"); !strings.Contains(got, "github.com/gorazana/core v0.7.0") || strings.Contains(got, "v0.8.0") {
		t.Fatalf("unresolved stage advanced pin:\n%s", got)
	}
	if got := readReleaseTestFile(t, dir, "migration.go"); !strings.Contains(got, "scope.From(ctx).Correlation") {
		t.Fatalf("lost completed v0.7 source edits:\n%s", got)
	}
	if got := readReleaseTestFile(t, dir, "go.sum"); got != "original sums\n" {
		t.Fatalf("planning changed source checksums: %q", got)
	}

	// A subsequently installed provider supplies interface 2.4. Its package
	// release is deliberately 9.7.6, which must not become the required major.
	provider := t.TempDir()
	writeReleaseTestFile(t, filepath.Join(provider, "go.mod"), "module example.test/external\n\ngo 1.26.11\n")
	writeReleaseTestFile(t, filepath.Join(provider, "module.json"), `{"schema":2,"key":"external","package":"example.test/external","version":"9.7.6","core":"^0.8.0","title":"External","summary":"Version authority.","provides":[{"capability":"external.lookup","version":"2.4"}]}`)
	list := filepath.Join(t.TempDir(), "modules.json")
	data, err := json.Marshal(map[string]string{"Path": "example.test/external", "Version": "v9.7.6", "Dir": provider})
	if err != nil {
		t.Fatal(err)
	}
	writeReleaseTestFile(t, list, string(data))
	t.Setenv("GORAZANA_UPGRADE_PROVIDER_LIST", list)
	if err := migratePackageRelease(dir, "v0.8.0", "", packageReleaseRules()); err != nil {
		t.Fatal(err)
	}
	m, err := manifest.Decode(strings.NewReader(readReleaseTestFile(t, dir, "module.json")))
	if err != nil || len(m.Requires) != 1 || m.Requires[0].Capability != "external.lookup" || m.Requires[0].Range != "^2" {
		t.Fatalf("retry did not use installed interface version: %+v, %v", m.Requires, err)
	}
}

func TestUpgradePackageManifestPlanningFailureLeavesEveryInput(t *testing.T) {
	for _, bad := range []string{"unknown capability", "unknown schema", "malformed source"} {
		t.Run(bad, func(t *testing.T) {
			packageReleaseTool(t)
			dir := upgradePackageVerificationFixture(t)
			raw := readReleaseTestFile(t, dir, "module.json")
			switch bad {
			case "unknown capability":
				raw = strings.Replace(raw, `"bindings": []`, `"bindings": ["external.unknown"]`, 1)
			case "unknown schema":
				raw = strings.Replace(raw, `"schema": 1`, `"schema": 3`, 1)
			case "malformed source":
				raw = strings.TrimSpace(raw) + " {}"
			}
			writeReleaseTestFile(t, filepath.Join(dir, "module.json"), raw)
			writeReleaseTestFile(t, filepath.Join(dir, "go.mod"), strings.ReplaceAll(readReleaseTestFile(t, dir, "go.mod"), "v0.6.0", "v0.8.0"))
			writeReleaseTestFile(t, filepath.Join(dir, "go.sum"), "keep sums\n")
			writeReleaseTestFile(t, filepath.Join(dir, "migration.go"), "package inventory\nimport h \"github.com/gorazana/core/http\"\nfunc id(ctx any) string { return h.CorrelationID(ctx) }\n")
			before := map[string]string{}
			for _, name := range []string{"module.json", "go.mod", "go.sum", "migration.go"} {
				before[name] = readReleaseTestFile(t, dir, name)
			}
			if err := migratePackageRelease(dir, "v0.8.0", "", packageReleaseRules()); err == nil {
				t.Fatal("invalid conversion succeeded")
			}
			for name, want := range before {
				if got := readReleaseTestFile(t, dir, name); got != want {
					t.Fatalf("planning failure changed %s", name)
				}
			}
			if _, err := os.Stat(filepath.Join(dir, "stages.log")); !os.IsNotExist(err) {
				t.Fatalf("verification ran before a valid conversion: %v", err)
			}
		})
	}
}
