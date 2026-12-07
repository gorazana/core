package pipeline_test

import (
	"reflect"
	"testing"

	contracthttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/foundation/configuration"

	"github.com/gorazana/core/http/pipeline"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
)

type named string

func (m named) Signature() string               { return string(m) }
func (m named) Handle(ctx contracthttp.Context) { ctx.Request().Next() }

func installed(t *testing.T, stages []pipeline.Stage, paths []pipeline.Path) []string {
	t.Helper()
	app := fakes.App(t)
	r := module.NewRegistry()
	module.Bind(app, r)
	r.Providers(app.MakeConfig())
	reg := module.For(app, "core")
	pipeline.Middleware.Add(reg, stages...)
	pipeline.Paths.Add(reg, paths...)
	stack := configuration.NewMiddleware(nil)
	if err := pipeline.Install(app, stack); err != nil {
		t.Fatal(err)
	}
	var signatures []string
	for _, m := range stack.GetGlobalMiddleware() {
		signatures = append(signatures, m.Signature())
	}
	return signatures
}

// The global pipeline order is fixed: correlation first so every response,
// even a refused one, has an ID; the body cap, baseline headers and the API
// artifact guard before anything stateful; module pre-session middleware
// (tenancy) before identity, so even an authentication failure runs inside the
// resolved tenant and keeps its operation lock; the cookie sanitizer, session
// (with the unreadable-store check right after the session) and CSRF in
// that order; Inertia, module enablement and the support read-only
// guard after them; module after-session middleware (Access's forced password
// change) once the identity can be resolved; asset revalidation last.
func TestInstallOrder(t *testing.T) {
	got := installed(t, []pipeline.Stage{
		{When: pipeline.BeforeSession, Handler: named("tenancy.domains")},
		{When: pipeline.BeforeSession, Handler: named("other.before_session")},
		{When: pipeline.AfterSession, Handler: named("access.password_change")},
	}, []pipeline.Path{{Kind: pipeline.Probe, Pattern: "/health/live"}, {Kind: pipeline.Static, Pattern: "/build"}})
	want := []string{
		"core.correlation",
		"core.max_body_bytes",
		"core.baseline_security_headers",
		"core:protect-api-artifact",
		"tenancy.domains",
		"other.before_session",
		"core.tenant",
		"core.sanitize_session_cookie",
		"goravel:start_session",
		"core.session_unavailable",
		"goravel:verify_csrf_token",
		"core.identity",
		"core.unit",
		"core.request_scope",
		"goravel-inertia:handle_inertia_requests",
		"core.module_routes",
		"core.support_read_only",
		"access.password_change",
		"core.asset_revalidation",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("pipeline order\n got %v\nwant %v", got, want)
	}
}

// Without module pre-session middleware the core order is unchanged.
func TestInstallOrderWithoutModuleMiddleware(t *testing.T) {
	got := installed(t, nil, nil)
	if len(got) != 16 || got[4] != "core.tenant" || got[5] != "core.sanitize_session_cookie" || got[9] != "core.identity" || got[10] != "core.unit" || got[11] != "core.request_scope" || got[15] != "core.asset_revalidation" {
		t.Fatalf("pipeline = %v", got)
	}
}

func TestInstallOrdersStagesStablyWithinTheirBoundaries(t *testing.T) {
	got := installed(t, []pipeline.Stage{
		{When: pipeline.BeforeSession, Handler: named("before.last"), Order: 10},
		{When: pipeline.AfterSession, Handler: named("after.first"), Order: -20},
		{When: pipeline.BeforeSession, Handler: named("before.first"), Order: -10},
		{When: pipeline.BeforeSession, Handler: named("before.same"), Order: -10},
	}, nil)
	if got[4] != "before.first" || got[5] != "before.same" || got[6] != "before.last" || got[7] != "core.tenant" || got[len(got)-2] != "after.first" {
		t.Fatalf("ordered pipeline = %v", got)
	}
}

func TestInstallRejectsInvalidContributionsBeforeChangingTheStack(t *testing.T) {
	app := fakes.App(t)
	r := module.NewRegistry()
	module.Bind(app, r)
	r.Providers(app.MakeConfig())
	pipeline.Paths.Add(module.For(app, "core"), pipeline.Path{Pattern: "/", Kind: pipeline.Signed})
	stack := configuration.NewMiddleware(nil)
	if err := pipeline.Install(app, stack); !errs.Is(err, "core.http.invalid_path") {
		t.Fatalf("invalid signed prefix error = %v", err)
	}
	if len(stack.GetGlobalMiddleware()) != 0 {
		t.Fatal("invalid boot partially installed the pipeline")
	}
	if err := pipeline.Install(nil, stack); err == nil {
		t.Fatal("nil application accepted")
	}
}
