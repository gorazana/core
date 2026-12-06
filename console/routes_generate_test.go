package console

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"
	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/route"
	mocksconsole "github.com/goravel/framework/mocks/console"
	"github.com/stretchr/testify/mock"

	"github.com/gorazana/core/http/pipeline"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
)

var numberingRoutes = []module.NamedRoute{
	{Name: "numbering.index", Owner: "numbering", Method: "GET", Path: "/numbering", Params: []string{}},
	{Name: "numbering.sequences.show", Owner: "numbering", Method: "GET", Path: "/numbering/sequences/{key}", Params: []string{"key"}},
	{Name: "numbering.sequences.update", Owner: "numbering", Method: "POST", Path: "/numbering/sequences/{key}", Params: []string{"key"}},
}

func TestRenderRoutesNestsNamesWithTypedParameters(t *testing.T) {
	out, err := RenderRoutes("numbering", numberingRoutes)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		routesHeader,
		"import { route } from '@core/lib/routes'",
		"  index: route<never, 'get'>('numbering.index', 'get', '/numbering'),\n",
		"  sequences: {\n    show: route<'key', 'get'>('numbering.sequences.show', 'get', '/numbering/sequences/{key}'),\n",
		"    update: route<'key', 'post'>('numbering.sequences.update', 'post', '/numbering/sequences/{key}'),\n  },\n",
		"} as const\n\nexport default routes\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if _, err := RenderRoutes("numbering", append(numberingRoutes, module.NamedRoute{Name: "numbering.index.extra", Owner: "numbering", Method: "GET", Path: "/x"})); err == nil {
		t.Error("a name extending a route was accepted")
	}
	if _, err := RenderRoutes("other", numberingRoutes); err == nil {
		t.Error("another owner's routes were rendered")
	}
}

func TestWriteRoutesUsesGroupedPublicationsAndRemovesStaleFiles(t *testing.T) {
	root := t.TempDir()
	publications := map[string]string{"core": filepath.Join(root, "core"), "numbering": filepath.Join(root, "modules", "numbering"), "health": filepath.Join(root, "modules", "operations", "health"), "billing": filepath.Join(root, "modules", "billing")}
	for _, dir := range []string{"modules/numbering", "modules/operations/health", "modules/billing"} {
		if err := os.MkdirAll(filepath.Join(root, dir, "resources", "js"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, dir, "module.go"), []byte("package m\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	stale := filepath.Join(root, "modules/billing/resources/js", RoutesFile)
	if err := os.WriteFile(stale, []byte(routesHeader+"old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	health := []module.NamedRoute{{Name: "health.status", Owner: "health", Method: "GET", Path: "/health", Params: []string{}}}
	routes := append(append([]module.NamedRoute{}, numberingRoutes...), health...)

	changed, err := WriteRoutes(root, publications, routes, true)
	if err != nil || strings.Join(changed, ",") != "modules/billing/resources/js/routes.generated.ts,modules/numbering/resources/js/routes.generated.ts,modules/operations/health/resources/js/routes.generated.ts" {
		t.Fatalf("check = %v %v", changed, err)
	}
	if _, err := os.Stat(filepath.Join(root, "modules/numbering/resources/js", RoutesFile)); err == nil {
		t.Fatal("check wrote a file")
	}
	if _, err := WriteRoutes(root, publications, routes, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatal("stale generated file kept")
	}
	if changed, err := WriteRoutes(root, publications, routes, true); err != nil || len(changed) != 0 {
		t.Fatalf("drift after write = %v %v", changed, err)
	}
	if _, err := WriteRoutes(root, publications, []module.NamedRoute{{Name: "absent.index", Owner: "absent", Method: "GET", Path: "/a"}}, true); err == nil {
		t.Fatal("routes of a module without a directory accepted")
	}
}

func TestWriteRoutesIncludesCoreWithoutModuleGo(t *testing.T) {
	root := t.TempDir()
	publications := map[string]string{"core": filepath.Join(root, "core")}
	if err := os.MkdirAll(filepath.Join(root, "core", "resources", "js"), 0o755); err != nil {
		t.Fatal(err)
	}
	routes := []module.NamedRoute{{Name: "core.workspace.home", Owner: "core", Method: "GET", Path: "/dashboard", Params: []string{}}, {Name: "core.workspace.app.show", Owner: "core", Method: "GET", Path: "/workspaces/{key}", Params: []string{"key"}}}
	changed, err := WriteRoutes(root, publications, routes, false)
	if err != nil || len(changed) != 1 || changed[0] != "core/resources/js/routes.generated.ts" {
		t.Fatalf("core output = %v, %v", changed, err)
	}
	file := filepath.Join(root, "core", "resources", "js", RoutesFile)
	data, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(data), "workspace: {") || !strings.Contains(string(data), "route<'key', 'get'>('core.workspace.app.show'") {
		t.Fatalf("core file = %s, %v", data, err)
	}
	if drift, err := WriteRoutes(root, publications, routes, true); err != nil || len(drift) != 0 {
		t.Fatalf("core drift = %v, %v", drift, err)
	}
	if changed, err := WriteRoutes(root, publications, nil, true); err != nil || len(changed) != 1 {
		t.Fatalf("stale core check = %v, %v", changed, err)
	}
	if _, err := WriteRoutes(root, publications, nil, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("stale core file remains: %v", err)
	}
}

func TestWriteRoutesUsesOnlyExplicitPublicationsAndPreservesAuthoredFiles(t *testing.T) {
	root := t.TempDir()
	for _, owner := range []string{"numbering", "unlisted"} {
		directory := filepath.Join(root, "modules", owner)
		if err := os.MkdirAll(filepath.Join(directory, "resources", "js"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, "module.go"), []byte("package fixture\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	unlisted := filepath.Join(root, "modules", "unlisted", "resources", "js", RoutesFile)
	kept := routesHeader + "unlisted output\n"
	if err := os.WriteFile(unlisted, []byte(kept), 0o644); err != nil {
		t.Fatal(err)
	}
	publications := map[string]string{"numbering": filepath.Join(root, "modules", "numbering")}
	if _, err := WriteRoutes(root, publications, numberingRoutes, false); err != nil {
		t.Fatal(err)
	}
	if actual, err := os.ReadFile(unlisted); err != nil || string(actual) != kept {
		t.Fatalf("discovered an unlisted publication: %q, %v", actual, err)
	}
	authored := filepath.Join(publications["numbering"], "resources", "js", RoutesFile)
	if err := os.WriteFile(authored, []byte("// Maintained by the application\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if changed, err := WriteRoutes(root, publications, nil, false); err != nil || len(changed) != 0 {
		t.Fatalf("authored file treated as stale generation: %v, %v", changed, err)
	}
	if actual, err := os.ReadFile(authored); err != nil || string(actual) != "// Maintained by the application\n" {
		t.Fatalf("authored file changed: %q, %v", actual, err)
	}
}

func TestWriteRoutesValidatesAllPublicationInputsBeforeOutput(t *testing.T) {
	for _, name := range []string{"missing inventory", "missing owner", "invalid owner", "empty directory", "unclean directory", "root directory", "outside directory", "duplicate directory"} {
		t.Run(name, func(t *testing.T) {
			root, outside := t.TempDir(), t.TempDir()
			publications := map[string]string{"numbering": filepath.Join(root, "modules", "numbering"), "billing": filepath.Join(root, "modules", "billing")}
			stale := filepath.Join(publications["billing"], "resources", "js", RoutesFile)
			if err := os.MkdirAll(filepath.Dir(stale), 0o755); err != nil {
				t.Fatal(err)
			}
			original := routesHeader + "must remain untouched\n"
			if err := os.WriteFile(stale, []byte(original), 0o644); err != nil {
				t.Fatal(err)
			}
			invalid := maps.Clone(publications)
			switch name {
			case "missing inventory":
				invalid = nil
			case "missing owner":
				invalid[""] = filepath.Join(root, "modules", "other")
			case "invalid owner":
				invalid["Other"] = filepath.Join(root, "modules", "other")
			case "empty directory":
				invalid["other"] = ""
			case "unclean directory":
				invalid["other"] = root + string(filepath.Separator) + "modules" + string(filepath.Separator) + ".." + string(filepath.Separator) + "other"
			case "root directory":
				invalid["other"] = root
			case "outside directory":
				invalid["other"] = outside
			case "duplicate directory":
				invalid["other"] = publications["numbering"]
			}
			if _, err := WriteRoutes(root, invalid, numberingRoutes, false); err == nil {
				t.Fatal("invalid publication inventory accepted")
			}
			if actual, err := os.ReadFile(stale); err != nil || string(actual) != original {
				t.Fatalf("invalid inventory removed stale output: %q, %v", actual, err)
			}
			for _, directory := range []string{publications["numbering"], outside} {
				if _, err := os.Stat(filepath.Join(directory, "resources", "js", RoutesFile)); !os.IsNotExist(err) {
					t.Fatalf("invalid inventory wrote output at %s: %v", directory, err)
				}
			}
		})
	}
}

func TestWriteRoutesRendersEverythingBeforeChangingFiles(t *testing.T) {
	root := t.TempDir()
	publications := map[string]string{"numbering": filepath.Join(root, "modules", "numbering"), "billing": filepath.Join(root, "modules", "billing")}
	stale := filepath.Join(publications["billing"], "resources", "js", RoutesFile)
	if err := os.MkdirAll(filepath.Dir(stale), 0o755); err != nil {
		t.Fatal(err)
	}
	original := routesHeader + "previous output\n"
	if err := os.WriteFile(stale, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	routes := append(slices.Clone(numberingRoutes), module.NamedRoute{Name: "numbering.index.extra", Owner: "numbering", Method: "GET", Path: "/collision"})
	if _, err := WriteRoutes(root, publications, routes, false); err == nil {
		t.Fatal("colliding route tree accepted")
	}
	if actual, err := os.ReadFile(stale); err != nil || string(actual) != original {
		t.Fatalf("failed render removed output: %q, %v", actual, err)
	}
	if _, err := os.Stat(filepath.Join(publications["numbering"], "resources", "js", RoutesFile)); !os.IsNotExist(err) {
		t.Fatalf("failed render wrote output: %v", err)
	}
}

func TestWriteRoutesPreservesExplicitLinkedPublicationWrites(t *testing.T) {
	root, checkout := t.TempDir(), t.TempDir()
	publication := filepath.Join(root, "modules", "packages", "numbering")
	if err := os.MkdirAll(filepath.Dir(publication), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(checkout, publication); err != nil {
		t.Fatal(err)
	}
	publications := map[string]string{"numbering": publication}
	changed, err := WriteRoutes(root, publications, numberingRoutes, false)
	if err != nil || !slices.Equal(changed, []string{"modules/packages/numbering/resources/js/routes.generated.ts"}) {
		t.Fatalf("linked publication = %v, %v", changed, err)
	}
	file := filepath.Join(checkout, "resources", "js", RoutesFile)
	before, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(before), "numbering.sequences.show") {
		t.Fatalf("linked checkout output = %q, %v", before, err)
	}
	if _, err := WriteRoutes(root, map[string]string{"numbering": checkout}, nil, false); err == nil {
		t.Fatal("external source directory accepted as a publication")
	}
	if actual, err := os.ReadFile(file); err != nil || string(actual) != string(before) {
		t.Fatalf("rejected source directory changed its output: %q, %v", actual, err)
	}
	if changed, err := WriteRoutes(root, publications, nil, true); err != nil || len(changed) != 1 {
		t.Fatalf("linked stale check = %v, %v", changed, err)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("check deleted linked output: %v", err)
	}
	if _, err := WriteRoutes(root, publications, nil, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("stale linked output remains: %v", err)
	}
}

func TestWriteRoutesRejectsAliasedNewPublicationDirectories(t *testing.T) {
	root, checkout := t.TempDir(), t.TempDir()
	publications := map[string]string{}
	for _, owner := range []string{"numbering", "health"} {
		link := filepath.Join(root, "modules", owner)
		if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(checkout, link); err != nil {
			t.Fatal(err)
		}
		publications[owner] = filepath.Join(link, "new")
	}
	routes := append(slices.Clone(numberingRoutes), module.NamedRoute{Name: "health.status", Owner: "health", Method: "GET", Path: "/health"})
	if _, err := WriteRoutes(root, publications, routes, false); err == nil {
		t.Error("two publications for one not-yet-created destination were accepted")
	}
	if _, err := os.Stat(filepath.Join(checkout, "new")); !os.IsNotExist(err) {
		t.Fatalf("invalid publication aliases created output: %v", err)
	}
}

type generatedRouteTable struct {
	route.Route
	routes []contractshttp.Info
}

func (r *generatedRouteTable) GetRoutes() []contractshttp.Info { return slices.Clone(r.routes) }

func routeGenerationApp(t *testing.T, owner, routePath string) foundation.Application {
	t.Helper()
	app := fakes.App(t)
	table := &generatedRouteTable{}
	app.Instance(binding.Route, table)
	metadata := []byte(fmt.Sprintf(`{"schema":2,"key":%q,"package":"example.test/routes","version":"1.0.0","core":"^0.9.0","title":"Routes","summary":"Generation fixture"}`, owner))
	registry := unfinishedConsoleRegistry(t, app, module.New(metadata))
	pipeline.Routes.Add(module.For(app, owner), func(route.Router) {
		table.routes = append(table.routes, contractshttp.Info{Method: "GET", Path: routePath, Name: owner + ".index"})
	})
	for _, register := range pipeline.Routes.All(registry) {
		register(table)
	}
	if err := registry.Finalize(); err != nil {
		t.Fatal(err)
	}
	return app
}

func TestRoutesGenerateReadsThePassedApplicationRegistry(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	first := routeGenerationApp(t, "alpha", "/first")
	second := routeGenerationApp(t, "alpha", "/second")
	for _, tc := range []struct {
		name      string
		app       foundation.Application
		routePath string
	}{
		{"first", first, "/first"}, {"second", second, "/second"},
	} {
		directory := filepath.Join(root, "modules", tc.name)
		ctx := mocksconsole.NewContext(t)
		ctx.EXPECT().OptionBool("check").Return(false)
		ctx.EXPECT().Info(mock.Anything).Maybe()
		command := &RoutesGenerate{App: tc.app, PublicationDirectories: map[string]string{"alpha": directory}}
		if err := command.Handle(ctx); err != nil {
			t.Fatal(err)
		}
		actual, err := os.ReadFile(filepath.Join(directory, "resources", "js", RoutesFile))
		if err != nil || !strings.Contains(string(actual), "'alpha.index', 'get', '"+tc.routePath+"'") {
			t.Fatalf("%s registry output = %q, %v", tc.name, actual, err)
		}
	}
}

func TestRoutesGenerateRejectsUnavailableOrUnfinalizedRegistryBeforeOutput(t *testing.T) {
	unfinalized := fakes.App(t)
	unfinishedConsoleRegistry(t, unfinalized)
	invalid := fakes.App(t)
	module.Bind(invalid, module.NewRegistry(module.New([]byte(`{"schema":1}`))))
	for _, tc := range []struct {
		name string
		app  foundation.Application
	}{
		{"missing application", nil}, {"unfinalized", unfinalized}, {"invalid registry", invalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			directory := filepath.Join(root, "core")
			command := &RoutesGenerate{App: tc.app, PublicationDirectories: map[string]string{"core": directory}}
			if err := command.Handle(nil); err == nil {
				t.Fatal("invalid registry entered generation")
			}
			if _, err := os.Stat(directory); !os.IsNotExist(err) {
				t.Fatalf("invalid registry changed files: %v", err)
			}
		})
	}
}
