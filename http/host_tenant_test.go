package http

import (
	"errors"
	"testing"

	"github.com/goravel/framework/contracts/foundation"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/testing/fakes"
)

// Only declared branded pages read the host's tenant; other shell-less pages,
// such as public CMS sites, skip the lookup.
func TestIncludesHostTenantInAuthenticatedTenantShell(t *testing.T) {
	app := fakes.App(t)
	actor := &ShellActorView{ID: "1"}
	for _, tc := range []struct {
		name      string
		shell     *ShellView
		component string
		want      bool
	}{
		{"tenant", &ShellView{Realm: "tenant", Actor: actor}, "core/workspace/Home", true},
		{"platform", &ShellView{Realm: "platform", Actor: actor}, ErrorComponent, false},
		{"no actor", &ShellView{Realm: "tenant"}, "core/workspace/Home", false},
		{"public branded", nil, ErrorComponent, true},
		{"public unrelated", nil, "cms/public/Page", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := includesHostTenant(app, tc.shell, tc.component)
			if err != nil || got != tc.want {
				t.Fatalf("includesHostTenant = %v, %v; want %v", got, err, tc.want)
			}
		})
	}
}

func TestShowsHostTenantOnlyOnDeclaredPages(t *testing.T) {
	app := fakes.App(t)
	if err := ShowHostTenantOn(app, "fixture/auth/", "fixture/Verify", " "); err != nil {
		t.Fatal(err)
	}
	for component, want := range map[string]bool{
		ErrorComponent: true, "fixture/auth/Login": true, "fixture/Verify": true,
		"fixture/VerifyOther": false, "fixture/authorities": false, "cms/public/Page": false, "": false,
	} {
		got, err := showsHostTenant(app, component)
		if err != nil || got != want {
			t.Fatalf("showsHostTenant(%q) = %v, %v; want %v", component, got, err, want)
		}
	}
}

func TestHostTenantComponentPolicyIsApplicationLocal(t *testing.T) {
	first, second := fakes.App(t), fakes.App(t)
	if err := ShowHostTenantOn(first, "first/auth/"); err != nil {
		t.Fatal(err)
	}
	if err := ShowHostTenantOn(second, "second/auth/"); err != nil {
		t.Fatal(err)
	}
	// A second explicit registration must invalidate the owning container cache.
	if yes, err := showsHostTenant(first, "first/auth/Login"); err != nil || !yes {
		t.Fatal("first registration missing", err)
	}
	if err := ShowHostTenantOn(first, "first/Verify"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		app       foundation.Application
		component string
		want      bool
	}{
		{first, "first/auth/Login", true}, {first, "first/Verify", true}, {first, "second/auth/Login", false},
		{second, "second/auth/Login", true}, {second, "first/auth/Login", false}, {second, "first/Verify", false},
	} {
		got, err := showsHostTenant(tc.app, tc.component)
		if err != nil || got != tc.want {
			t.Fatalf("application policy %s = %v, %v; want %v", tc.component, got, err, tc.want)
		}
	}
	empty := fakes.App(t)
	before := len(empty.Bindings())
	if got, err := showsHostTenant(empty, ErrorComponent); err != nil || !got {
		t.Fatalf("built-in status component = %v, %v", got, err)
	}
	if len(empty.Bindings()) != before {
		t.Fatal("read created application policy")
	}
}

type failingHostPolicyApp struct {
	foundation.Application
	cause error
}

func (app failingHostPolicyApp) Make(any) (any, error) { return nil, app.cause }

func TestHostTenantComponentPolicyFailsClosedForInvalidBindings(t *testing.T) {
	if err := ShowHostTenantOn(nil, "fixture/auth/"); errs.KindOf(err) != errs.Unavailable {
		t.Fatalf("nil registration = %v", err)
	}
	if got, err := showsHostTenant(nil, ErrorComponent); got || errs.KindOf(err) != errs.Unavailable {
		t.Fatalf("nil policy = %v, %v", got, err)
	}
	cause := errors.New("fixture policy resolver failed")
	for _, failure := range []bool{false, true} {
		var app foundation.Application = fakes.App(t)
		app.Instance("core.http.host_tenant_pages", "wrong")
		if failure {
			app = failingHostPolicyApp{Application: app, cause: cause}
		}
		got, err := showsHostTenant(app, ErrorComponent)
		if got || errs.KindOf(err) != errs.Unavailable {
			t.Fatalf("invalid policy = %v, %v", got, err)
		}
		if failure && !errors.Is(err, cause) {
			t.Fatalf("resolver cause lost: %v", err)
		}
		if err := ShowHostTenantOn(app, "fixture/auth/"); errs.KindOf(err) != errs.Unavailable {
			t.Fatalf("invalid state silently replaced: %v", err)
		}
	}
}
