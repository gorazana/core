package controllers

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	frameworkaccess "github.com/goravel/framework/auth/access"
	contractsaccess "github.com/goravel/framework/contracts/auth/access"
	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"
	framework "github.com/goravel/framework/foundation"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/http/pipeline"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
	"github.com/gorazana/core/ui"
)

func TestHelpUsesTheTargetRouteDecision(t *testing.T) {
	for _, tc := range []struct {
		name                                  string
		rule                                  *pipeline.RouteRule
		noRoute, anonymous, allow, beforeDeny bool
		want                                  bool
		wantBefore, wantPermission            int
	}{
		{name: "content for authenticated actor", noRoute: true, want: true},
		{name: "content hidden from anonymous actor", noRoute: true, anonymous: true},
		{name: "public route for anonymous actor", rule: &pipeline.RouteRule{Public: true}, anonymous: true, want: true},
		{name: "public route for authenticated actor", rule: &pipeline.RouteRule{Public: true}, want: true},
		{name: "public precedes permission", rule: &pipeline.RouteRule{Public: true, Permission: "files.documents.view"}, beforeDeny: true, want: true},
		{name: "permission allowed", rule: &pipeline.RouteRule{Permission: "files.documents.view"}, allow: true, want: true, wantBefore: 1, wantPermission: 1},
		{name: "permission denied", rule: &pipeline.RouteRule{Permission: "files.documents.view"}, wantBefore: 1, wantPermission: 1},
		{name: "anonymous permission denied by Gate", rule: &pipeline.RouteRule{Permission: "files.documents.view"}, anonymous: true, allow: true, wantBefore: 1, wantPermission: 1},
		{name: "Gate Before denial retained", rule: &pipeline.RouteRule{Permission: "files.documents.view"}, allow: true, beforeDeny: true, wantBefore: 1},
		{name: "any authenticated actor", rule: &pipeline.RouteRule{AnyActor: true}, want: true},
		{name: "AnyActor excludes anonymous", rule: &pipeline.RouteRule{AnyActor: true}, anonymous: true},
		{name: "empty rule denies", rule: &pipeline.RouteRule{}},
		{name: "missing rule denies"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newHelpFixture(t)
			item := ui.HelpItem{Key: "files.account", Title: "files.account_title", Body: fstest.MapFS{"en.md": {Data: []byte("Original content")}, "fr.md": {Data: []byte("Contenu original")}}}
			if !tc.noRoute {
				item.Route = "auth.account"
				f.addRoute("files", "auth.account", "files.account.show", "/account", tc.rule)
			}
			ui.Help.Add(module.For(f.app, "files"), item)
			before, permission := 0, 0
			gate := frameworkaccess.NewGate(t.Context())
			gate.Before(func(context.Context, string, map[string]any) contractsaccess.Response {
				before++
				if tc.beforeDeny {
					return frameworkaccess.NewDenyResponse("Additional verification is required.")
				}
				return nil
			})
			gate.Define("files.documents.view", func(ctx context.Context, _ map[string]any) contractsaccess.Response {
				permission++
				if scope.From(ctx).Tenant != 7 {
					t.Fatal("Gate lost the trusted tenant")
				}
				if tc.allow && scope.From(ctx).Actor.ID == 31 {
					return frameworkaccess.NewAllowResponse()
				}
				return frameworkaccess.NewDenyResponse("Permission is required.")
			})
			f.app.Instance(binding.Gate, gate)
			f.finalize(t)
			ctx := scope.WithTenant(t.Context(), 7)
			if !tc.anonymous {
				ctx = scope.WithActor(ctx, scope.Actor{ID: 31, Kind: scope.User})
			}
			items, err := readHelp(f.app, ctx)
			if err != nil || (len(items) == 1) != tc.want || before != tc.wantBefore || permission != tc.wantPermission {
				t.Fatalf("items=%+v error=%v Before=%d permission=%d", items, err, before, permission)
			}
			if tc.want {
				if items[0].Key != item.Key || items[0].Title != item.Title || items[0].Route != item.Route {
					t.Fatalf("content declaration changed: %+v", items[0])
				}
				body, err := fs.ReadFile(items[0].Body, "en.md")
				if err != nil || string(body) != "Original content" {
					t.Fatalf("article content changed: %q, %v", body, err)
				}
			}
		})
	}
}

func TestHelpFailuresRemainTypedAndHidePartialContent(t *testing.T) {
	for _, failure := range []string{"registry", "unfinished", "late write", "route key", "Gate missing", "Gate wrong", "Gate nil", "Gate factory", "Gate panic"} {
		t.Run(failure, func(t *testing.T) {
			f := newHelpFixture(t)
			f.addRoute("files", "files.admin", "files.admin.show", "/admin", &pipeline.RouteRule{Permission: "files.admin.view"})
			ui.Help.Add(module.For(f.app, "files"), ui.HelpItem{Key: "files.open", Title: "Open"}, ui.HelpItem{Key: "files.admin", Route: "files.admin"})
			cause := errors.New("private help dependency detail")
			switch failure {
			case "Gate wrong":
				f.app.Instance(binding.Gate, struct{}{})
			case "Gate nil":
				f.app.Instance(binding.Gate, (*frameworkaccess.Gate)(nil))
			case "Gate factory":
				f.app.Bind(binding.Gate, func(foundation.Application) (any, error) { return nil, cause })
			case "Gate panic":
				gate := frameworkaccess.NewGate(t.Context())
				gate.Before(func(context.Context, string, map[string]any) contractsaccess.Response { panic(cause) })
				gate.Define("files.admin.view", func(context.Context, map[string]any) contractsaccess.Response {
					return frameworkaccess.NewAllowResponse()
				})
				f.app.Instance(binding.Gate, gate)
			case "route key":
				ui.Help.Add(module.For(f.app, "files"), ui.HelpItem{Key: "files.unknown", Route: "files.missing"})
				gate := frameworkaccess.NewGate(t.Context())
				gate.Define("files.admin.view", func(context.Context, map[string]any) contractsaccess.Response {
					return frameworkaccess.NewAllowResponse()
				})
				f.app.Instance(binding.Gate, gate)
			}
			if failure != "unfinished" {
				f.finalize(t)
			}
			if failure == "registry" {
				f.app.Instance("core.modules", "invalid")
				f.app.Fresh("core.modules")
			}
			if failure == "late write" {
				ui.Help.Add(module.For(f.app, "files"), ui.HelpItem{Key: "files.late"})
			}
			items, err := readHelp(f.app, scope.WithActor(t.Context(), scope.Actor{ID: 31, Kind: scope.User}))
			if len(items) != 0 || errs.KindOf(err) != errs.Unavailable {
				t.Fatalf("%s returned partial help: %+v, %v", failure, items, err)
			}
			if _, typed := err.(*errs.Error); !typed {
				t.Fatalf("runtime failure is untyped: %T", err)
			}
			if strings.Contains(err.Error(), cause.Error()) {
				t.Fatal("private dependency text leaked")
			}
			if (failure == "Gate factory" || failure == "Gate panic") && !errors.Is(err, cause) {
				t.Fatalf("dependency cause lost: %v", err)
			}
		})
	}
}

func TestHelpRequestFailureBeforeOrDuringGateStopsTheList(t *testing.T) {
	for _, during := range []bool{false, true} {
		for _, failure := range []string{"store", "wrapped store", "cancellation"} {
			t.Run(fmt.Sprintf("during=%t/%s", during, failure), func(t *testing.T) {
				f := newHelpFixture(t)
				f.addRoute("files", "files.admin", "files.admin.show", "/admin", &pipeline.RouteRule{Permission: "files.admin.view"})
				ui.Help.Add(module.For(f.app, "files"), ui.HelpItem{Key: "files.open"}, ui.HelpItem{Key: "files.admin", Route: "files.admin"})
				ctx, stop := context.WithCancel(scope.WithActor(t.Context(), scope.Actor{ID: 31, Kind: scope.User}))
				defer stop()
				ctx, failures := database.WithRequestFailures(ctx)
				cause := errors.New("private unavailable store")
				unavailable := errs.Wrap(cause, errs.Unavailable, "files.store.unavailable")
				var original error = unavailable
				if failure == "wrapped store" {
					original = fmt.Errorf("private storage wrapper: %w", unavailable)
				}
				fail := func() {
					if failure == "cancellation" {
						stop()
					} else {
						failures.Mark(original)
					}
				}
				calls := 0
				gate := frameworkaccess.NewGate(t.Context())
				gate.Define("files.admin.view", func(context.Context, map[string]any) contractsaccess.Response {
					calls++
					fail()
					return frameworkaccess.NewAllowResponse()
				})
				f.app.Instance(binding.Gate, gate)
				f.finalize(t)
				if !during {
					fail()
				}
				items, err := readHelp(f.app, ctx)
				if len(items) != 0 || err == nil || (calls == 1) != during {
					t.Fatalf("failed request returned help: %+v, %v, Gate calls=%d", items, err, calls)
				}
				if failure == "cancellation" {
					if !errors.Is(err, context.Canceled) || errs.KindOf(err) != errs.Timeout {
						t.Fatalf("cancellation lost: %v", err)
					}
				} else {
					if (failure == "store" && err != unavailable) || !errors.Is(err, cause) || !errors.Is(err, original) {
						t.Fatalf("failure cause changed: %v", err)
					}
					if errs.KindOf(err) != errs.Unavailable || errs.CodeOf(err) != "files.store.unavailable" || strings.Contains(err.Error(), "private") {
						t.Fatalf("failure classification changed or cause leaked: %v", err)
					}
				}
			})
		}
	}
}

type helpEntitlements struct {
	contracts.Entitlements
	disabled string
}

func (e helpEntitlements) ModuleEnabled(_ context.Context, owner string) bool {
	return owner != e.disabled
}

func TestHelpUsesItsApplicationAndCurrentRoutePermission(t *testing.T) {
	previous := framework.App
	foreign := fakes.App(t)
	foreign.Bind(binding.Gate, func(foundation.Application) (any, error) { t.Fatal("process Gate used"); return nil, nil })
	framework.App = foreign
	t.Cleanup(func() { framework.App = previous })
	f := newHelpFixture(t)
	f.addRoute("files", "auth.account", "files.account.show", "/account", &pipeline.RouteRule{Permission: "files.account.view"})
	body := fstest.MapFS{"en.md": {Data: []byte("English")}, "fr.md": {Data: []byte("Français")}}
	ui.Help.Add(module.For(f.app, "files"), ui.HelpItem{Key: "files.account", Title: "Account", Body: body, Route: "auth.account"})
	allowed := true
	gate := frameworkaccess.NewGate(t.Context())
	gate.Define("files.account.view", func(context.Context, map[string]any) contractsaccess.Response {
		if allowed {
			return frameworkaccess.NewAllowResponse()
		}
		return frameworkaccess.NewDenyResponse("Permission is required.")
	})
	f.app.Instance(binding.Gate, gate)
	f.finalize(t)
	ctx := scope.WithActor(t.Context(), scope.Actor{ID: 31, Kind: scope.User})
	items, err := readHelp(f.app, ctx)
	if err != nil || len(items) != 1 {
		t.Fatalf("owning application help=%+v, %v", items, err)
	}
	items[0].Title = "changed output"
	article, err := readHelpArticle(f.app, ctx, "files.account")
	if err != nil || article.Title != "Account" || !reflect.DeepEqual(article.Body, body) {
		t.Fatalf("article changed registered content: %+v, %v", article, err)
	}
	allowed = false
	if item, err := readHelpArticle(f.app, ctx, "files.account"); item.Key != "" || !errs.Is(err, "core.help.not_found") {
		t.Fatalf("revoked route exposed article: %+v, %v", item, err)
	}
	allowed = true
	f.app.Instance(contracts.EntitlementsBinding, helpEntitlements{disabled: "files"})
	if items, err := readHelp(f.app, ctx); err != nil || len(items) != 0 {
		t.Fatalf("disabled owner exposed content: %+v, %v", items, err)
	}
}
