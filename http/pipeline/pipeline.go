// Package pipeline installs the application-wide HTTP middleware pipeline.
// The middleware implementations stay in core/http; this package holds only
// their order.
package pipeline

import (
	"github.com/goravel/framework/contracts/foundation/configuration"
	contracthttp "github.com/goravel/framework/contracts/http"
	httpmiddleware "github.com/goravel/framework/http/middleware"
	sessionmiddleware "github.com/goravel/framework/session/middleware"
	inertiamiddleware "github.com/goravel/inertia/middleware"

	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/module"
)

// Install appends the global pipeline to stack. Resolve the tenant and hold
// its operation lock before any session, CSRF or access handler can read
// identity. Session initialization still precedes CSRF validation for browser
// and API forms.
func Install(stack configuration.Middleware, c module.Contributions) {
	stack.Append(corehttp.Correlation(), corehttp.MaxBodyBytes(c.BodyLimits), corehttp.BaselineSecurityHeaders(), corehttp.ProtectAPIArtifact())
	// Public static reads and health probes skip every stateful step below;
	// nothing else does.
	stateful := func(middleware ...contracthttp.Middleware) {
		for _, m := range middleware {
			stack.Append(corehttp.UnlessProbe(c.Probes, corehttp.UnlessStaticAsset(c.StaticAssets, m)))
		}
	}
	// Module pre-session middleware (tenancy Domains) in descriptor order.
	stateful(c.BeforeSession...)
	// Anonymous reads of unmatched paths (public content, not found) start
	// no session and need no CSRF token (SEC-005).
	stateful(
		corehttp.UnlessAnonymousRead(corehttp.SanitizeSessionCookie()),
		corehttp.UnlessAnonymousRead(sessionmiddleware.StartSession()),
		// An unreadable session store answers 503 and keeps the session
		// (PERF-F2), before CSRF could refuse its regenerated token.
		corehttp.UnlessAnonymousRead(corehttp.SessionUnavailable()),
		corehttp.UnlessAnonymousRead(corehttp.BearerCSRF(corehttp.UnlessSignedEndpoint(c.SignedEndpoints, corehttp.ExpiredFormNotice(httpmiddleware.VerifyCsrfToken())))),
		// Bridge the new kernel scope while retaining legacy request values.
		corehttp.RequestScope(),
		inertiamiddleware.Inertia(),
		// A disabled module's routes answer 404 (after tenancy, session and Inertia).
		corehttp.ModuleRoutes(),
		// A read-only support session changes nothing (M-SUPPORT).
		corehttp.SupportReadOnly(),
	)
	// Module middleware that needs the signed-in identity (Access's forced
	// password change), in descriptor order.
	stateful(c.AfterSession...)
	// Static styles and scripts revalidate so pages never run stale assets.
	stack.Append(corehttp.AssetRevalidation())
}
