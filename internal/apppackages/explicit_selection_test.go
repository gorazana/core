package apppackages

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestStagedSelectionDoesNotAcquireMissingCapabilityProviders(t *testing.T) {
	f := newExplicitSelectionFixture(t)
	consumer := f.source("orders", `"requires":[{"capability":"inventory.reader","range":"^1"}]`)
	provider := f.source("inventory", `"provides":[{"capability":"inventory.reader","version":"1.3"}]`)
	f.catalogue(provider)
	before := selectionSnapshot(t, f.root)
	_, err := f.manager.stageSelection(&workspace{packages: map[string]Package{}}, f.core, []packageSpec{{Path: consumer.Path, Query: "latest"}}, "")
	if err == nil || !strings.Contains(err.Error(), "core.capability.missing") || !strings.Contains(err.Error(), "inventory.reader") || !strings.Contains(err.Error(), "local catalogue providers") || !strings.Contains(err.Error(), provider.Path) {
		t.Fatalf("missing requirement lost its explicit local hint: %v", err)
	}
	f.onlyAcquired(t, consumer.Path+"@latest")
	if _, selected := f.selected[provider.Path]; selected {
		t.Fatal("catalogue hint acquired its provider")
	}
	if got := selectionSnapshot(t, f.root); !maps.Equal(got, before) {
		t.Fatal("failed staged selection changed application files")
	}
}

func TestStagedSelectionAcceptsOnlyExplicitPackagesAndKeepsSourceBytes(t *testing.T) {
	f := newExplicitSelectionFixture(t)
	consumer := f.source("orders", `"requires":[{"capability":"security.identity","range":"^1"},{"capability":"audit.writer","range":"^1","optional":true}]`)
	provider := f.source("identity", `"provides":[{"capability":"security.identity","version":"1.4"}]`)
	unused := f.source("audit", `"provides":[{"capability":"audit.writer","version":"1.0"}]`)
	f.catalogue(unused)
	before := map[string]map[string][32]byte{consumer.Path: selectionSnapshot(t, consumer.Dir), provider.Path: selectionSnapshot(t, provider.Dir)}
	packages, err := f.manager.stageSelection(&workspace{packages: map[string]Package{}}, f.core, []packageSpec{{Path: consumer.Path, Query: "v0.1.0"}, {Path: provider.Path, Query: "latest"}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := sortedPackageKeys(packages); !reflect.DeepEqual(got, []string{"identity", "orders"}) {
		t.Fatalf("selection grew beyond explicit packages: %v", got)
	}
	f.onlyAcquired(t, consumer.Path+"@v0.1.0", provider.Path+"@latest")
	for _, selected := range []goModule{consumer, provider} {
		if got := selectionSnapshot(t, selected.Dir); !maps.Equal(got, before[selected.Path]) {
			t.Fatalf("selected source %s was rewritten", selected.Path)
		}
	}
	if _, selected := f.selected[unused.Path]; selected {
		t.Fatal("optional local provider was acquired")
	}
	if len(f.output.Bytes()) == 0 {
		t.Fatal("operation progress was lost")
	}
}

func TestStagedSelectionUsesAllInstalledAndNewManifests(t *testing.T) {
	f := newExplicitSelectionFixture(t)
	consumer := f.source("orders", `"requires":[{"capability":"security.identity","range":"^1"}]`)
	provider := f.source("identity", `"provides":[{"capability":"security.identity","version":"2.0"}]`)
	installed, err := readPackage(consumer)
	if err != nil {
		t.Fatal(err)
	}
	f.selected[consumer.Path] = consumer
	before := selectionSnapshot(t, f.root)
	_, err = f.manager.stageSelection(&workspace{packages: map[string]Package{"orders": installed}}, f.core, []packageSpec{{Path: provider.Path, Query: "latest"}}, "")
	if err == nil || !strings.Contains(err.Error(), "core.capability.version") || !strings.Contains(err.Error(), "orders") {
		t.Fatalf("installed consumer was omitted from range checks: %v", err)
	}
	f.onlyAcquired(t, provider.Path+"@latest")
	if got := selectionSnapshot(t, f.root); !maps.Equal(got, before) {
		t.Fatal("incompatible installed/new selection changed application files")
	}
}

func TestStagedSelectionReportsAmbiguityAndPreservesRemainingProviders(t *testing.T) {
	f := newExplicitSelectionFixture(t)
	consumer := f.source("orders", `"requires":[{"capability":"security.identity","range":"^1"}]`)
	alpha := f.source("alpha", `"provides":[{"capability":"security.identity","version":"1.0"}]`)
	beta := f.source("beta", `"provides":[{"capability":"security.identity","version":"1.1"}]`)
	packages, err := f.manager.stageSelection(&workspace{packages: map[string]Package{}}, f.core, []packageSpec{{Path: consumer.Path, Query: "latest"}, {Path: alpha.Path, Query: "latest"}, {Path: beta.Path, Query: "latest"}}, "")
	if err != nil {
		t.Fatalf("static ambiguity was fatal: %v", err)
	}
	for _, detail := range []string{"core.capability.ambiguous", "alpha", "beta", "config/core.go", "core.capabilities", `"security.identity": "<module>",`} {
		if !strings.Contains(f.output.String(), detail) {
			t.Errorf("ambiguity advice lacks %q: %s", detail, f.output.String())
		}
	}
	delete(packages, "alpha")
	if err := preflightPackages(f.root, f.core, packages, io.Discard); err != nil {
		t.Fatalf("remaining alternative provider was not accepted: %v", err)
	}
	delete(packages, "beta")
	if err := preflightPackages(f.root, f.core, packages, io.Discard); err == nil || !strings.Contains(err.Error(), "core.capability.missing") {
		t.Fatalf("removing the last provider passed: %v", err)
	}
}

func TestStagedSelectionRejectsSelectedIdentityAndPinDrift(t *testing.T) {
	for _, failure := range []string{"manifest identity", "source identity", "exact query", "framework pin", "Core descriptor"} {
		t.Run(failure, func(t *testing.T) {
			f := newExplicitSelectionFixture(t)
			selected := f.source("orders", "")
			spec := packageSpec{Path: selected.Path, Query: "latest"}
			switch failure {
			case "manifest identity":
				raw, _ := os.ReadFile(filepath.Join(selected.Dir, "module.json"))
				selectionWrite(t, selected.Dir, "module.json", strings.Replace(string(raw), selected.Path, "example.test/other", 1))
			case "source identity":
				selectionWrite(t, selected.Dir, "go.mod", "module example.test/other\n\ngo 1.26.11\n")
			case "exact query":
				spec.Query = "v0.2.0"
			case "framework pin":
				f.selected[frameworkPath] = goModule{Path: frameworkPath, Version: "v1.18.1"}
			case "Core descriptor":
				selectionWrite(t, f.core.Dir, "go.mod", "module example.test/other\n\ngo 1.26.11\n")
			}
			before := selectionSnapshot(t, f.root)
			if _, err := f.manager.stageSelection(&workspace{packages: map[string]Package{}}, f.core, []packageSpec{spec}, ""); err == nil {
				t.Fatalf("%s was accepted", failure)
			}
			if got := selectionSnapshot(t, f.root); !maps.Equal(got, before) {
				t.Fatalf("%s changed application files", failure)
			}
		})
	}
}

type explicitSelectionFixture struct {
	t         *testing.T
	root      string
	manager   *manager
	core      goModule
	available map[string]goModule
	selected  map[string]goModule
	acquired  [][]string
	output    bytes.Buffer
}

func newExplicitSelectionFixture(t *testing.T) *explicitSelectionFixture {
	t.Helper()
	root, core := t.TempDir(), t.TempDir()
	f := &explicitSelectionFixture{t: t, root: root, core: goModule{Path: corePath, Version: "v0.1.0", Dir: core}, available: map[string]goModule{}, selected: map[string]goModule{}}
	f.selected[corePath], f.selected[frameworkPath] = f.core, goModule{Path: frameworkPath, Version: frameworkVersion}
	selectionWrite(t, core, "go.mod", "module github.com/gorazana/core\n\ngo 1.26.11\n")
	selectionWrite(t, core, "providers/module.json", `{"schema":2,"key":"core","package":"github.com/gorazana/core","version":"0.9.0","core":"^0.9.0","title":"Core","summary":"Selected synthetic source"}`)
	selectionWrite(t, root, "go.mod", "module example.test/application\n\ngo 1.26.11\n\nrequire (\n github.com/gorazana/core v0.1.0\n github.com/goravel/framework v1.18.0\n)\n")
	selectionWrite(t, root, "go.sum", "original sums\n")
	selectionWrite(t, root, "package.json", `{"dependencies":{},"devDependencies":{}}`)
	selectionWrite(t, root, "published/sentinel", "retain existing publication\n")
	f.manager = &manager{root: root, output: &f.output, run: f.run}
	return f
}

func (f *explicitSelectionFixture) source(key, fields string) goModule {
	f.t.Helper()
	if fields != "" {
		fields = "," + fields
	}
	selected := goModule{Path: "example.test/" + key, Version: "v0.1.0", Dir: f.t.TempDir()}
	selectionWrite(f.t, selected.Dir, "go.mod", "module "+selected.Path+"\n\ngo 1.26.11\n")
	selectionWrite(f.t, selected.Dir, "module.go", "package "+key+"\n")
	selectionWrite(f.t, selected.Dir, "module.json", fmt.Sprintf(`{ "schema":2, "key":%q, "package":%q, "version":"0.1.0", "core":"^0.9.0", "title":%q, "summary":"Explicit selection fixture"%s }`, key, selected.Path, key, fields)+"\n")
	f.available[selected.Path] = selected
	return selected
}

func (f *explicitSelectionFixture) catalogue(selected goModule) {
	f.t.Helper()
	raw, err := os.ReadFile(filepath.Join(selected.Dir, "module.json"))
	if err != nil {
		f.t.Fatal(err)
	}
	key := filepath.Base(selected.Path)
	selectionWrite(f.t, f.root, "catalogue/connectors/"+key+"/module.json", string(raw))
	selectionWrite(f.t, f.root, "catalogue/connectors/"+key+"/module.go", "package "+key+"\n")
}

func (f *explicitSelectionFixture) run(cmd *exec.Cmd) error {
	args := cmd.Args[1:]
	if len(args) == 4 && strings.Join(args[:3], " ") == "list -m -json" {
		selected, ok := f.selected[args[3]]
		if !ok {
			return fmt.Errorf("unexpected unselected source lookup %s", args[3])
		}
		return json.NewEncoder(cmd.Stdout).Encode(selected)
	}
	if len(args) > 0 && args[0] == "get" {
		f.acquired = append(f.acquired, slices.Clone(args[1:]))
		for _, spec := range args[1:] {
			path, _, _ := strings.Cut(spec, "@")
			if path == frameworkPath {
				continue
			}
			selected, ok := f.available[path]
			if !ok {
				return fmt.Errorf("unexpected acquisition %s", path)
			}
			f.selected[path] = selected
		}
		var modfile string
		for _, variable := range cmd.Env {
			if flags, ok := strings.CutPrefix(variable, "GOFLAGS="); ok {
				for _, flag := range strings.Fields(flags) {
					if value, ok := strings.CutPrefix(flag, "-modfile="); ok {
						modfile = value
					}
				}
			}
		}
		if modfile == "" {
			return fmt.Errorf("acquisition omitted its staged modfile")
		}
		file, err := os.OpenFile(filepath.Join(cmd.Dir, modfile), os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = io.WriteString(file, "\n// explicit acquired source selection\n")
		return errors.Join(err, file.Close())
	}
	return fmt.Errorf("unexpected operation before publication: %v", args)
}

func (f *explicitSelectionFixture) onlyAcquired(t *testing.T, explicit ...string) {
	t.Helper()
	want := append(slices.Clone(explicit), frameworkPath+"@"+frameworkVersion)
	if len(f.acquired) != 1 || !reflect.DeepEqual(f.acquired[0], want) {
		t.Fatalf("acquired %v; want one explicit command %v", f.acquired, want)
	}
}

func selectionWrite(t *testing.T, root, name, data string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}

func selectionSnapshot(t *testing.T, root string) map[string][32]byte {
	t.Helper()
	files := map[string][32]byte{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err == nil {
			files[filepath.ToSlash(relative)] = sha256.Sum256(raw)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}
