// Package pipeline installs the application-wide HTTP middleware pipeline.
// The middleware implementations stay in core/http; this package holds only
// their order.
package pipeline

import (
	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/contracts/foundation/configuration"
	contracthttp "github.com/goravel/framework/contracts/http"
	httpmiddleware "github.com/goravel/framework/http/middleware"
	sessionmiddleware "github.com/goravel/framework/session/middleware"
	inertiamiddleware "github.com/goravel/inertia/middleware"
	"regexp"
	"sort"
	"strings"

	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/module"
)

// Install appends the global pipeline to stack. core.tenant resolves the
// tenant and holds its operation lock before any session, CSRF or access
// handler can read identity. Session initialization still precedes CSRF validation for browser
// and API forms.
func Install(app foundation.Application, stack configuration.Middleware) error {
	r, err := module.Of(app)
	if err != nil {
		return err
	}
	if err := r.Err(); err != nil {
		return err
	}
	limits := map[string]int64{}
	for _, limit := range BodyLimits.All(r) {
		limits[limit.Route] = limit.Bytes
	}
	var probes, static, signed []string
	for _, endpoint := range Paths.All(r) {
		switch endpoint.Kind {
		case Probe:
			probes = append(probes, endpoint.Pattern)
		case Static:
			static = append(static, endpoint.Pattern)
		case Signed:
			signed = append(signed, endpoint.Pattern)
		}
	}
	stages := Middleware.All(r)
	sort.SliceStable(stages, func(i, j int) bool { return stages[i].Order < stages[j].Order })
	var before, after []contracthttp.Middleware
	for _, stage := range stages {
		if stage.When == BeforeSession {
			before = append(before, stage.Handler)
		} else {
			after = append(after, stage.Handler)
		}
	}
	stack.Append(corehttp.Correlation(), corehttp.MaxBodyBytes(limits), corehttp.BaselineSecurityHeaders(), corehttp.ProtectAPIArtifact())
	// Public static reads and health probes skip every stateful step below;
	// nothing else does.
	stateful := func(middleware ...contracthttp.Middleware) {
		for _, m := range middleware {
			stack.Append(corehttp.UnlessProbe(probes, corehttp.UnlessStaticAsset(static, m)))
		}
	}
	// Module pre-session middleware in descriptor order, then core.tenant:
	// the tenant of the request is entered (its operation lock held) before
	// any session, CSRF or access handler runs (ADR-23 R40).
	stateful(before...)
	stateful(corehttp.Tenant(app))
	// Anonymous reads of unmatched paths (public content, not found) start
	// no session and need no CSRF token (SEC-005).
	stateful(
		corehttp.UnlessAnonymousRead(corehttp.SanitizeSessionCookie()),
		corehttp.UnlessAnonymousRead(sessionmiddleware.StartSession()),
		// An unreadable session store answers 503 and keeps the session
		// (PERF-F2), before CSRF could refuse its regenerated token.
		corehttp.UnlessAnonymousRead(corehttp.SessionUnavailable()),
		corehttp.UnlessAnonymousRead(corehttp.BearerCSRF(app, corehttp.UnlessSignedEndpoint(signed, corehttp.ExpiredFormNotice(httpmiddleware.VerifyCsrfToken())), rulesFor(app))),
		// core.identity: the actor of security.identity (System in open
		// mode); core.unit: the working unit of units.directory; then the
		// request locale and time zone.
		corehttp.Identity(app),
		corehttp.Unit(app),
		corehttp.RequestScope(),
		inertiamiddleware.Inertia(),
		// A disabled module's routes answer 404 (after tenancy, session and Inertia).
		corehttp.ModuleRoutes(app),
		// A read-only support session changes nothing (M-SUPPORT).
		corehttp.SupportReadOnly(),
	)
	// Module middleware that needs the signed-in identity (Access's forced
	// password change), in descriptor order.
	stateful(after...)
	// Static styles and scripts revalidate so pages never run stale assets.
	stack.Append(corehttp.AssetRevalidation())
	return nil
}

var ginParameter = regexp.MustCompile(`:([A-Za-z0-9_]+)`)

func rulesFor(app foundation.Application) func(string, string) (bool, string, bool, bool, error) {
	return func(method, pattern string) (bool, string, bool, bool, error) {
		r, err := module.Of(app)
		if err != nil {
			return false, "", false, false, err
		}
		if _, err := r.NamedRoutes(); err != nil {
			return false, "", false, false, err
		}
		pattern = ginParameter.ReplaceAllString(pattern, "{$1}")
		method = strings.ToUpper(method)
		rule, found := RouteRules.Get(r, method+" "+pattern)
		if !found && method == "HEAD" {
			rule, found = RouteRules.Get(r, "GET "+pattern)
		}
		return rule.Public, rule.Permission, rule.AnyActor, found, nil
	}
}
