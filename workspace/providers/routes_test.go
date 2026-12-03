package providers

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"
	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/route"
	framework "github.com/goravel/framework/foundation"
	"github.com/gorazana/core/contracts"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/http/pipeline"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
	"github.com/gorazana/core/testing/fakes"
	"github.com/gorazana/core/ui"
	"github.com/gorazana/core/workspace"
	"github.com/gorazana/core/workspace/usecases"
)

type workspaceRouter struct {
	route.Route
	infos    []contractshttp.Info
	security []contractshttp.Middleware
}

func (r *workspaceRouter) GetRoutes() []contractshttp.Info { return slices.Clone(r.infos) }
func (r *workspaceRouter) Middleware(values ...contractshttp.Middleware) route.Router {
	r.security = append(r.security, values...)
	return r
}
func (r *workspaceRouter) Group(register route.GroupFunc) { register(r) }
func (r *workspaceRouter) Get(path string, _ contractshttp.HandlerFunc) route.Action {
	return r.add("GET|HEAD", path)
}
func (r *workspaceRouter) Post(path string, _ contractshttp.HandlerFunc) route.Action {
	return r.add("POST", path)
}
func (r *workspaceRouter) add(method, path string) route.Action {
	r.infos = append(r.infos, contractshttp.Info{Method: method, Path: path})
	return workspaceAction{router: r, index: len(r.infos) - 1}
}

type workspaceAction struct {
	route.Action
	router *workspaceRouter
	index  int
}

func (a workspaceAction) Name(name string) route.Action {
	a.router.infos[a.index].Name = name
	return a
}

type searchService struct{}

func (*searchService) Search(context.Context, contracts.SearchActor, contracts.SearchRequest) ([]contracts.SearchGroup, error) {
	return nil, nil
}

type workspacePreferences struct{ contracts.WorkspacePreferences }

func workspaceApplication(t *testing.T) (foundation.Application, *module.Registry, *workspaceRouter) {
	t.Helper()
	app := fakes.App(t)
	cfg := app.MakeConfig()
	cfg.Add("core.capabilities", map[string]string{})
	core := module.New([]byte(fmt.Sprintf(`{"schema":2,"key":"core","package":%q,"version":%q,"core":%q,"title":"Core","summary":"Workspace routes"}`, manifest.CorePackage, module.CoreVersion, "^"+module.CoreVersion)))
	r := module.NewRegistry(core)
	module.Bind(app, r)
	r.Providers(cfg)
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	router := &workspaceRouter{}
	app.Instance(binding.Route, router)
	app.Instance(contracts.WorkspaceServiceBinding, usecases.NewWorkspace(workspace.NewRegistry(), &workspacePreferences{}, nil))
	return app, r, router
}

func TestWorkspaceRoutesPreserveNamesMethodsAndConditionalSearch(t *testing.T) {
	for _, installed := range []bool{false, true} {
		name := "core search"
		if installed {
			name = "installed search"
		}
		t.Run(name, func(t *testing.T) {
			app, r, router := workspaceApplication(t)
			if installed {
				app.Instance(contracts.SearchBinding, &searchService{})
			}
			var registrationError error
			pipeline.Routes.Add(module.For(app, "core"), func(route route.Router) { registrationError = Routes(app, route) })
			for _, register := range pipeline.Routes.All(r) {
				register(router)
			}
			if registrationError != nil {
				t.Fatal(registrationError)
			}
			if err := r.Finalize(); err != nil {
				t.Fatal(err)
			}
			want := map[string]string{
				"core.workspace.home":                  "GET|HEAD /dashboard",
				"core.workspace.apps.index":            "GET|HEAD /apps",
				"core.workspace.help.index":            "GET|HEAD /help",
				"core.workspace.help.article":          "GET|HEAD /api/help/articles/{key}",
				"core.workspace.app.show":              "GET|HEAD /workspaces/{key}",
				"core.workspace.pins.store":            "POST /workspace/pins",
				"core.workspace.tenant.store":          "POST /workspace/tenant",
				"core.workspace.sidebar.store":         "POST /workspace/sidebar",
				"core.workspace.settings.show":         "GET|HEAD /workspace/settings",
				"core.workspace.settings.update":       "POST /workspace/settings",
				"core.workspace.arrange.store":         "POST /workspace/arrange",
				"core.workspace.theme.store":           "POST /workspace/theme",
				"core.workspace.table_page_size.store": "POST /workspace/table-page-size",
				"core.workspace.table_columns.store":   "POST /workspace/table-columns",
			}
			if !installed {
				want["core.workspace.search.index"] = "GET|HEAD /search"
			}
			if len(router.infos) != len(want) {
				t.Fatalf("routes = %#v", router.infos)
			}
			for _, info := range router.infos {
				if want[info.Name] != info.Method+" "+info.Path {
					t.Errorf("unexpected route %#v", info)
				}
			}
			if len(router.security) != 1 || router.security[0].Signature() != "core.security_headers" {
				t.Fatalf("workspace middleware = %#v", router.security)
			}
			keys := ui.RouteKeys.All(r)
			if installed {
				if len(keys) != 1 {
					t.Fatalf("fallback search was exposed while Search owns it: %#v", keys)
				}
			} else if len(keys) != 2 || keys[0].Key != "search.page" || keys[0].Route != "core.workspace.search.index" {
				t.Fatalf("fallback search key = %#v", keys)
			}
			if article := keys[len(keys)-1]; article.Key != "core.help.article" || article.Route != "core.workspace.help.article" {
				t.Fatalf("article semantic route is missing: %#v", keys)
			}
			rules := pipeline.RouteRules.All(r)
			if len(rules) != 1 || rules[0] != (pipeline.RouteRule{Method: "GET", Path: "/api/help/articles/{key}"}) {
				t.Fatalf("article unexpectedly admits bearer credentials: %#v", rules)
			}
			clientRoutes, err := corehttp.ClientRoutes(app)
			if err != nil {
				t.Fatal(err)
			}
			article := clientRoutes["core.help.article"]
			if article.Owner != "core" || article.Name != "core.workspace.help.article" || article.Method != "GET" || article.Path != "/api/help/articles/{key}" || !slices.Equal(article.Params, []string{"key"}) {
				t.Fatalf("article route contract = %#v", article)
			}
		})
	}
}

func TestWorkspaceRoutesRejectBrokenDependenciesBeforeRegistration(t *testing.T) {
	for _, name := range []string{"nil application", "nil router", "typed nil router", "wrong registry", "missing workspace", "wrong workspace", "nil workspace", "failed workspace", "wrong search", "nil search", "failed search", "nested missing search dependency"} {
		t.Run(name, func(t *testing.T) {
			app, r, router := workspaceApplication(t)
			var application foundation.Application = app
			var supplied route.Router = router
			switch name {
			case "nil application":
				application = nil
			case "nil router":
				supplied = nil
			case "typed nil router":
				supplied = (*workspaceRouter)(nil)
			case "wrong registry":
				app.Instance("core.modules", "wrong")
				app.Fresh("core.modules")
			case "missing workspace":
				app.Bind(contracts.WorkspaceServiceBinding, func(foundation.Application) (any, error) {
					return nil, framework.NewBindingNotFoundError(contracts.WorkspaceServiceBinding)
				})
			case "wrong workspace":
				app.Instance(contracts.WorkspaceServiceBinding, "wrong")
			case "nil workspace":
				app.Instance(contracts.WorkspaceServiceBinding, (*usecases.Workspace)(nil))
			case "failed workspace":
				app.Bind(contracts.WorkspaceServiceBinding, func(foundation.Application) (any, error) { return nil, errors.New("private workspace failure") })
			case "wrong search":
				app.Instance(contracts.SearchBinding, "wrong")
			case "nil search":
				app.Instance(contracts.SearchBinding, (*searchService)(nil))
			case "failed search":
				app.Bind(contracts.SearchBinding, func(foundation.Application) (any, error) { return nil, errors.New("private search failure") })
			case "nested missing search dependency":
				app.Bind(contracts.SearchBinding, func(foundation.Application) (any, error) {
					return nil, framework.NewBindingNotFoundError("search.index")
				})
			}
			if err := Routes(application, supplied); errs.KindOf(err) != errs.Unavailable {
				t.Fatalf("broken route dependencies = %v", err)
			}
			if len(router.infos) != 0 || len(router.security) != 0 || len(ui.RouteKeys.All(r)) != 0 {
				t.Fatal("broken dependencies partially registered routes or exposed fallback Search")
			}
		})
	}
}

func TestWorkspaceRoutesStayApplicationLocal(t *testing.T) {
	first, _, firstRoutes := workspaceApplication(t)
	second, _, secondRoutes := workspaceApplication(t)
	first.Instance(contracts.SearchBinding, &searchService{})
	if err := Routes(first, firstRoutes); err != nil {
		t.Fatal(err)
	}
	if err := Routes(second, secondRoutes); err != nil {
		t.Fatal(err)
	}
	firstSearch := slices.ContainsFunc(firstRoutes.infos, func(info contractshttp.Info) bool { return info.Path == "/search" })
	secondSearch := slices.ContainsFunc(secondRoutes.infos, func(info contractshttp.Info) bool { return info.Path == "/search" })
	if firstSearch || !secondSearch {
		t.Fatal("Search registration crossed application containers")
	}
}

func TestWorkspaceFactoryUsesOwningApplicationAndValidatesPorts(t *testing.T) {
	for _, name := range []string{"valid", "missing registry", "wrong registry", "nil registry", "failed registry", "missing preferences", "wrong preferences", "nil preferences", "failed preferences"} {
		t.Run(name, func(t *testing.T) {
			app := fakes.App(t)
			registry := workspace.NewRegistry()
			app.Instance(contracts.WorkspaceRegistryBinding, registry)
			app.Instance(contracts.WorkspacePreferencesBinding, &workspacePreferences{})
			cause := errors.New("private storage failure")
			switch name {
			case "missing registry":
				app.Bind(contracts.WorkspaceRegistryBinding, func(foundation.Application) (any, error) {
					return nil, framework.NewBindingNotFoundError(contracts.WorkspaceRegistryBinding)
				})
			case "wrong registry":
				app.Instance(contracts.WorkspaceRegistryBinding, "wrong")
			case "nil registry":
				app.Instance(contracts.WorkspaceRegistryBinding, (*workspace.Registry)(nil))
			case "failed registry":
				app.Bind(contracts.WorkspaceRegistryBinding, func(foundation.Application) (any, error) { return nil, cause })
			case "missing preferences":
				app.Bind(contracts.WorkspacePreferencesBinding, func(foundation.Application) (any, error) {
					return nil, framework.NewBindingNotFoundError(contracts.WorkspacePreferencesBinding)
				})
			case "wrong preferences":
				app.Instance(contracts.WorkspacePreferencesBinding, "wrong")
			case "nil preferences":
				app.Instance(contracts.WorkspacePreferencesBinding, (*workspacePreferences)(nil))
			case "failed preferences":
				app.Bind(contracts.WorkspacePreferencesBinding, func(foundation.Application) (any, error) { return nil, cause })
			}
			service, err := makeWorkspace(app)
			if name == "valid" {
				if err != nil || service == nil || service.Registry() != registry {
					t.Fatalf("workspace factory = %#v, %v", service, err)
				}
				return
			}
			if service != nil || errs.KindOf(err) != errs.Unavailable {
				t.Fatalf("invalid workspace factory = %#v, %v", service, err)
			}
			if (name == "failed registry" || name == "failed preferences") && !errors.Is(err, cause) {
				t.Fatal("storage error cause was lost")
			}
		})
	}
}
