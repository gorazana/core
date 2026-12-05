package http

import (
	"context"
	"errors"
	"testing"

	"github.com/goravel/framework/contracts/foundation"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/entitlement"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
)

type featureService struct {
	contracts.Entitlements
	allowed bool
	calls   int
}

func (s *featureService) Allows(context.Context, string) bool { s.calls++; return s.allowed }

type failingFeatureApp struct {
	foundation.Application
	cause     error
	panicMake bool
}

func (app failingFeatureApp) Make(key any) (any, error) {
	if key == contracts.EntitlementsBinding {
		if app.panicMake {
			panic("fixture entitlement resolver")
		}
		return nil, app.cause
	}
	return app.Application.Make(key)
}

func featureApplication(t *testing.T, defaultValue bool) foundation.Application {
	t.Helper()
	app := fakes.App(t)
	r := module.NewRegistry()
	module.Bind(app, r)
	r.Providers(app.MakeConfig())
	entitlement.Features.Add(module.For(app, "core"), entitlement.Feature{Key: "core.testing", Default: defaultValue})
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
	return app
}

func TestFeatureDefaultsAndServicesStayApplicationLocal(t *testing.T) {
	yes, no := featureApplication(t, true), featureApplication(t, false)
	for _, test := range []struct {
		app  foundation.Application
		key  string
		want bool
	}{{yes, "core.testing", true}, {no, "core.testing", false}, {yes, "core.unknown", false}} {
		got, err := featureAllowed(test.app, t.Context(), test.key)
		if err != nil || got != test.want {
			t.Fatalf("feature %s = %v, %v; want %v", test.key, got, err, test.want)
		}
	}
	service := &featureService{allowed: false}
	yes.Instance(contracts.EntitlementsBinding, service)
	if got, err := featureAllowed(yes, t.Context(), "core.testing"); err != nil || got || service.calls != 1 {
		t.Fatalf("installed service did not override default: %v, %v, calls=%d", got, err, service.calls)
	}
	service.allowed = true
	no.Instance(contracts.EntitlementsBinding, service)
	if got, err := featureAllowed(no, t.Context(), "core.testing"); err != nil || !got || service.calls != 2 {
		t.Fatalf("installed service did not grant feature: %v, %v, calls=%d", got, err, service.calls)
	}
}

func TestFeatureResolutionFailsClosedForInvalidApplicationBindings(t *testing.T) {
	cause := errors.New("entitlement store unavailable")
	for _, test := range []struct {
		name      string
		value     any
		failure   bool
		panicMake bool
	}{
		{name: "nil", value: nil}, {name: "typed nil", value: (*featureService)(nil)}, {name: "wrong type", value: "wrong"}, {name: "resolution error", failure: true}, {name: "resolution panic", panicMake: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var app foundation.Application = featureApplication(t, true)
			app.Instance(contracts.EntitlementsBinding, test.value)
			if test.failure || test.panicMake {
				app = failingFeatureApp{Application: app, cause: cause, panicMake: test.panicMake}
			}
			got, err := featureAllowed(app, t.Context(), "core.testing")
			if got || errs.KindOf(err) != errs.Unavailable {
				t.Fatalf("invalid binding allowed default: %v, %v", got, err)
			}
			if test.failure && !errors.Is(err, cause) {
				t.Fatalf("resolver cause was lost: %v", err)
			}
		})
	}
	if got, err := featureAllowed(nil, t.Context(), "core.testing"); got || errs.KindOf(err) != errs.Unavailable {
		t.Fatalf("nil app = %v, %v", got, err)
	}
}

func TestFeatureDefaultsRequireFinalizedApplicationRegistry(t *testing.T) {
	app := fakes.App(t)
	r := module.NewRegistry()
	module.Bind(app, r)
	r.Providers(app.MakeConfig())
	entitlement.Features.Add(module.For(app, "core"), entitlement.Feature{Key: "core.testing", Default: true})
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	if allowed, err := featureAllowed(app, t.Context(), "core.testing"); allowed || errs.KindOf(err) != errs.Unavailable {
		t.Fatalf("unfinalized feature = %v, %v", allowed, err)
	} else if !errs.Is(err, "core.modules.unavailable") {
		t.Fatalf("unfinalized registry error = %v", err)
	}
}

func TestModuleRoutesOnlyAllowUnmatchedFallbackWithReadyRegistry(t *testing.T) {
	app := fakes.App(t)
	r := module.NewRegistry()
	module.Bind(app, r)
	r.Providers(app.MakeConfig())

	// An unmatched request cannot bypass a missing or unfinalized registry.
	for _, candidate := range []foundation.Application{nil, app} {
		if allowed, err := moduleRouteEnabled(candidate, t.Context(), "GET", ""); allowed || errs.KindOf(err) != errs.Unavailable {
			t.Fatalf("unready fallback = %v, %v", allowed, err)
		}
	}
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"GET", "HEAD", "POST"} {
		if allowed, err := moduleRouteEnabled(app, t.Context(), method, ""); !allowed || err != nil {
			t.Fatalf("router's unmatched %s fallback = %v, %v", method, allowed, err)
		}
		// Nonempty route patterns still require proven ownership; do not
		// interpret an unknown registered route as a public fallback.
		if allowed, err := moduleRouteEnabled(app, t.Context(), method, "/unowned"); allowed || !errs.Is(err, "core.routes.unknown_owner") {
			t.Fatalf("unowned %s route = %v, %v", method, allowed, err)
		}
	}
}
