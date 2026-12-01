package apppackages

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func referenceFile(t *testing.T, root, name, body string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

func ownedReference(t *testing.T, root, name, body string) map[string]map[string]string {
	t.Helper()
	referenceFile(t, root, name, body)
	return map[string]map[string]string{"native": {name: targetHash([]byte(body))}}
}

func TestTargetReferencesProtectCustomGoSiblingsOnRemovalAndUpgrade(t *testing.T) {
	for _, declaration := range []string{
		"func main() {}",
		"type App struct{}",
		"var Prepared = 1",
		"const Version = 1",
		"type receiver struct{}; func (receiver) init() {}",
	} {
		for _, operation := range []string{"remove", "change", "rename"} {
			t.Run(declaration+"/"+operation, func(t *testing.T) {
				root := t.TempDir()
				body := "//go:build native\n\npackage main\n" + declaration + "\n"
				owned := ownedReference(t, root, "cmd/native/main.go", body)
				referenceFile(t, root, "cmd/native/custom.go", "//go:build native\n\npackage main\n// host extension\n")
				plans := map[string][]targetFile{"native": nil}
				switch operation {
				case "change":
					plans["native"] = []targetFile{{name: "cmd/native/main.go", data: []byte(body + "// changed implementation\n")}}
				case "rename":
					plans["native"] = []targetFile{{name: "cmd/desktop/main.go", data: []byte(body)}}
				}
				if err := checkTargetReferences(root, "example.com/app", owned, plans); err == nil || !strings.Contains(err.Error(), "cmd/native/custom.go") {
					t.Fatalf("custom sibling not protected: %v", err)
				}
				if got, err := os.ReadFile(filepath.Join(root, "cmd/native/main.go")); err != nil || string(got) != body {
					t.Fatalf("read-only guard changed source: %q, %v", got, err)
				}
			})
		}
	}
}

func TestTargetReferencesAllowUnchangedReaddWithCustomSibling(t *testing.T) {
	root := t.TempDir()
	body := "package main\nfunc main() {}\n"
	owned := ownedReference(t, root, "cmd/native/main.go", body)
	referenceFile(t, root, "cmd/native/custom.go", "package main\nfunc custom() { main() }\n")
	if err := checkTargetReferences(root, "example.com/app", owned, map[string][]targetFile{"native": {{name: "cmd/native/main.go", data: []byte(body)}}}); err != nil {
		t.Fatal(err)
	}
}

func TestTargetReferencesAllowImportAndInitOnlyConfigBridge(t *testing.T) {
	for _, bridge := range []string{
		"package config\nimport _ \"example.com/app/internal/nativeinit\"\n",
		"package config\nfunc init() {}\n",
		"package config\nvar _ = 1\nconst _ = 2\n",
	} {
		root := t.TempDir()
		owned := ownedReference(t, root, "config/native_target.go", bridge)
		referenceFile(t, root, "config/app.go", "package config\nvar AppName = \"host\"\n")
		referenceFile(t, root, "main.go", "package main\nimport _ \"example.com/app/config\"\nfunc main() {}\n")
		if err := checkTargetReferences(root, "example.com/app", owned, map[string][]targetFile{"native": nil}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTargetReferencesRefuseImportsOfVanishingAppLocalPackage(t *testing.T) {
	for _, extra := range []string{"", "internal/nativeinit/helper_test.go"} {
		root := t.TempDir()
		owned := ownedReference(t, root, "internal/nativeinit/init.go", "package nativeinit\nfunc init() {}\n")
		if extra != "" {
			referenceFile(t, root, extra, "package nativeinit\n")
		}
		referenceFile(t, root, "cmd/custom/main.go", "//go:build native\n\npackage main\nimport _ \"example.com/app/internal/nativeinit\"\nfunc main() {}\n")
		if err := checkTargetReferences(root, "example.com/app", owned, map[string][]targetFile{"native": nil}); err == nil || !strings.Contains(err.Error(), "cmd/custom/main.go") || !strings.Contains(err.Error(), "example.com/app/internal/nativeinit") {
			t.Fatalf("vanishing local package import not protected: %v", err)
		}
	}
}

func TestTargetReferencesPreserveUnplannedOwnersAndOtherPackageSources(t *testing.T) {
	root := t.TempDir()
	owned := ownedReference(t, root, "internal/first/init.go", "package first\nfunc init() {}\n")
	other := "package second\nvar Prepared = 1\n"
	referenceFile(t, root, "internal/second/init.go", other)
	owned["other"] = map[string]string{"internal/second/init.go": targetHash([]byte(other))}
	referenceFile(t, root, "internal/second/custom.go", "package second\nfunc custom() int { return Prepared }\n")
	referenceFile(t, root, "cmd/other/main.go", "package main\nimport _ \"example.com/app/internal/second\"\nfunc main() {}\n")
	if err := checkTargetReferences(root, "example.com/app", owned, map[string][]targetFile{"native": nil}); err != nil {
		t.Fatal(err)
	}
}

func TestTargetReferencesSkipOwnedFilesPublicationsAndCaches(t *testing.T) {
	root := t.TempDir()
	owned := ownedReference(t, root, "internal/nativeinit/init.go", "package nativeinit\nvar Prepared = 1\n")
	consumer := "package main\nimport _ \"example.com/app/internal/nativeinit\"\nfunc main() {}\n"
	referenceFile(t, root, "cmd/native/main.go", consumer)
	owned["native"]["cmd/native/main.go"] = targetHash([]byte(consumer))
	referenceFile(t, root, "modules/platform/other/module.go", "package other\n")
	referenceFile(t, root, "modules/platform/other/consumer.go", consumer)
	for _, dir := range []string{"node_modules/tool", "vendor/other", ".git/hooks", ".gorazana/cache", ".testbench/cache", "storage/cache", "public/build"} {
		referenceFile(t, root, dir+"/cached.go", consumer)
	}
	if err := checkTargetReferences(root, "example.com/app", owned, map[string][]targetFile{"native": nil}); err != nil {
		t.Fatal(err)
	}
	// An ordinary host package outside these exclusions remains protected.
	referenceFile(t, root, "cmd/host/main.go", consumer)
	if err := checkTargetReferences(root, "example.com/app", owned, map[string][]targetFile{"native": nil}); err == nil || !strings.Contains(err.Error(), "cmd/host/main.go") {
		t.Fatalf("host consumer escaped scan: %v", err)
	}
}

func TestTargetReferencesKeepPackageWhenUpgradeReplacesItsOnlySource(t *testing.T) {
	root := t.TempDir()
	owned := ownedReference(t, root, "internal/nativeinit/old.go", "package nativeinit\nfunc init() {}\n")
	referenceFile(t, root, "cmd/host/main.go", "package main\nimport _ \"example.com/app/internal/nativeinit\"\nfunc main() {}\n")
	plans := map[string][]targetFile{"native": {{name: "internal/nativeinit/new.go", data: []byte("package nativeinit\nfunc init() {}\n")}}}
	if err := checkTargetReferences(root, "example.com/app", owned, plans); err != nil {
		t.Fatal(err)
	}
}

func TestTargetReferencesInspectFutureOwnedImports(t *testing.T) {
	for _, scenario := range []string{"unplanned consumer", "unchanged planned consumer", "new consumer", "updated consumer adds import", "updated consumer removes import", "consumer removed together", "same owner retained consumer"} {
		t.Run(scenario, func(t *testing.T) {
			root := t.TempDir()
			owned := ownedReference(t, root, "internal/nativeinit/init.go", "package nativeinit\nvar Prepared = 1\n")
			uses := "package main\nimport _ \"example.com/app/internal/nativeinit\"\nfunc main() {}\n"
			safe := "package main\nfunc main() {}\n"
			name := "cmd/other/main.go"
			plans := map[string][]targetFile{"native": nil}
			owner := "other"
			if scenario == "same owner retained consumer" {
				owner = "native"
			}
			if scenario != "new consumer" {
				body := uses
				if scenario == "updated consumer adds import" {
					body = safe
				}
				referenceFile(t, root, name, body)
				if owned[owner] == nil {
					owned[owner] = map[string]string{}
				}
				owned[owner][name] = targetHash([]byte(body))
			}
			switch scenario {
			case "unchanged planned consumer", "new consumer", "updated consumer adds import", "same owner retained consumer":
				plans[owner] = []targetFile{{name: name, data: []byte(uses)}}
			case "updated consumer removes import":
				plans[owner] = []targetFile{{name: name, data: []byte(safe)}}
			case "consumer removed together":
				plans[owner] = nil
			}
			err := checkTargetReferences(root, "example.com/app", owned, plans)
			allowed := scenario == "updated consumer removes import" || scenario == "consumer removed together"
			if allowed {
				if err != nil {
					t.Fatalf("obsolete old import blocked coordinated change: %v", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), name) || !strings.Contains(err.Error(), "example.com/app/internal/nativeinit") {
				t.Fatalf("future owned import was not protected: %v", err)
			}
		})
	}
}

func TestTargetReferencesProtectRetainedOtherOwnerGoSibling(t *testing.T) {
	for _, planned := range []bool{false, true} {
		root := t.TempDir()
		owned := ownedReference(t, root, "internal/shared/native.go", "package shared\nvar Prepared = 1\n")
		body := "package shared\nfunc Other() int { return Prepared }\n"
		name := "internal/shared/other.go"
		referenceFile(t, root, name, body)
		owned["other"] = map[string]string{name: targetHash([]byte(body))}
		plans := map[string][]targetFile{"native": nil}
		if planned {
			plans["other"] = []targetFile{{name: name, data: []byte(body)}}
		}
		if err := checkTargetReferences(root, "example.com/app", owned, plans); err == nil || !strings.Contains(err.Error(), name) {
			t.Fatalf("planned=%v: retained other-owner sibling not protected: %v", planned, err)
		}
	}
}

func TestTargetReferencesReportFirstChangedOwnerForRetainedSibling(t *testing.T) {
	for _, retainedOwner := range []string{"", "keeper"} {
		t.Run("owner="+retainedOwner, func(t *testing.T) {
			root := t.TempDir()
			owned := map[string]map[string]string{}
			// Owner order differs from filename order; diagnostics use the first owner.
			for owner, name := range map[string]string{"alpha": "internal/shared/zeta.go", "omega": "internal/shared/alpha.go"} {
				body := "package shared\nvar " + owner + " = 1\n"
				referenceFile(t, root, name, body)
				owned[owner] = map[string]string{name: targetHash([]byte(body))}
			}
			const name = "internal/shared/retained.go"
			const body = "package shared\nfunc Retained() {}\n"
			referenceFile(t, root, name, body)
			want := name + " is host-owned Go source in the package of changed target internal/shared/zeta.go; reconcile the host source before changing or removing that target"
			if retainedOwner != "" {
				owned[retainedOwner] = map[string]string{name: targetHash([]byte(body))}
				want = name + " is retained Go source owned by unplanned target keeper in the package of changed target internal/shared/zeta.go; reconcile both target plans before changing shared declarations"
			}
			err := checkTargetReferences(root, "example.com/app", owned, map[string][]targetFile{"alpha": nil, "omega": nil})
			if err == nil || err.Error() != want {
				t.Fatalf("changed diagnostic: got %v, want %q", err, want)
			}
			if got, err := os.ReadFile(filepath.Join(root, name)); err != nil || string(got) != body {
				t.Fatalf("read-only guard changed retained source: %q, %v", got, err)
			}
		})
	}
}

func TestTargetReferencesAllowCoordinatedOwnedSiblingChanges(t *testing.T) {
	root := t.TempDir()
	owned := ownedReference(t, root, "internal/shared/native.go", "package shared\nvar Prepared = 1\n")
	body := "package shared\nfunc Other() int { return Prepared }\n"
	name := "internal/shared/other.go"
	referenceFile(t, root, name, body)
	owned["other"] = map[string]string{name: targetHash([]byte(body))}
	plans := map[string][]targetFile{"native": nil, "other": {{name: name, data: []byte("package shared\nfunc Other() int { return 2 }\n")}}}
	if err := checkTargetReferences(root, "example.com/app", owned, plans); err != nil {
		t.Fatal(err)
	}
}
