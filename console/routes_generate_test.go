package console

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorazana/core/module"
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

func TestWriteRoutesFindsGroupedModulesAndRemovesStaleFiles(t *testing.T) {
	root := t.TempDir()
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

	changed, err := WriteRoutes(root, routes, true)
	if err != nil || strings.Join(changed, ",") != "modules/billing/resources/js/routes.generated.ts,modules/numbering/resources/js/routes.generated.ts,modules/operations/health/resources/js/routes.generated.ts" {
		t.Fatalf("check = %v %v", changed, err)
	}
	if _, err := os.Stat(filepath.Join(root, "modules/numbering/resources/js", RoutesFile)); err == nil {
		t.Fatal("check wrote a file")
	}
	if _, err := WriteRoutes(root, routes, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatal("stale generated file kept")
	}
	if changed, err := WriteRoutes(root, routes, true); err != nil || len(changed) != 0 {
		t.Fatalf("drift after write = %v %v", changed, err)
	}
	if _, err := WriteRoutes(root, []module.NamedRoute{{Name: "absent.index", Owner: "absent", Method: "GET", Path: "/a"}}, true); err == nil {
		t.Fatal("routes of a module without a directory accepted")
	}
}

func TestWriteRoutesIncludesCoreWithoutModuleGo(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "core", "resources", "js"), 0o755); err != nil {
		t.Fatal(err)
	}
	routes := []module.NamedRoute{{Name: "core.workspace.home", Owner: "core", Method: "GET", Path: "/dashboard", Params: []string{}}, {Name: "core.workspace.app.show", Owner: "core", Method: "GET", Path: "/workspaces/{key}", Params: []string{"key"}}}
	changed, err := WriteRoutes(root, routes, false)
	if err != nil || len(changed) != 1 || changed[0] != "core/resources/js/routes.generated.ts" {
		t.Fatalf("core output = %v, %v", changed, err)
	}
	file := filepath.Join(root, "core", "resources", "js", RoutesFile)
	data, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(data), "workspace: {") || !strings.Contains(string(data), "route<'key', 'get'>('core.workspace.app.show'") {
		t.Fatalf("core file = %s, %v", data, err)
	}
	if drift, err := WriteRoutes(root, routes, true); err != nil || len(drift) != 0 {
		t.Fatalf("core drift = %v, %v", drift, err)
	}
	if changed, err := WriteRoutes(root, nil, true); err != nil || len(changed) != 1 {
		t.Fatalf("stale core check = %v, %v", changed, err)
	}
	if _, err := WriteRoutes(root, nil, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("stale core file remains: %v", err)
	}
}
