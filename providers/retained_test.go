package providers

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	frameworkconfig "github.com/goravel/framework/config"
	"github.com/goravel/framework/contracts/binding"

	"github.com/gorazana/core/database"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/extension"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
	"github.com/gorazana/core/testing/fakes"
)

func retainedFixtureModule(t *testing.T, key string, installation, scoped []string) module.Module {
	t.Helper()
	storage := map[string]any{}
	if installation != nil {
		storage["installation"] = installation
	}
	if scoped != nil {
		storage["scoped"] = scoped
	}
	data, err := json.Marshal(map[string]any{
		"schema": 2, "key": key, "package": "example.test/" + key,
		"version":"0.9.0", "core":"^0.9.0", "title": key, "summary": "Retained fixture",
		"storage": storage,
	})
	if err != nil {
		t.Fatal(err)
	}
	m := module.New(data)
	if err := manifest.Validate(m.Manifest()); err != nil {
		t.Fatal(err)
	}
	return m
}

func retainedRegistry(modules ...module.Module) *module.Registry {
	core := module.New([]byte(`{"schema":2,"key":"core","package":"github.com/gorazana/core","version":"0.9.0","core":"^0.9.0","title":"Core","summary":"Retained boot fixture"}`))
	return module.NewRegistry(append([]module.Module{core}, modules...)...)
}

func retainedProblems(err error) []*errs.Error {
	var out []*errs.Error
	if typed, ok := err.(*errs.Error); ok && typed.Code == "core.storage.retained_conflict" {
		out = append(out, typed)
	}
	switch wrapped := err.(type) {
	case interface{ Unwrap() []error }:
		for _, cause := range wrapped.Unwrap() {
			out = append(out, retainedProblems(cause)...)
		}
	case interface{ Unwrap() error }:
		out = append(out, retainedProblems(wrapped.Unwrap())...)
	}
	return out
}

func TestRetainedStorageReportsEveryConflictingOwnerWithoutMutation(t *testing.T) {
	installed := []module.Module{
		retainedFixtureModule(t, "alpha", []string{"z_parent", "a_child"}, []string{"scoped_parent", "scoped_child"}),
		retainedFixtureModule(t, "beta", []string{"beta_rows"}, nil),
	}
	retained := []database.Retained{
		{Module: "removed", Installation: []string{"z_parent", "a_child"}, Scoped: []string{"scoped_parent", "scoped_child"}, ScopedMigrations: []string{"unrelated_signature"}},
		{Module: "purged", Scoped: []string{"beta_rows"}, Purged: true},
	}
	before, err := json.Marshal(retained)
	if err != nil {
		t.Fatal(err)
	}
	want := []map[string]string{
		{"retained": "removed", "installed": "alpha", "table": "z_parent"},
		{"retained": "removed", "installed": "alpha", "table": "a_child"},
		{"retained": "removed", "installed": "alpha", "table": "scoped_parent"},
		{"retained": "removed", "installed": "alpha", "table": "scoped_child"},
		{"retained": "purged", "installed": "beta", "table": "beta_rows"},
	}
	first := retainedConflicts(installed, retained)
	for range 3 {
		err := retainedConflicts(installed, retained)
		if !errs.Is(err, "core.storage.retained_conflict") || first == nil || err.Error() != first.Error() {
			t.Fatalf("retained conflict diagnostics changed: %v", err)
		}
		var got []map[string]string
		for _, problem := range retainedProblems(err) {
			if problem.Kind != errs.Invalid {
				t.Fatalf("retained conflict kind = %v", problem.Kind)
			}
			got = append(got, problem.Params)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("not every retained conflict was reported: %#v; want %#v", got, want)
		}
	}
	after, err := json.Marshal(retained)
	if err != nil || !bytes.Equal(after, before) {
		t.Fatalf("conflict validation changed table or signature order: %s, %v", after, err)
	}
}

func TestRetainedStorageAllowsSameOwnerAndUnrelatedData(t *testing.T) {
	installed := []module.Module{retainedFixtureModule(t, "alpha", []string{"alpha_rows"}, []string{"scoped_rows"})}
	for _, tc := range []struct {
		name string
		data []database.Retained
	}{
		{"empty", nil},
		{"same_owner", []database.Retained{{Module: "alpha", Installation: []string{"alpha_rows"}, Scoped: []string{"scoped_rows"}}}},
		{"unrelated_removed", []database.Retained{{Module: "removed", Installation: []string{"other_rows"}, Scoped: []string{"other_scoped"}}}},
		{"unrelated_purged", []database.Retained{{Module: "purged", Scoped: []string{"absent_rows"}, Purged: true}}},
		{"signature_is_not_a_table", []database.Retained{{Module: "removed", ScopedMigrations: []string{"alpha_rows", "scoped_rows"}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := retainedConflicts(installed, tc.data); err != nil {
				t.Fatalf("non-conflicting retained data was rejected: %v", err)
			}
		})
	}
}

func TestCoreRetainedContributionOwnsItsTableSlices(t *testing.T) {
	t.Setenv("APP_KEY", "0123456789abcdef0123456789abcdef")
	app := fakes.App(t)
	registry := module.NewRegistry()
	module.Bind(app, registry)
	app.Instance(binding.Config, frameworkconfig.NewApplication(filepath.Join(t.TempDir(), "missing.env")))
	registry.Providers(app.MakeConfig())
	if err := registry.Err(); err != nil {
		t.Fatal(err)
	}
	retained := []database.Retained{{Module: "removed", Installation: []string{"parent", "child"}, Scoped: []string{"scoped_parent", "scoped_child"}, ScopedMigrations: []string{"first", "second"}, Purged: true}}
	contributeRetained(module.For(app, "core"), retained)
	retained[0].Module = "changed"
	retained[0].Installation[0] = "changed"
	retained[0].Scoped[0] = "changed"
	retained[0].ScopedMigrations[0] = "changed"
	retained[0].Purged = false
	want := []database.Retained{{Module: "removed", Installation: []string{"parent", "child"}, Scoped: []string{"scoped_parent", "scoped_child"}, ScopedMigrations: []string{"first", "second"}, Purged: true}}
	if err := registry.Finalize(); err != nil {
		t.Fatal(err)
	}
	if got := database.RetainedData.All(registry); !reflect.DeepEqual(got, want) {
		t.Fatalf("provider input changed retained contribution: %#v", got)
	}
	other, err := module.Of(fakes.App(t))
	if err != nil || len(database.RetainedData.All(other)) != 0 {
		t.Fatalf("retained data crossed application containers: %v", err)
	}
}

func recoverRetainedBoot(run func()) (err error) {
	defer func() {
		if value := recover(); value != nil {
			var ok bool
			err, ok = value.(error)
			if !ok {
				panic(value)
			}
		}
	}()
	run()
	return nil
}

func TestRetainedBootCheckKeepsExistingCausesAndAllConflicts(t *testing.T) {
	app := fakes.App(t)
	registry := retainedRegistry(retainedFixtureModule(t, "alpha", []string{"parent", "child"}, nil))
	module.Bind(app, registry)
	cause := errors.New("other boot validation cause")
	point := extension.Define("core.retained_fixture", extension.Options[string]{Keys: extension.Unkeyed, Validate: func(string, string) error { return cause }})
	point.Add(module.For(app, "alpha"), "invalid")
	retained := []database.Retained{{Module: "removed", Installation: []string{"parent", "child"}}}
	err := recoverRetainedBoot(func() { mustRetainedData(app, retained) })
	if !errors.Is(err, cause) || len(retainedProblems(err)) != 2 {
		t.Fatalf("boot stopped before reporting every conflict and existing cause: %v", err)
	}
	if err := recoverRetainedBoot(func() { mustRetainedData(nil, retained) }); !errs.Is(err, "core.modules.unavailable") {
		t.Fatalf("missing boot registry did not fail closed: %v", err)
	}
	module.Bind(app, retainedRegistry(retainedFixtureModule(t, "alpha", []string{"parent", "child"}, nil)))
	if err := recoverRetainedBoot(func() {
		mustRetainedData(app, []database.Retained{{Module: "alpha", Installation: []string{"parent", "child"}}})
	}); err != nil {
		t.Fatalf("same-owner retained data stopped boot: %v", err)
	}
}

type changingRetainedModule struct {
	module.Module
	panicValue any
}

func (m *changingRetainedModule) Manifest() manifest.Manifest {
	if m.panicValue != nil {
		panic(m.panicValue)
	}
	return m.Module.Manifest()
}

func TestRetainedBootClassifiesManifestPanicsAndContinuesValidation(t *testing.T) {
	for _, name := range []string{"error_cause", "non_error_value"} {
		t.Run(name, func(t *testing.T) {
			app := fakes.App(t)
			changing := &changingRetainedModule{Module: retainedFixtureModule(t, "changing", nil, nil)}
			alpha := retainedFixtureModule(t, "alpha", []string{"parent", "child"}, nil)
			registry := retainedRegistry(changing, alpha)
			module.Bind(app, registry)
			if err := registry.Err(); err != nil {
				t.Fatal(err)
			}
			cause := errors.New("private manifest callback detail")
			if name == "error_cause" {
				changing.panicValue = cause
			} else {
				changing.panicValue = "private manifest callback detail"
			}
			retained := []database.Retained{{Module: "removed", Installation: []string{"parent", "child"}}}
			err := recoverRetainedBoot(func() { mustRetainedData(app, retained) })
			if !errs.Is(err, "core.module.invalid_module") || errs.KindOf(err) != errs.Invalid || len(retainedProblems(err)) != 2 {
				t.Fatalf("manifest failure bypassed classified diagnostics or other conflicts: %v", err)
			}
			if name == "error_cause" && !errors.Is(err, cause) {
				t.Fatal("manifest callback error cause was lost")
			}
			if strings.Contains(err.Error(), "private manifest callback detail") {
				t.Fatal("private manifest panic text reached boot diagnostics")
			}
		})
	}
}
