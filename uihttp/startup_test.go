package uihttp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/goravel/framework/auth/access"
	contractsaccess "github.com/goravel/framework/contracts/auth/access"
	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/gorazana/core/http/pipeline"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
	"github.com/gorazana/core/ui"
)

func uiBootApplication(t *testing.T) foundation.Application {
	t.Helper()
	app := fakes.App(t)
	modules := module.NewRegistry()
	module.Bind(app, modules)
	modules.Providers(app.MakeConfig())
	if err := modules.Err(); err != nil {
		t.Fatal(err)
	}
	return app
}

func TestUIConfigurationIsApplicationLocal(t *testing.T) {
	cfg, _ := fixture(t, ui.Policy{Permission: "access.members.read"})
	for _, component := range []string{"first/Kit", "second/Kit"} {
		t.Run(component, func(t *testing.T) {
			t.Parallel()
			app := uiBootApplication(t)
			router := &testRoute{}
			app.Instance(binding.Route, router)
			selected := cfg
			selected.Component = component
			if err := Configure(app, selected); err != nil {
				t.Fatal(err)
			}
			a, err := Of(app)
			if err != nil || a.config.Component != component || a.app != app {
				t.Fatalf("application UI binding = %#v, %v", a, err)
			}
			modules, err := module.Of(app)
			if err != nil {
				t.Fatal(err)
			}
			callbacks := pipeline.Routes.All(modules)
			if len(callbacks) != 1 {
				t.Fatalf("schema route callbacks = %d", len(callbacks))
			}
			for _, register := range callbacks {
				register(router)
			}
			if err := modules.Finalize(); err != nil {
				t.Fatal(err)
			}
			if err := Finalize(app); err != nil {
				t.Fatal(err)
			}
			if a.Registry() == nil {
				t.Fatal("application did not publish its UI compilation")
			}
			named, err := modules.NamedRoute(SchemaRoute)
			if err != nil || named.Owner != "core" || named.Path != SchemaPath {
				t.Fatalf("schema route provenance = %#v, %v", named, err)
			}
		})
	}
}

func TestUIConfigureRejectsDuplicateWithoutReplacingApplicationState(t *testing.T) {
	cfg, _ := fixture(t, ui.Policy{Permission: "access.members.read"})
	app := uiBootApplication(t)
	if err := Configure(app, cfg); err != nil {
		t.Fatal(err)
	}
	first, _ := Of(app)
	if err := Configure(app, cfg); errs.KindOf(err) != errs.Invalid {
		t.Fatalf("duplicate configuration = %v", err)
	}
	if current, err := Of(app); err != nil || current != first {
		t.Fatalf("duplicate configuration replaced adapter: %p, %v", current, err)
	}
	modules, _ := module.Of(app)
	if len(pipeline.Routes.All(modules)) != 1 || modules.Err() != nil {
		t.Fatalf("duplicate configuration changed route contributions: %v", modules.Err())
	}
}

type failingUIApp struct {
	foundation.Application
	cause     error
	panicMake bool
}

func (a failingUIApp) Make(any) (any, error) {
	if a.panicMake {
		panic("fixture resolution failure")
	}
	return nil, a.cause
}

func TestUIOfFailsClosedWithoutCreatingState(t *testing.T) {
	cause := errors.New("private application binding failure")
	for _, app := range []foundation.Application{nil, failingUIApp{cause: cause}, failingUIApp{panicMake: true}} {
		if got, err := Of(app); got != nil || errs.KindOf(err) != errs.Unavailable {
			t.Fatalf("unavailable UI = %#v, %v", got, err)
		}
	}
	if _, err := Of(failingUIApp{cause: cause}); !errors.Is(err, cause) {
		t.Fatalf("UI resolution discarded cause: %v", err)
	}
	for _, value := range []any{nil, (*Adapter)(nil), "wrong"} {
		app := fakes.App(t)
		app.Instance("core.ui", value)
		if got, err := Of(app); got != nil || errs.KindOf(err) != errs.Unavailable {
			t.Fatalf("invalid UI binding %T = %#v, %v", value, got, err)
		}
	}
	app := fakes.App(t)
	before := len(app.Bindings())
	if _, err := Of(app); errs.KindOf(err) != errs.Unavailable {
		t.Fatalf("absent UI = %v", err)
	}
	if len(app.Bindings()) != before {
		t.Fatal("UI read created application state")
	}
}

func TestUIFinalizeRequiresConfigurationOnlyForDescribedModules(t *testing.T) {
	app := fakes.App(t)
	modules, _ := module.Of(app)
	if err := modules.Finalize(); err != nil {
		t.Fatal(err)
	}
	if err := Finalize(app); err != nil {
		t.Fatalf("application without described pages needs UI configuration: %v", err)
	}
	_, described := fixture(t, ui.Policy{Permission: "access.members.read"})
	if err := Finalize(described); errs.KindOf(err) != errs.Invalid {
		t.Fatalf("described application without configuration = %v", err)
	}
	if err := Finalize(uiBootApplication(t)); errs.KindOf(err) != errs.Unavailable || !errs.Is(err, "core.modules.unavailable") {
		t.Fatalf("unfinalized module registry accepted: %v", err)
	}
}

func TestUIRuntimeEnablementReadsOnlyItsApplicationRegistry(t *testing.T) {
	cfg, installed := fixture(t, ui.Policy{Permission: "access.members.read"})
	a, err := New(installed, cfg)
	if err != nil {
		t.Fatal(err)
	}
	b, err := New(fakes.App(t), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !a.access.enabled(context.Background(), "access") || b.access.enabled(context.Background(), "access") {
		t.Fatal("UI enablement leaked between application registries")
	}
	installed.Instance("core.modules", "wrong")
	installed.Fresh("core.modules")
	if a.access.enabled(context.Background(), "access") {
		t.Fatal("UI enabled a module after its registry became unavailable")
	}
}

func TestUIRuntimeGateUsesTheOwningApplicationAndFailsClosed(t *testing.T) {
	for _, mode := range []string{"allow", "deny", "missing", "wrong type"} {
		t.Run(mode, func(t *testing.T) {
			cfg, app := fixture(t, ui.Policy{Permission: "access.members.read"})
			switch mode {
			case "allow", "deny":
				gate := access.NewGate(context.Background())
				gate.Define("access.members.read", func(context.Context, map[string]any) contractsaccess.Response {
					if mode == "allow" {
						return access.NewAllowResponse()
					}
					return access.NewDenyResponse("denied")
				})
				app.Instance(binding.Gate, gate)
			case "wrong type":
				app.Instance(binding.Gate, "wrong")
			}
			a, err := New(app, cfg)
			if err != nil {
				t.Fatal(err)
			}
			if err := a.Compile(); err != nil {
				t.Fatal(err)
			}
			ctx := request(t)
			render(t, a.Schema(ctx, selection()))
			want := map[string]int{"allow": http.StatusOK, "deny": http.StatusForbidden, "missing": http.StatusServiceUnavailable, "wrong type": http.StatusServiceUnavailable}[mode]
			if got := ctx.response.recorder.Code; got != want {
				t.Fatalf("application Gate %s = %d; want %d", mode, got, want)
			}
		})
	}
}

type uiFixtureChoice struct{}

func (uiFixtureChoice) Register(foundation.Application) {}
func (uiFixtureChoice) Boot(foundation.Application)     {}
func (uiFixtureChoice) Relationship() binding.Relationship {
	return binding.Relationship{Bindings: []string{"sample.choice"}}
}

func TestUIConfigureCanPrecedeResolutionOfCapabilitySelection(t *testing.T) {
	cfg, _ := fixture(t, ui.Policy{Permission: "access.members.read"})
	app := fakes.App(t)
	var choices []module.Module
	for _, name := range []string{"first", "second"} {
		raw := fmt.Sprintf(`{"schema":2,"key":%q,"package":"example.test/%s","title":"Choice","summary":"Choice fixture","version":"1.0.0","core":"^0.9.0","provides":[{"capability":"sample.choice","version":"1.0"}]}`, name, name)
		choices = append(choices, module.New([]byte(raw), uiFixtureChoice{}))
	}
	core := module.New([]byte(`{"schema":2,"key":"core","package":"github.com/gorazana/core","title":"Core","summary":"Core fixture","version":"0.9.0","core":"^0.9.0"}`))
	modules := module.NewRegistry(append([]module.Module{core}, choices...)...)
	module.Bind(app, modules)
	if !errs.Is(modules.Err(), "core.capability.ambiguous") {
		t.Fatalf("missing provisional ambiguity: %v", modules.Err())
	}
	if err := Configure(app, cfg); err != nil {
		t.Fatal(err)
	}
	app.MakeConfig().Add("core.capabilities", map[string]string{"sample.choice": "second"})
	if len(modules.Providers(app.MakeConfig())) != 1 || modules.Err() != nil || len(pipeline.Routes.All(modules)) != 1 {
		t.Fatalf("UI hook disturbed selection or its route: %v", modules.Err())
	}
}

func TestUIConfigureRefusesRejectedSchemaRoute(t *testing.T) {
	cfg, _ := fixture(t, ui.Policy{Permission: "access.members.read"})
	app := fakes.App(t) // Its registry is already finalized.
	err := Configure(app, cfg)
	if !errs.Is(err, "core.extension.finalized") || !errs.Is(err, "core.ui.invalid_configuration") {
		t.Fatalf("finalized router accepted UI configuration: %v", err)
	}
	if _, err := Of(app); err == nil {
		t.Fatal("published an adapter without its schema route")
	}
}
