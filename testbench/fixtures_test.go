package testbench

import (
	"encoding/json"
	"github.com/gorazana/core/internal/apppackages"
	"github.com/gorazana/core/testbench/standins"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// These schema-1 automatic-projection fixtures await the schema-2 owner decision.
func dependencyFixture(t *testing.T, key, group string, dependencies ...string) string {
	t.Helper()
	dir := t.TempDir()
	manifest, err := json.Marshal(map[string]any{
		"key": key, "defaultGroup": group, "package": "example.com/" + key,
		"requires": map[string]any{"modules": dependencies},
	})
	if err != nil {
		t.Fatal(err)
	}
	put(t, dir, "module.json", string(manifest))
	put(t, dir, "module.go", "package "+key+"\n")
	put(t, dir, "go.mod", "module example.com/"+key+"\n")
	return dir
}

func fixtureBench(t *testing.T) string {
	t.Helper()
	app := t.TempDir()
	put(t, app, "go.mod", "module example.com/bench\n")
	benchLinkedLockFixture(t, app)
	put(t, app, "bootstrap/modules.go", bare)
	put(t, app, standins.MarkerName, standins.MarkerValue)
	return app
}
func TestAutomaticFixturesAreReplacedByRealProviders(t *testing.T) {
	app := fixtureBench(t)
	consumer := dependencyFixture(t, "invoices", "finance")
	put(t, consumer, "module.json", `{"key":"invoices","defaultGroup":"finance","requires":{"bindings":["security.current_identity","security.permission_checker","tenancy.operations","tenancy.database"]},"permissions":["invoices.items.view"]}`)
	calls := []string{}
	run := func(c *exec.Cmd) error { calls = append(calls, strings.Join(c.Args, " ")); return nil }
	if err := addPackages(app, []string{consumer}, run); err != nil {
		t.Fatal(err)
	}
	var c standins.Config
	if err := json.Unmarshal([]byte(get(t, app, standins.ConfigName)), &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Bindings) != 4 || !slices.Equal(c.Permissions, []string{"invoices.items.view"}) {
		t.Fatalf("fixtures %+v", c)
	}
	if !strings.Contains(strings.Join(calls, "\n"), "artisan testbench:migrate") {
		t.Fatal("fixed tenant migrations were not run")
	}
	real := dependencyFixture(t, "zauth", "identity")
	put(t, real, "module.json", `{"key":"zauth","defaultGroup":"identity","provides":{"bindings":["security.current_identity","security.permission_checker"]}}`)
	if err := addPackages(app, []string{real}, run); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(get(t, app, standins.ConfigName)), &c); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(c.Bindings, []string{"tenancy.database", "tenancy.operations"}) {
		t.Fatalf("real identity did not replace stand-in: %+v", c)
	}
	tenant := dependencyFixture(t, "organisations", "platform")
	put(t, tenant, "module.json", `{"key":"organisations","defaultGroup":"platform","provides":{"bindings":["tenancy.database","tenancy.operations"]}}`)
	if err := addPackages(app, []string{tenant}, run); err != nil {
		t.Fatal(err)
	}
	activations, err := apppackages.ReadComposition([]byte(get(t, app, "bootstrap/modules.go")))
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range activations {
		if a.ImportPath == standins.ImportPath {
			t.Fatal("unneeded stand-in was left registered")
		}
	}
	if len(activations) != 3 {
		t.Fatal(activations)
	}
}
func TestFixturesNeverAddedToAnUnmarkedApp(t *testing.T) {
	app := t.TempDir()
	put(t, app, "go.mod", "module example.com/bench\n")
	benchLinkedLockFixture(t, app)
	put(t, app, "bootstrap/modules.go", bare)
	consumer := dependencyFixture(t, "invoices", "finance")
	put(t, consumer, "module.json", `{"key":"invoices","defaultGroup":"finance","requires":{"bindings":["security.current_identity"]}}`)
	if err := addPackages(app, []string{consumer}, func(*exec.Cmd) error { t.Fatal("unexpected process"); return nil }); err == nil {
		t.Fatal("unmarked application got automatic identity")
	}
	if get(t, app, filepath.Join("bootstrap", "modules.go")) != bare {
		t.Fatal("unmarked application modified")
	}
}
