package pipeline_test

import (
	"reflect"
	"testing"

	contracthttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/foundation/configuration"

	"github.com/gorazana/core/http/pipeline"
	"github.com/gorazana/core/module"
)

type named string

func (m named) Signature() string               { return string(m) }
func (m named) Handle(ctx contracthttp.Context) { ctx.Request().Next() }

func installed(c module.Contributions) []string {
	stack := configuration.NewMiddleware(nil)
	pipeline.Install(stack, c)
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
	got := installed(module.Contributions{
		BeforeSession: []contracthttp.Middleware{named("tenancy.domains"), named("other.before_session")},
		AfterSession:  []contracthttp.Middleware{named("access.password_change")},
		Probes:        []string{"/health/live"},
		StaticAssets:  []string{"/build"},
	})
	want := []string{
		"core.correlation",
		"core.max_body_bytes",
		"core.baseline_security_headers",
		"core:protect-api-artifact",
		"tenancy.domains",
		"other.before_session",
		"core.sanitize_session_cookie",
		"goravel:start_session",
		"core.session_unavailable",
		"goravel:verify_csrf_token",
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
	got := installed(module.Contributions{})
	if len(got) != 13 || got[4] != "core.sanitize_session_cookie" || got[8] != "core.request_scope" || got[12] != "core.asset_revalidation" {
		t.Fatalf("pipeline = %v", got)
	}
}
