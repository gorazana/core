package pipeline_test

import (
	"testing"

	contracthttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/route"
	"github.com/gorazana/core/http/pipeline"
	"github.com/gorazana/core/kernel/extension"
)

type pointRegistrar struct {
	point extension.Descriptor
	items []any
}

type pointMiddleware struct{ handle func(contracthttp.Context) }

func (*pointMiddleware) Signature() string                 { return "invoices.stage" }
func (m *pointMiddleware) Handle(ctx contracthttp.Context) { m.handle(ctx) }

func (*pointRegistrar) Owner() string { return "invoices" }
func (r *pointRegistrar) Contribute(d extension.Descriptor, items []any) {
	r.point = d
	r.items = append(r.items, items...)
}

func TestRouteRulesPreserveAuthorizationFieldsAndExactIdentity(t *testing.T) {
	t.Parallel()
	r := new(pointRegistrar)
	want := pipeline.RouteRule{Method: "POST", Path: "/invoices/{id}/post", Permission: "invoices.invoice.post"}
	pipeline.RouteRules.Add(r, want)
	if r.point.Name != "core.route_rules" || r.point.Keys != extension.SharedKeys {
		t.Fatalf("descriptor = %#v", r.point)
	}
	if len(r.items) != 1 || r.items[0] != want || r.point.Key(r.items[0]) != "POST /invoices/{id}/post" {
		t.Fatalf("contribution = %#v", r.items)
	}
	if !r.point.SameDefinition(pipeline.RouteRules.Descriptor()) {
		t.Fatal("registration changed the point identity")
	}
}

func TestPipelineCallbacksAreRegisteredWithoutExecuting(t *testing.T) {
	t.Parallel()
	called := false
	routes := new(pointRegistrar)
	pipeline.Routes.Add(routes, func(route.Router) { called = true })
	stages := new(pointRegistrar)
	var middleware contracthttp.Middleware = &pointMiddleware{handle: func(contracthttp.Context) { called = true }}
	pipeline.Middleware.Add(stages, pipeline.Stage{When: pipeline.AfterSession, Handler: middleware, Order: 12})
	if called {
		t.Fatal("point registration executed a callback")
	}
	if routes.point.Keys != extension.Unkeyed || stages.point.Keys != extension.Unkeyed {
		t.Fatal("callbacks need ordered unkeyed contributions")
	}
	got := stages.items[0].(pipeline.Stage)
	if got.When != pipeline.AfterSession || got.Order != 12 || got.Handler == nil {
		t.Fatalf("stage = %#v", got)
	}
}

func TestPipelineRejectsInvalidStaticInputs(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		point extension.Descriptor
		item  any
	}{
		{"nil route", pipeline.Routes.Descriptor(), (func(route.Router))(nil)},
		{"unknown stage", pipeline.Middleware.Descriptor(), pipeline.Stage{When: 255, Handler: &pointMiddleware{}}},
		{"missing middleware", pipeline.Middleware.Descriptor(), pipeline.Stage{When: pipeline.BeforeSession}},
		{"typed nil middleware", pipeline.Middleware.Descriptor(), pipeline.Stage{When: pipeline.BeforeSession, Handler: (*pointMiddleware)(nil)}},
		{"zero body limit", pipeline.BodyLimits.Descriptor(), pipeline.BodyLimit{Route: "POST /invoices", Bytes: 0}},
		{"invalid body pattern", pipeline.BodyLimits.Descriptor(), pipeline.BodyLimit{Route: "POST [", Bytes: 42}},
		{"oversized body limit", pipeline.BodyLimits.Descriptor(), pipeline.BodyLimit{Route: "POST /invoices", Bytes: 33 << 20}},
		{"unknown path kind", pipeline.Paths.Descriptor(), pipeline.Path{Pattern: "/invoices", Kind: 255}},
		{"unclean path", pipeline.Paths.Descriptor(), pipeline.Path{Pattern: "/invoices/../other", Kind: pipeline.Static}},
		{"short signed path", pipeline.Paths.Descriptor(), pipeline.Path{Pattern: "/x", Kind: pipeline.Signed}},
		{"root probe", pipeline.Paths.Descriptor(), pipeline.Path{Pattern: "/", Kind: pipeline.Probe}},
		{"public actor rule", pipeline.RouteRules.Descriptor(), pipeline.RouteRule{Method: "POST", Path: "/invoices", Public: true, AnyActor: true}},
		{"permission actor rule", pipeline.RouteRules.Descriptor(), pipeline.RouteRule{Method: "POST", Path: "/invoices", Permission: "invoices.item.post", AnyActor: true}},
		{"unknown rule method", pipeline.RouteRules.Descriptor(), pipeline.RouteRule{Method: "SEND", Path: "/invoices"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.point.Validate == nil || tt.point.Validate("invoices", tt.item) == nil {
				t.Fatalf("invalid declaration was accepted: %#v", tt.item)
			}
		})
	}
}
