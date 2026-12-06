package routes

import (
	"errors"
	"fmt"
	"io"
	"mime"
	nethttp "net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/goravel/framework/contracts/foundation"
	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/route"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
)

type routeApplication struct {
	foundation.Application
	root, public, resources string
	router                  *routeRecorder
	routeFailure            any
}

func (a *routeApplication) BasePath(parts ...string) string   { return routePath(a.root, parts...) }
func (a *routeApplication) PublicPath(parts ...string) string { return routePath(a.public, parts...) }
func (a *routeApplication) ResourcePath(parts ...string) string {
	return routePath(a.resources, parts...)
}
func (a *routeApplication) MakeRoute() route.Route {
	if a.routeFailure != nil {
		panic(a.routeFailure)
	}
	return a.router
}
func routePath(root string, parts ...string) string {
	if len(parts) > 0 && filepath.IsAbs(parts[0]) {
		return filepath.Join(parts...)
	}
	return filepath.Join(append([]string{root}, parts...)...)
}

type routeRecorder struct {
	route.Route
	infos     []contractshttp.Info
	handlers  map[string]contractshttp.HandlerFunc
	static    map[string]string
	files     map[string]nethttp.FileSystem
	fallbacks int
}

func (r *routeRecorder) Fallback(contractshttp.HandlerFunc) { r.fallbacks++ }
func (r *routeRecorder) GetRoutes() []contractshttp.Info    { return r.infos }
func (r *routeRecorder) Get(path string, handler contractshttp.HandlerFunc) route.Action {
	r.infos = append(r.infos, contractshttp.Info{Method: "GET|HEAD", Path: path})
	if r.handlers == nil {
		r.handlers = map[string]contractshttp.HandlerFunc{}
	}
	r.handlers[path] = handler
	return routeAction{recorder: r, index: len(r.infos) - 1}
}
func (r *routeRecorder) Static(prefix, directory string) route.Action {
	if r.static == nil {
		r.static = map[string]string{}
	}
	r.static[prefix] = directory
	return routeAction{}
}
func (r *routeRecorder) StaticFS(prefix string, files nethttp.FileSystem) route.Action {
	if r.files == nil {
		r.files = map[string]nethttp.FileSystem{}
	}
	r.files[prefix] = files
	return routeAction{}
}

type routeAction struct {
	route.Action
	recorder *routeRecorder
	index    int
}

func (a routeAction) Name(name string) route.Action {
	a.recorder.infos[a.index].Name = name
	return a
}

func webApplication(t *testing.T, owners ...string) *routeApplication {
	t.Helper()
	root := t.TempDir()
	app := &routeApplication{Application: fakes.App(t), root: root, public: filepath.Join(root, "public"), resources: filepath.Join(root, "core", "resources"), router: &routeRecorder{}}
	modules := []module.Module{module.New([]byte(`{"schema":2,"key":"core","package":"github.com/gorazana/core","version":"` + module.CoreVersion + `","core":"^` + module.CoreVersion + `","title":"Core","summary":"Core fixture"}`))}
	for _, owner := range owners {
		modules = append(modules, module.New([]byte(fmt.Sprintf(`{"schema":2,"key":%q,"package":%q,"version":"1.0.0","core":"^0.9.0","title":%q,"summary":%q}`, owner, "example.test/"+owner, owner+".title", owner+".summary"))))
	}
	r := module.NewRegistry(modules...)
	module.Bind(app, r)
	r.Providers(app.MakeConfig())
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	return app
}

func TestStaticAssetDefaultsUseConfiguredTargetPaths(t *testing.T) {
	app := webApplication(t)
	app.public = filepath.Join(app.root, "target", "public")
	app.resources = filepath.Join(app.root, "target", "resources")
	for _, test := range []struct{ prefix, directory, want string }{
		{"/public", "public", app.public},
		{"/build", "public/build", filepath.Join(app.public, "build")},
		{"/brand/identity", "core/resources/brand/identity", filepath.Join(app.resources, "brand", "identity")},
		{"/build", "custom/build", app.BasePath("custom/build")},
		{"/build", filepath.Join(app.root, "explicit"), filepath.Join(app.root, "explicit")},
		{"/brand/identity", "custom/identity", app.BasePath("custom/identity")},
		{"/custom", "public/build", app.BasePath("public/build")},
		{"/brand/icons", "custom/icons", app.BasePath("custom/icons")},
	} {
		if got := staticAssetDirectory(app, test.prefix, test.directory); got != test.want {
			t.Errorf("%s -> %s = %s, want %s", test.prefix, test.directory, got, test.want)
		}
	}
}

func TestStaticAssetWebDefaultsStayUnderApplicationRoot(t *testing.T) {
	app := webApplication(t)
	for prefix, directory := range map[string]string{"/public": "public", "/build": "public/build", "/brand/identity": "core/resources/brand/identity"} {
		if got := staticAssetDirectory(app, prefix, directory); got != app.BasePath(directory) {
			t.Errorf("web %s = %s, want %s", prefix, got, app.BasePath(directory))
		}
	}
}

func TestWebUsesOwningApplicationAndPassedRouter(t *testing.T) {
	first, second := webApplication(t, "alpha"), webApplication(t, "bravo")
	for _, test := range []struct {
		app   *routeApplication
		owner string
	}{{first, "alpha"}, {second, "bravo"}} {
		directory := test.app.BasePath("modules", test.owner, "resources", "brand", "icons")
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, test.owner+".svg"), []byte(test.owner), 0o644); err != nil {
			t.Fatal(err)
		}
		passed := &routeRecorder{}
		if err := Web(test.app, passed, nil); err != nil {
			t.Fatal(err)
		}
		if test.app.router.fallbacks != 1 || len(test.app.router.infos) != 0 || passed.fallbacks != 0 {
			t.Fatal("fallback or ordinary routes used the wrong router")
		}
		if len(passed.infos) != 2 || passed.infos[0].Name != "core.public.home" || passed.infos[0].Path != "/" || passed.infos[1].Name != "core.brand.styles" || passed.infos[1].Path != "/theme.css" {
			t.Fatalf("web routes = %#v", passed.infos)
		}
		if passed.static["public"] != test.app.PublicPath() || passed.static["build"] != test.app.PublicPath("build") || passed.static["brand/identity"] != test.app.ResourcePath("brand", "identity") {
			t.Fatalf("static roots = %#v", passed.static)
		}
		icons := passed.files["brand/icons"]
		if icons == nil {
			t.Fatal("missing brand icon filesystem")
		}
		file, err := icons.Open(test.owner + ".svg")
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(file)
		file.Close()
		if err != nil || string(data) != test.owner {
			t.Fatalf("owned icon = %q, %v", data, err)
		}
		other := "alpha"
		if test.owner == other {
			other = "bravo"
		}
		if file, err := icons.Open(other + ".svg"); err == nil {
			file.Close()
			t.Fatal("foreign application's icon was exposed")
		}
	}
	if got := mime.TypeByExtension(".webmanifest"); got != "application/manifest+json" {
		t.Fatalf("manifest MIME = %q", got)
	}
}

func TestWebRejectsUnavailableInputsBeforeRouteMutation(t *testing.T) {
	for _, name := range []string{"nil application", "typed nil application", "wrong registry", "invalid registry", "nil router", "typed nil router", "missing application router", "panicking application router"} {
		t.Run(name, func(t *testing.T) {
			app := webApplication(t)
			var application foundation.Application = app
			passed := &routeRecorder{}
			var router route.Router = passed
			switch name {
			case "nil application":
				application = nil
			case "typed nil application":
				application = (*routeApplication)(nil)
			case "wrong registry":
				app.Instance("core.modules", "wrong")
				app.Fresh("core.modules")
			case "invalid registry":
				module.Bind(app, module.NewRegistry(module.New([]byte(`{}`))))
			case "nil router":
				router = nil
			case "typed nil router":
				router = (*routeRecorder)(nil)
			case "missing application router":
				app.router = nil
			case "panicking application router":
				app.routeFailure = errors.New("private route failure")
			}
			err := Web(application, router, nil)
			if err == nil || (errs.KindOf(err) != errs.Unavailable && errs.KindOf(err) != errs.Invalid) {
				t.Fatalf("unavailable web routes = %v", err)
			}
			if len(passed.infos) != 0 || len(passed.static) != 0 || len(passed.files) != 0 || (app.router != nil && app.router.fallbacks != 0) {
				t.Fatal("invalid inputs partially registered routes")
			}
		})
	}
}

func TestWebRejectsInvalidIconCatalogueBeforeRouteMutation(t *testing.T) {
	app := webApplication(t)
	directory := app.ResourcePath("brand", "icons")
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "INVALID.svg"), []byte("invalid"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Web(app, app.router, nil); errs.KindOf(err) != errs.Invalid {
		t.Fatalf("invalid icon catalogue = %v", err)
	}
	if app.router.fallbacks != 0 || len(app.router.infos) != 0 || len(app.router.static) != 0 {
		t.Fatal("invalid icons partially registered routes")
	}
}

func TestWebPreservesExplicitIconDirectoryOverride(t *testing.T) {
	before, existed := corehttp.CoreStaticAssets["/brand/icons"]
	t.Cleanup(func() {
		if existed {
			corehttp.CoreStaticAssets["/brand/icons"] = before
		} else {
			delete(corehttp.CoreStaticAssets, "/brand/icons")
		}
	})
	corehttp.CoreStaticAssets["/brand/icons"] = "custom/icons"
	app := webApplication(t)
	if err := Web(app, app.router, nil); err != nil {
		t.Fatal(err)
	}
	if app.router.static["brand/icons"] != app.BasePath("custom/icons") || app.router.files["brand/icons"] != nil {
		t.Fatalf("explicit icon mapping = %#v, %#v", app.router.static, app.router.files)
	}
}
