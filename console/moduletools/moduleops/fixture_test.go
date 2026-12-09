package moduleops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/console/moduletools/scaffold"
	"github.com/gorazana/core/module/manifest"
)

const productPath = "example.test/product"

type fixtureModule struct {
	key, group   string
	requires     []string
	optional     []string
	installation []string
	env          []string
	tenant       []string
}

var fixtureModules = []fixtureModule{
	{key: "access", group: "identity"},
	{key: "ledger", group: "records", requires: []string{"access"}, env: []string{"LEDGER_CURRENCY"}, tenant: []string{"ledger_accounts", "ledger_entries"}},
	{key: "journal", group: "records", requires: []string{"access", "ledger"}, tenant: []string{"journal_pages"}},
	{key: "notes", group: "content", requires: []string{"access"}, optional: []string{"ledger"}},
}

func manifestFor(t *testing.T, m fixtureModule) manifest.Manifest {
	t.Helper()
	declaration := manifest.Manifest{
		Schema: 2, Key: m.key, Package: "example.test/packages/" + m.key,
		Version: "1.0.0", Core: "^0.9.0", Title: strings.ToUpper(m.key[:1]) + m.key[1:],
		Summary: "Fixture module.", Protected: m.key == "access",
		Provides: []manifest.Capability{{Capability: m.key + ".service", Version: manifest.APIVersion{Major: 1}}},
	}
	for _, required := range m.requires {
		declaration.Requires = append(declaration.Requires, manifest.Requirement{Capability: required + ".service", Range: "^1"})
	}
	for _, optional := range m.optional {
		declaration.Requires = append(declaration.Requires, manifest.Requirement{Capability: optional + ".service", Range: "^1", Optional: true})
	}
	declaration.Storage.Installation, declaration.Storage.Scoped = m.installation, m.tenant
	env := []map[string]string{}
	for _, name := range m.env {
		env = append(env, map[string]string{"name": name, "default": "EUR"})
	}
	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &declaration.Env); err != nil {
		t.Fatal(err)
	}
	return declaration
}

func writeFile(t *testing.T, root, name string, data []byte) {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeModule(t *testing.T, root, modulePath string, m fixtureModule) {
	t.Helper()
	folder := "modules/" + m.group + "/" + m.key
	source := "package " + m.key + "\n\nimport (\n\t\"github.com/gorazana/core/module\"\n\t\"" + modulePath + "/" + folder + "/contracts\"\n)\n\nvar _ contracts.Port\n\nfunc Module() module.Module { return nil }\n"
	writeFile(t, root, folder+"/module.go", []byte(source))
	writeFile(t, root, folder+"/contracts/contracts.go", []byte("package contracts\n\ntype Port interface{}\n"))
	writeFile(t, root, folder+"/README.md", []byte("Run go test ./"+folder+"/... for this module.\n"))
	for _, language := range []string{"en", "fr"} {
		writeFile(t, root, folder+"/resources/lang/"+language+".json", []byte("{\"app_name\": \""+m.key+"\"}\n"))
	}
	manifest, err := json.MarshalIndent(manifestFor(t, m), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, folder+"/module.json", append(manifest, '\n'))
}

// newProduct writes a small product: four modules, their composition, lock,
// retired registry and the files the commands rewrite. Nothing compiles it:
// the toolchain is a fake.
func newProduct(t *testing.T, modulePath string, modules ...fixtureModule) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, "go.mod", fmt.Appendf(nil, "module %s\n\ngo 1.26.11\n\nrequire github.com/gorazana/core v0.8.0\nreplace github.com/gorazana/core => ./core\n", modulePath))
	writeFile(t, root, "core/go.mod", []byte("module github.com/gorazana/core\n\ngo 1.26.11\n"))
	writeFile(t, root, "core/providers/module.json", []byte(`{"schema":2,"key":"core","package":"github.com/gorazana/core","version":"0.9.0","core":"^0.9.0","title":"Core","summary":"Selected Core fixture"}`))
	writeFile(t, root, "package.json", []byte("{\"dependencies\": {}, \"devDependencies\": {}}\n"))
	writeFile(t, root, "tsconfig.json", []byte("{}\n"))
	writeFile(t, root, "tygo.yaml", []byte("packages: []\n"))
	writeFile(t, root, ".env.example", []byte("APP_NAME=Product\n\n# Ledger: the currency new accounts use.\n# LEDGER_CURRENCY=EUR\n\nAPP_DEBUG=false\n"))
	composition := []byte("package bootstrap\n\nimport (\n\t\"github.com/gorazana/core/module\"\n)\n\n// Modules lists the modules.\nfunc Modules() []module.Module {\n\treturn []module.Module{\n\t}\n}\n")
	lock := catalogue.Lock{Schema: catalogue.LockSchemaVersion, Source: catalogue.LockSource{URL: "https://example.test/starter.git", Ref: "v1.0.0"},
		ModulePath: modulePath, Modules: map[string]catalogue.LockedModule{}, Retired: map[string]catalogue.RetiredModule{}}
	for _, m := range modules {
		writeModule(t, root, modulePath, m)
		var err error
		composition, err = scaffold.AddComposition(composition, modulePath+"/modules/"+m.group+"/"+m.key, m.key)
		if err != nil {
			t.Fatal(err)
		}
		origin := "catalogue"
		if m.key == "access" {
			origin = "base"
		}
		lock.Modules[m.key] = catalogue.LockedModule{Origin: origin, Version: "1.0.0", Group: m.group, From: "modules/" + m.group + "/" + m.key}
	}
	writeFile(t, root, "bootstrap/modules.go", composition)
	writeLock(t, root, lock)
	return root
}

func writeLock(t *testing.T, root string, lock catalogue.Lock) {
	t.Helper()
	encoded, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, "modules.lock.json", append(encoded, '\n'))
	registry, err := catalogue.RenderRetired(lock)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, "bootstrap/retired.go", registry)
}

func readLock(t *testing.T, root string) catalogue.Lock {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, "modules.lock.json"))
	if err != nil {
		t.Fatal(err)
	}
	lock, err := catalogue.DecodeLock(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return lock
}

// snapshotTree returns every file below root (except the generator lock) and
// its content, to prove that a plan or a rollback changed nothing.
func snapshotTree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		out[relSlash(root, file)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func sameTree(t *testing.T, before, after map[string]string) {
	t.Helper()
	for name, data := range before {
		if after[name] != data {
			t.Errorf("%s changed or disappeared", name)
		}
	}
	for name := range after {
		if _, ok := before[name]; !ok {
			t.Errorf("%s appeared", name)
		}
	}
}

// fakeTools records the toolchain calls; failVerify makes verification fail.
type fakeTools struct {
	calls      []string
	failVerify bool
	artisan    func(args []string) error
	observe    func(context.Context, string) (map[string]catalogue.Registrations, error)
	onVerify   func(root string)
}

func (f *fakeTools) Types(ctx context.Context, root string) error {
	f.calls = append(f.calls, "types")
	return nil
}

func (f *fakeTools) Verify(ctx context.Context, root string, packages []string) error {
	f.calls = append(f.calls, "verify "+strings.Join(packages, " "))
	if f.onVerify != nil {
		f.onVerify(root)
	}
	if f.failVerify {
		return errors.New("go build ./... failed")
	}
	return nil
}

func (f *fakeTools) Artisan(ctx context.Context, root string, args ...string) error {
	f.calls = append(f.calls, "artisan "+strings.Join(args, " "))
	if f.artisan != nil {
		return f.artisan(args)
	}
	return nil
}

func (f *fakeTools) Observe(ctx context.Context, root string) (map[string]catalogue.Registrations, error) {
	if f.observe != nil {
		return f.observe(ctx, root)
	}
	inventory, err := catalogue.ReadInventory(root)
	if err != nil {
		return nil, err
	}
	facts := map[string]catalogue.Registrations{}
	for _, entry := range inventory.Installed {
		observed := catalogue.ObservedModule{Names: []string{}, Migrations: catalogue.ScopedNames{Installation: []string{}, Tenant: []string{}}}
		switch entry.Key {
		case "ledger":
			observed.Names = []string{"ledger", "ledger.entries.view", "notify.ledger_closed"}
			observed.Migrations = catalogue.ScopedNames{Installation: []string{"20270101000000_create_platform_ledger_rates"}, Tenant: []string{"20270101000000_create_ledger_tables"}}
		case "journal":
			observed.Names = []string{"journal.pages.view"}
			observed.Migrations.Tenant = []string{"20270102000000_create_journal_pages"}
		}
		facts[entry.Key] = catalogue.Registrations{ObservedModule: observed}
	}
	return facts, nil
}
