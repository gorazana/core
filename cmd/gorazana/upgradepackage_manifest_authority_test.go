package main

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorazana/core/internal/upgradepkg"
)

func TestUpgradeManifestAuthorityFilesRejectSymlinksAndNonregularMetadata(t *testing.T) {
	for _, location := range []string{"module", "module/manifest", "module/manifest/capabilities.json", "go.mod"} {
		t.Run(location, func(t *testing.T) {
			root := upgradeCoreAuthorityFixture(t)
			path := filepath.Join(root, filepath.FromSlash(location))
			moved := filepath.Join(t.TempDir(), "metadata")
			if err := os.Rename(path, moved); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(moved, path); err != nil {
				t.Fatal(err)
			}
			name := "module/manifest/capabilities.json"
			if location == "go.mod" {
				name = "go.mod"
			}
			if _, err := readPackageAuthorityFile(root, name); err == nil || !strings.Contains(err.Error(), "without symlinks") {
				t.Fatalf("accepted symlinked authority %s: %v", location, err)
			}
		})
	}
	t.Run("directory as document", func(t *testing.T) {
		root := t.TempDir()
		if err := os.Mkdir(filepath.Join(root, "module.json"), 0700); err != nil {
			t.Fatal(err)
		}
		if _, err := readPackageAuthorityFile(root, "module.json"); err == nil {
			t.Fatal("accepted a directory as module metadata")
		}
	})
	t.Run("oversized metadata", func(t *testing.T) {
		root := t.TempDir()
		writeReleaseTestFile(t, filepath.Join(root, "module.json"), strings.Repeat(" ", (8<<20)+1))
		if _, err := readPackageAuthorityFile(root, "module.json"); err == nil || !strings.Contains(err.Error(), "size limit") {
			t.Fatalf("accepted oversized metadata: %v", err)
		}
	})
}

func TestUpgradePackageInvalidAuthorityDoesNotWriteStage(t *testing.T) {
	packageReleaseTool(t)
	for _, scenario := range []string{
		"wrong core source identity", "wrong table release", "symlinked table", "wrong provider source identity",
		"wrong replacement source identity", "wrong provider manifest identity", "missing provider manifest identity",
		"symlinked provider manifest", "duplicate inventory", "different main inventory",
	} {
		t.Run(scenario, func(t *testing.T) {
			root := upgradePackageVerificationFixture(t)
			writeReleaseTestFile(t, filepath.Join(root, "go.mod"), strings.ReplaceAll(readReleaseTestFile(t, root, "go.mod"), "v0.6.0", "v0.8.0"))
			raw := readReleaseTestFile(t, root, "module.json")
			writeReleaseTestFile(t, filepath.Join(root, "module.json"), strings.Replace(raw, `"bindings": []`, `"bindings": ["external.lookup"]`, 1))
			writeReleaseTestFile(t, filepath.Join(root, "go.sum"), "preserve original checksums\n")
			writeReleaseTestFile(t, filepath.Join(root, "migration.go"), "package inventory\n")
			coreSource := upgradeCoreAuthorityFixture(t)
			t.Setenv("GORAZANA_UPGRADE_CORE_SOURCE", coreSource)
			provider := t.TempDir()
			providerJSON := `{"schema":2,"key":"external","package":"example.test/external","version":"9.7.6","core":"^0.8.0","title":"External","summary":"Version authority.","provides":[{"capability":"external.lookup","version":"2.4"}]}`
			writeReleaseTestFile(t, filepath.Join(provider, "go.mod"), "module example.test/external\n\ngo 1.26.11\n")
			writeReleaseTestFile(t, filepath.Join(provider, "module.json"), providerJSON)
			selected := map[string]any{"Path": "example.test/external", "Version": "v9.7.6", "Dir": provider}
			switch scenario {
			case "wrong core source identity":
				writeReleaseTestFile(t, filepath.Join(coreSource, "go.mod"), "module example.test/fork\n\ngo 1.26.11\n")
			case "wrong table release":
				path := filepath.Join(coreSource, "module", "manifest", "capabilities.json")
				writeReleaseTestFile(t, path, strings.Replace(readReleaseTestFile(t, coreSource, "module/manifest/capabilities.json"), "v0.8.0", "v0.9.0", 1))
			case "symlinked table":
				replaceAuthorityWithSymlink(t, filepath.Join(coreSource, "module", "manifest", "capabilities.json"))
			case "wrong provider source identity", "wrong replacement source identity":
				writeReleaseTestFile(t, filepath.Join(provider, "go.mod"), "module example.test/fork\n\ngo 1.26.11\n")
				if scenario == "wrong replacement source identity" {
					selected["Dir"] = ""
					selected["Replace"] = map[string]any{"Path": "../fork", "Dir": provider}
				}
			case "wrong provider manifest identity":
				writeReleaseTestFile(t, filepath.Join(provider, "module.json"), strings.Replace(providerJSON, "example.test/external", "example.test/forged", 1))
			case "missing provider manifest identity":
				writeReleaseTestFile(t, filepath.Join(provider, "module.json"), strings.Replace(providerJSON, `"package":"example.test/external",`, "", 1))
			case "symlinked provider manifest":
				replaceAuthorityWithSymlink(t, filepath.Join(provider, "module.json"))
			case "duplicate inventory":
				selected["Path"] = "github.com/gorazana/inventory"
			case "different main inventory":
				selected["Main"] = true
			}
			list := filepath.Join(t.TempDir(), "modules.json")
			data, err := json.Marshal(selected)
			if err != nil {
				t.Fatal(err)
			}
			writeReleaseTestFile(t, list, string(data))
			t.Setenv("GORAZANA_UPGRADE_PROVIDER_LIST", list)
			before := map[string]string{}
			for _, name := range []string{"module.json", "go.mod", "go.sum", "migration.go"} {
				before[name] = readReleaseTestFile(t, root, name)
			}
			if err := migratePackageRelease(root, "v0.8.0", "", packageReleaseRules()); err == nil {
				t.Fatal("invalid authority allowed a recorded upgrade")
			}
			for name, want := range before {
				if got := readReleaseTestFile(t, root, name); got != want {
					t.Fatalf("invalid authority changed %s", name)
				}
			}
			if _, err := os.Stat(filepath.Join(root, "stages.log")); !os.IsNotExist(err) {
				t.Fatalf("verification ran despite invalid authority: %v", err)
			}
		})
	}
}

func replaceAuthorityWithSymlink(t *testing.T, path string) {
	t.Helper()
	moved := filepath.Join(t.TempDir(), "original")
	if err := os.Rename(path, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(moved, path); err != nil {
		t.Fatal(err)
	}
}

func TestUpgradeManifestOwnerMigrationDoesNotResolveAuthority(t *testing.T) {
	root := upgradePackageVerificationFixture(t)
	raw := readReleaseTestFile(t, root, "module.json")
	raw = strings.Replace(raw, `"schema": 1`, `"schema": 1, "kind": "target", "target": {"files": [{"source": "templates/native.go", "destination": "cmd/native/main.go"}]}`, 1)
	// Target modes need the owner's decision. A missing Go tool must not hide
	// that known instruction behind unrelated capability-resolution work.
	t.Setenv("PATH", t.TempDir())
	source := upgradepkg.Source{File: filepath.Join(root, "module.json"), Data: []byte(raw)}
	plan, err := planPackageManifest(root, source, "github.com/gorazana/inventory", "v0.8.0", "", "")
	if err != nil || len(plan.Edits) != 0 || len(plan.Diagnostics) != 1 || plan.Diagnostics[0].RuleID != "v0.8.0-manifest-target" {
		t.Fatalf("owner-only migration invoked capability lookup: plan=%+v err=%v", plan, err)
	}
	if string(source.Data) != raw {
		t.Fatal("manual target diagnostic changed its input")
	}
}

func TestUpgradeManifestAuthorityFailureKeepsLocatedDiagnosticAndCause(t *testing.T) {
	root := upgradePackageVerificationFixture(t)
	raw := strings.Replace(readReleaseTestFile(t, root, "module.json"), `"bindings": []`, `"bindings": ["external.unknown"]`, 1)
	writeReleaseTestFile(t, filepath.Join(root, "module.json"), raw)
	writeReleaseTestFile(t, filepath.Join(root, "go.sum"), "original checksums\n")
	before := map[string]string{}
	for _, name := range []string{"module.json", "go.mod", "go.sum"} {
		before[name] = readReleaseTestFile(t, root, name)
	}
	t.Setenv("PATH", t.TempDir())
	source := upgradepkg.Source{File: filepath.Join(root, "module.json"), Data: []byte(raw)}
	first, err := upgradepkg.PlanManifest(source, upgradepkg.ManifestOptions{Package: "github.com/gorazana/inventory", Release: "v0.8.0"})
	if err != nil || len(first.Diagnostics) != 1 {
		t.Fatalf("fixture must have exactly one unresolved capability: %+v %v", first, err)
	}
	plan, err := planPackageManifest(root, source, "github.com/gorazana/inventory", "v0.8.0", "", "")
	if err == nil || len(plan.Edits) != 0 || !strings.Contains(err.Error(), packageManifestDiagnostics(first.Diagnostics).Error()) || !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("lost located manual instruction or original lookup cause: plan=%+v err=%v", plan, err)
	}
	for name, want := range before {
		if got := readReleaseTestFile(t, root, name); got != want {
			t.Fatalf("failed authority resolution changed %s", name)
		}
	}
}
