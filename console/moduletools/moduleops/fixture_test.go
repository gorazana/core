package moduleops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/console/moduletools/scaffold"
)

const productPath = "example.test/product"

type fixtureModule struct {
	key, group string
	requires   []string
	enhances   []string
	env        []string
	tenant     []string
	migrations []string
}

var fixtureModules = []fixtureModule{
	{key: "access", group: "identity"},
	{key: "ledger", group: "records", requires: []string{"access"}, env: []string{"LEDGER_CURRENCY"}, tenant: []string{"ledger_accounts", "ledger_entries"}},
	{key: "journal", group: "records", requires: []string{"access", "ledger"}, tenant: []string{"journal_pages"}, migrations: []string{"20270102000000_create_journal_pages"}},
	{key: "notes", group: "content", requires: []string{"access"}, enhances: []string{"ledger"}},
}

func manifestFor(m fixtureModule) catalogue.Manifest {
	list := func(in []string) []string {
		if in == nil {
			return []string{}
		}
		return in
	}
	manifest := catalogue.Manifest{
		Schema: catalogue.SchemaVersion, Key: m.key, Area: m.group, Version: "1.0.0", Title: strings.ToUpper(m.key[:1]) + m.key[1:],
		Summary: "Fixture module.", DefaultGroup: m.group, Starter: ">=1.0.0",
		Requires:  catalogue.Dependencies{Modules: list(m.requires), Bindings: []string{}},
		Enhances:  catalogue.Dependencies{Modules: list(m.enhances), Bindings: []string{}},
		Conflicts: []string{}, Provides: catalogue.Provides{Bindings: []string{}, CorePorts: []string{}}, RuntimeRequires: []string{},
		ConfigRoot: m.key, Env: []catalogue.EnvVar{}, Settings: []string{}, Permissions: []string{},
		Tables:     catalogue.ScopedNames{Landlord: []string{}, Tenant: list(m.tenant)},
		Migrations: catalogue.ScopedNames{Landlord: []string{}, Tenant: list(m.migrations)},
		Seeders:    catalogue.Seeders{Required: []string{}, Demo: []string{}},
		Routes:     catalogue.Routes{Web: []string{}, API: []string{}, Admin: []string{}},
		Launcher:   []string{}, Icons: []string{}, Catalogue: m.key,
		Registries: catalogue.Registries{JobTypes: []string{}, AuditTypes: []string{}, Features: []string{}, ScheduledTasks: []string{}, Sequences: []string{}},
		Licences:   []string{}, LegacyNames: []string{}, Vocabulary: "neutral",
	}
	for _, required := range m.requires {
		manifest.Requires.Bindings = append(manifest.Requires.Bindings, required+".service")
	}
	manifest.Provides.Bindings = []string{m.key + ".service"}
	for _, name := range m.env {
		manifest.Env = append(manifest.Env, catalogue.EnvVar{Name: name, Default: json.RawMessage(`"EUR"`)})
	}
	return manifest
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
	source := "package " + m.key + "\n\nimport (\n\t\"" + modulePath + "/core/module\"\n\t\"" + modulePath + "/" + folder + "/contracts\"\n)\n\nvar _ contracts.Port\n\nfunc Module() module.Module { return nil }\n"
	writeFile(t, root, folder+"/module.go", []byte(source))
	writeFile(t, root, folder+"/contracts/contracts.go", []byte("package contracts\n\ntype Port interface{}\n"))
	writeFile(t, root, folder+"/README.md", []byte("Run go test ./"+folder+"/... for this module.\n"))
	for _, language := range []string{"en", "fr"} {
		writeFile(t, root, folder+"/resources/lang/"+language+".json", []byte("{\"app_name\": \""+m.key+"\"}\n"))
	}
	manifest, err := json.MarshalIndent(manifestFor(m), "", "  ")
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
	writeFile(t, root, "go.mod", []byte("module "+modulePath+"\n\ngo 1.26\n"))
	writeFile(t, root, "core/module/version.go", []byte("package module\n\nconst StarterVersion = \"1.0.0\"\n"))
	writeFile(t, root, "core/console/moduletools/catalogue/core-bindings.json", []byte("{\"schema\": 1, \"bindings\": []}\n"))
	writeFile(t, root, "package.json", []byte("{\"dependencies\": {}, \"devDependencies\": {}}\n"))
	writeFile(t, root, "tsconfig.json", []byte("{}\n"))
	writeFile(t, root, "tygo.yaml", []byte("packages: []\n"))
	writeFile(t, root, ".env.example", []byte("APP_NAME=Product\n\n# Ledger: the currency new accounts use.\n# LEDGER_CURRENCY=EUR\n\nAPP_DEBUG=false\n"))
	composition := []byte("package bootstrap\n\nimport (\n\t\"" + modulePath + "/core/module\"\n)\n\n// Modules lists the modules.\nfunc Modules() []module.Module {\n\treturn []module.Module{\n\t}\n}\n")
	lock := catalogue.Lock{Schema: catalogue.LockSchemaVersion, Source: catalogue.LockSource{URL: "https://example.test/starter.git", Ref: "v1.0.0"},
		ModulePath: modulePath, Modules: map[string]catalogue.LockedModule{}, Retired: map[string]catalogue.RetiredModule{}}
	for _, m := range modules {
		writeModule(t, root, modulePath, m)
		var err error
		composition, err = scaffold.AddComposition(composition, modulePath+"/modules/"+m.group+"/"+m.key, m.key, nil)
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

func liveFixture() (map[string]LiveModule, error) {
	return map[string]LiveModule{
		"access": {Key: "access"},
		"ledger": {Key: "ledger", Requires: []string{"access"},
			Tables:     catalogue.ScopedNames{Landlord: []string{"platform_ledger_rates"}, Tenant: []string{"ledger_accounts", "ledger_entries"}},
			Migrations: catalogue.ScopedNames{Landlord: []string{"20270101000000_create_platform_ledger_rates"}, Tenant: []string{"20270101000000_create_ledger_tables"}},
			Names:      []string{"ledger", "ledger.entries.view", "notify.ledger_closed"}},
		"journal": {Key: "journal", Requires: []string{"access", "ledger"},
			Tables:     catalogue.ScopedNames{Landlord: []string{}, Tenant: []string{"journal_pages"}},
			Migrations: catalogue.ScopedNames{Landlord: []string{}, Tenant: []string{"20270102000000_create_journal_pages"}},
			Names:      []string{"journal.pages.view"}},
		"notes": {Key: "notes", Requires: []string{"access"}},
	}, nil
}
