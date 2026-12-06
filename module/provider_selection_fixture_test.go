package module_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	frameworkconfig "github.com/goravel/framework/config"
	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
	"github.com/gorazana/core/testing/fakes"
)

// Each real application owns its configuration; no environment or framework
// process application is needed to exercise the bootstrap's config boundary.
type selectionConfig struct {
	config.Config
	value any
}

func (c *selectionConfig) Get(key string, defaults ...any) any {
	if key == "core.capabilities" {
		return c.value
	}
	return c.Config.Get(key, defaults...)
}

func (c *selectionConfig) Add(key string, value any) {
	if key == "core.capabilities" {
		c.value = value
	} else if key == "core" {
		c.value = value.(map[string]any)["capabilities"]
	} else {
		c.Config.Add(key, value)
	}
}

type selectionProvider struct {
	name                         string
	bindings, dependencies       []string
	configure                    func(config.Config) error
	register                     func(foundation.Application)
	configures, registers, boots int
}

func (p *selectionProvider) Relationship() binding.Relationship {
	return binding.Relationship{Bindings: p.bindings, Dependencies: p.dependencies}
}

func (p *selectionProvider) Configure(cfg config.Config) error {
	p.configures++
	if p.configure != nil {
		return p.configure(cfg)
	}
	return nil
}

func (p *selectionProvider) Register(app foundation.Application) {
	p.registers++
	for _, key := range p.bindings {
		app.Instance(key, p.name)
	}
	if p.register != nil {
		p.register(app)
	}
}

func (p *selectionProvider) Boot(foundation.Application) { p.boots++ }

type selectionIntegration struct {
	*selectionProvider
	needs []string
}

func (p *selectionIntegration) Integrates() []string { return p.needs }

var _ module.Integration = (*selectionIntegration)(nil)

type selectionLifecycle struct{ module.Module }

func (*selectionLifecycle) Remove(context.Context) error { return nil }

func selectionModule(t *testing.T, key string, provides map[string]string, requires []manifest.Requirement, providers ...foundation.ServiceProvider) module.Module {
	t.Helper()
	declaration := map[string]any{
		"schema": 2, "key": key, "package": "example.test/" + key,
		"version": "1.0.0", "core": "^0.9.0", "title": key + ".title", "summary": key + ".summary",
	}
	if key == "core" {
		declaration["package"] = manifest.CorePackage
		declaration["version"] = module.CoreVersion
	}
	var capabilities []map[string]string
	for _, capability := range sortedSelectionKeys(provides) {
		capabilities = append(capabilities, map[string]string{"capability": capability, "version": provides[capability]})
	}
	if len(capabilities) != 0 {
		declaration["provides"] = capabilities
	}
	if len(requires) != 0 {
		declaration["requires"] = requires
	}
	raw, err := json.Marshal(declaration)
	if err != nil {
		t.Fatal(err)
	}
	m := module.New(raw, providers...)
	if err := manifest.Validate(m.Manifest()); err != nil {
		t.Fatalf("invalid selection fixture %s: %v", key, err)
	}
	return m
}

// selectionRegistry supplies the explicit Core descriptor used by each test app.
func selectionRegistry(modules ...module.Module) *module.Registry {
	core := module.New([]byte(`{"schema":2,"key":"core","package":"` + manifest.CorePackage + `","version":"` + module.CoreVersion + `","core":"^` + module.CoreVersion + `","title":"Core","summary":"Selection fixture"}`))
	return module.NewRegistry(append([]module.Module{core}, modules...)...)
}

func sortedSelectionKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func selectionRequires(capability, constraint string, optional bool) manifest.Requirement {
	return manifest.Requirement{Capability: capability, Range: constraint, Optional: optional}
}

func selectionApp(t *testing.T, r *module.Registry, value any) (foundation.Application, config.Config) {
	t.Helper()
	app := fakes.App(t)
	cfg := &selectionConfig{Config: frameworkconfig.NewApplication(filepath.Join(t.TempDir(), "missing.env")), value: value}
	app.Instance(binding.Config, cfg)
	module.Bind(app, r)
	return app, app.MakeConfig()
}

func selectionRun(t *testing.T, app foundation.Application, r *module.Registry, providers []foundation.ServiceProvider) {
	t.Helper()
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	for _, provider := range providers {
		provider.Register(app)
	}
	for _, provider := range providers {
		provider.Boot(app)
	}
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
}

func selectionErrors(err error) []*errs.Error {
	if err == nil {
		return nil
	}
	if typed, ok := err.(*errs.Error); ok {
		return []*errs.Error{typed}
	}
	var found []*errs.Error
	switch wrapped := err.(type) {
	case interface{ Unwrap() []error }:
		for _, cause := range wrapped.Unwrap() {
			found = append(found, selectionErrors(cause)...)
		}
	case interface{ Unwrap() error }:
		found = selectionErrors(wrapped.Unwrap())
	}
	return found
}

func selectionProblem(t *testing.T, err error, code string, values map[string]string) *errs.Error {
	t.Helper()
	if !errs.Is(err, code) {
		t.Fatalf("missing %s: %v", code, err)
	}
	for _, problem := range selectionErrors(err) {
		if problem.Code != code {
			continue
		}
		matches := true
		for name, value := range values {
			matches = matches && problem.Params[name] == value
		}
		if !matches {
			continue
		}
		if problem.Kind != errs.Invalid {
			t.Fatalf("%s kind = %v", code, problem.Kind)
		}
		for name := range values {
			if !slices.ContainsFunc(problem.Fields, func(field errs.Field) bool { return field.Path == name }) {
				t.Errorf("%s missing named field %s: %#v", code, name, problem.Fields)
			}
		}
		return problem
	}
	t.Fatalf("missing %s fields %#v in %v", code, values, err)
	return nil
}

func selectionSplit(t *testing.T, yVersion string) ([]module.Module, *selectionProvider, *selectionProvider, *selectionProvider) {
	t.Helper()
	ax := &selectionProvider{name: "alpha-x", bindings: []string{"sample.x"}}
	ay := &selectionProvider{name: "alpha-y", bindings: []string{"sample.y"}}
	by := &selectionProvider{name: "beta-y", bindings: []string{"sample.y"}}
	modules := []module.Module{
		selectionModule(t, "client", nil, []manifest.Requirement{selectionRequires("sample.x", "^1", false)}),
		selectionModule(t, "alpha", map[string]string{"sample.x": "1.0", "sample.y": "1.0"}, nil, ax, ay),
		selectionModule(t, "beta", map[string]string{"sample.y": yVersion}, nil, by),
	}
	return modules, ax, ay, by
}

type selectionDirectModule struct {
	metadata  manifest.Manifest
	providers []foundation.ServiceProvider
}

func (m *selectionDirectModule) Manifest() manifest.Manifest             { return m.metadata }
func (m *selectionDirectModule) Providers() []foundation.ServiceProvider { return m.providers }
