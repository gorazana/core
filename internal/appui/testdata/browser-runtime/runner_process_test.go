package browser_test

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/goravel/framework/contracts/foundation"
	frameworkscheduler "github.com/goravel/framework/schedule"
	"github.com/gorazana/core/contracts/security"
	coredatabase "github.com/gorazana/core/database"
	"github.com/gorazana/core/facades"
	"github.com/gorazana/core/http/featuretest"
	"github.com/gorazana/core/module"

	"example.test/uiapp/bootstrap"
)

type observedRunner struct {
	checked *bool
	app     foundation.Application
}

func (observedRunner) Signature() string { return "fixture:runner" }
func (r observedRunner) ShouldRun() bool {
	*r.checked = true
	return frameworkscheduler.NewScheduleRunner(r.app.MakeConfig(), r.app.MakeSchedule()).ShouldRun()
}
func (observedRunner) Run() error      { return nil }
func (observedRunner) Shutdown() error { return nil }
func TestRegistryRunnerSelection(t *testing.T) {
	for _, mode := range []string{"enabled", "disabled"} {
		t.Run(mode, func(t *testing.T) {
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, exe, "-test.run=^TestRegistryRunnerProcess$")
			cmd.Env = append(os.Environ(), "STARTER_TEST_RUNNER_MODE="+mode)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("runner process: %v\n%s", err, out)
			}
		})
	}
}
func TestRegistryRunnerProcess(t *testing.T) {
	mode := os.Getenv("STARTER_TEST_RUNNER_MODE")
	if mode == "" {
		t.Skip("isolated child process only")
	}
	if mode == "disabled" {
		facades.Config().Add("app.disabled_runners", []string{"fixture:*", "goravel:schedule"})
	}
	checked := false
	app := featuretest.BrowserFixture(t, bootstrap.Setup, func(builder foundation.ApplicationBuilder) foundation.ApplicationBuilder {
		return builder.WithRunners(func() []foundation.Runner {
			return []foundation.Runner{observedRunner{checked: &checked, app: facades.App()}}
		})
	})
	if len(app.MakeSchedule().Events()) != 1 {
		t.Fatal("schedule missing before runner configuration")
	}
	if checked != (mode == "enabled") {
		t.Fatal("process disabled_runners not respected")
	}
}

func TestDocumentationRemoval(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestDocumentationRemovalProcess$")
	cmd.Env = append(os.Environ(), "STARTER_TEST_REMOVE_DOCUMENTATION=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("removal process: %v\n%s", err, out)
	}
}
func TestDocumentationRemovalProcess(t *testing.T) {
	if os.Getenv("STARTER_TEST_REMOVE_DOCUMENTATION") != "1" {
		t.Skip("isolated child process only")
	}
	// The generator proof removes this descriptor from Modules before compiling
	// this application, retaining the source checkout and unrelated providers.
	// Every bootstrap callback therefore closes over the same final registry.
	app := fixture(t)
	if !featuretest.ModuleInstalled(app, "access") {
		t.Fatal("independent permission provider missing from the fixture")
	}
	if featuretest.ModuleInstalled(app, "access") {
		if _, err := facades.Resolve[security.Catalogue](security.CatalogueBinding); err != nil {
			t.Fatalf("permission catalogue disappeared with optional Documentation: %v", err)
		}
	}
	for _, route := range app.MakeRoute().GetRoutes() {
		if strings.Contains(route.Path, "documentation") {
			t.Errorf("removed module route: %s", route.Path)
		}
	}
	registry, err := module.Of(app)
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Err(); err != nil {
		t.Fatal(err)
	}
	for _, migration := range coredatabase.ScopedMigrations.All(registry) {
		if strings.Contains(migration.Signature, "documentation") {
			t.Error("removed module migration")
		}
	}
}
