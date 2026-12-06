package controllers

import (
	"encoding/json"
	"path/filepath"
	"testing"

	frameworkconfig "github.com/goravel/framework/config"
	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"
	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/route"

	"github.com/gorazana/core/http/pipeline"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
	"github.com/gorazana/core/testing/fakes"
	"github.com/gorazana/core/ui"
)

type helpRouter struct {
	route.Route
	routes []contractshttp.Info
}

func (r *helpRouter) GetRoutes() []contractshttp.Info { return r.routes }

type helpFixture struct {
	app      foundation.Application
	registry *module.Registry
	router   *helpRouter
}

func newHelpFixture(t *testing.T) helpFixture {
	t.Helper()
	t.Setenv("APP_KEY", "0123456789abcdef0123456789abcdef")
	app := fakes.App(t)
	cfg := frameworkconfig.NewApplication(filepath.Join(t.TempDir(), "missing.env"))
	cfg.Add("core", map[string]any{"capabilities": map[string]string{}})
	app.Instance(binding.Config, cfg)
	var modules []module.Module
	for _, key := range []string{"core", "files", "directory"} {
		pkg := "example.test/" + key
		if key == "core" {
			pkg = manifest.CorePackage
		}
		raw, err := json.Marshal(map[string]any{"schema": 2, "key": key, "package": pkg, "version": module.CoreVersion, "core": "^" + module.CoreVersion, "title": key, "summary": "Help fixture"})
		if err != nil {
			t.Fatal(err)
		}
		modules = append(modules, module.New(raw))
	}
	registry := module.NewRegistry(modules...)
	module.Bind(app, registry)
	registry.Providers(cfg)
	if err := registry.Err(); err != nil {
		t.Fatal(err)
	}
	router := &helpRouter{}
	app.Instance(binding.Route, router)
	return helpFixture{app: app, registry: registry, router: router}
}

func (f helpFixture) addRoute(owner, key, name, path string, rule *pipeline.RouteRule) {
	registrar := module.For(f.app, owner)
	ui.RouteKeys.Add(registrar, ui.RouteKey{Key: key, Route: name})
	pipeline.Routes.Add(registrar, func(route.Router) {
		f.router.routes = append(f.router.routes, contractshttp.Info{Method: "GET|HEAD", Name: name, Path: path})
	})
	if rule != nil {
		definition := *rule
		definition.Method, definition.Path = "GET", path
		pipeline.RouteRules.Add(registrar, definition)
	}
}

func (f helpFixture) finalize(t *testing.T) {
	t.Helper()
	for _, register := range pipeline.Routes.All(f.registry) {
		register(f.router)
	}
	if err := f.registry.Finalize(); err != nil {
		t.Fatal(err)
	}
}
