package module

import (
	"context"
	"path/filepath"
	"testing"

	frameworkconfig "github.com/goravel/framework/config"
	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/route"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/extension"
)

func TestRuntimeReadersRejectLateContributionsWithoutCrossingApplications(t *testing.T) {
	for _, installed := range []bool{false, true} {
		name := "default enablement"
		if installed {
			name = "entitlement service"
		}
		t.Run(name, func(t *testing.T) {
			first, service := readyRuntimeRegistry(t, installed)
			second, _ := readyRuntimeRegistry(t, installed)
			assertReadyRuntimeRegistry(t, first)
			assertReadyRuntimeRegistry(t, second)
			calls := service.calls
			late := extension.Define("alpha.extra", extension.Options[string]{Key: func(value string) string { return value }})
			late.Add(first.Registrar("alpha"), "alpha.rejected")
			if !errs.Is(first.Err(), "core.extension.finalized") {
				t.Fatalf("fixture did not reject the late contribution: %v", first.Err())
			}
			if _, err := first.Observe(); !errs.Is(err, "core.extension.finalized") {
				t.Fatalf("registry observation lost the late rejection: %v", err)
			}
			if got, err := first.NamedRoute("alpha.records.show"); got.Name != "" || errs.KindOf(err) != errs.Unavailable {
				t.Errorf("unhealthy registry served one route: %#v, %v", got, err)
			}
			if got, err := first.NamedRoutes(); got != nil || errs.KindOf(err) != errs.Unavailable {
				t.Errorf("unhealthy registry served route metadata: %#v, %v", got, err)
			}
			for _, method := range []string{"GET", "HEAD"} {
				if got, err := first.RouteOwner(method, "/api/alpha/{id}"); got != "" || errs.KindOf(err) != errs.Unavailable {
					t.Errorf("unhealthy registry served %s ownership: %q, %v", method, got, err)
				}
			}
			for _, key := range []string{"core", "alpha"} {
				if first.Enabled(t.Context(), key) {
					t.Errorf("unhealthy registry enabled %s", key)
				}
			}
			if service.calls != calls {
				t.Errorf("unhealthy registry consulted entitlements: %d calls after %d", service.calls, calls)
			}
			if got := late.All(first); len(got) != 0 {
				t.Errorf("rejected contribution changed the snapshot: %v", got)
			}
			assertReadyRuntimeRegistry(t, second)
		})
	}
}

type readinessEntitlements struct {
	contracts.Entitlements
	calls int
}

func (e *readinessEntitlements) ModuleEnabled(context.Context, string) bool {
	e.calls++
	return true
}

func readyRuntimeRegistry(t *testing.T, installed bool) (*Registry, *readinessEntitlements) {
	t.Helper()
	r := finalRegistry(finalModule("alpha"))
	app := newFinalApp()
	app.cfg = frameworkconfig.NewApplication(filepath.Join(t.TempDir(), "missing.env"))
	table := &finalRouteTable{}
	app.router = table
	Bind(app, r)
	r.Providers(app.cfg)
	service := &readinessEntitlements{}
	if installed {
		app.Instance(contracts.EntitlementsBinding, service)
	}
	routes, rules := finalRoutePoints()
	routes.Add(For(app, "alpha"), func(route.Router) {
		table.infos = append(table.infos, contractshttp.Info{Method: "GET|HEAD", Path: "/api/alpha/{id}", Name: "alpha.records.show"})
	})
	rules.Add(For(app, "alpha"), finalRule{Method: "GET", Path: "/api/alpha/{id}"})
	// Boot still reads and executes captured contributions before Finalize.
	for _, register := range routes.All(r) {
		register(table)
	}
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
	return r, service
}

func assertReadyRuntimeRegistry(t *testing.T, r *Registry) {
	t.Helper()
	if got, err := r.NamedRoute("alpha.records.show"); err != nil || got.Path != "/api/alpha/{id}" || got.Owner != "alpha" {
		t.Fatalf("healthy named route = %#v, %v", got, err)
	}
	if got, err := r.NamedRoutes(); err != nil || len(got) != 1 || got[0].Name != "alpha.records.show" {
		t.Fatalf("healthy route list = %#v, %v", got, err)
	}
	for _, method := range []string{"GET", "HEAD"} {
		if got, err := r.RouteOwner(method, "/api/alpha/{id}"); err != nil || got != "alpha" {
			t.Fatalf("healthy %s owner = %q, %v", method, got, err)
		}
	}
	for _, key := range []string{"core", "alpha"} {
		if !r.Enabled(t.Context(), key) {
			t.Fatalf("healthy registry disabled %s", key)
		}
	}
}
