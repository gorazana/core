package http

import (
	"bytes"
	"crypto/subtle"
	"fmt"
	"io"
	nethttp "net/http"
	"net/url"
	"os"
	"path"
	"strings"

	kernelscope "github.com/gorazana/core/kernel/scope"
	coresession "github.com/gorazana/core/session"

	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/gorazana/core/facades"
)

const productionCSP = "default-src 'self'; base-uri 'self'; object-src 'none'; frame-ancestors 'none'; form-action 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; font-src 'self'"

func contentSecurityPolicy() string {
	config := facades.Config()
	if config != nil && config.GetBool("app.debug") {
		hotFile := config.GetString("inertia.vite.hot_file", "public/hot")
		if data, err := os.ReadFile(hotFile); err == nil {
			if origin := strings.TrimSpace(string(data)); origin != "" {
				origin = strings.TrimRight(origin, "/")
				wsOrigin := strings.Replace(origin, "http", "ws", 1)
				return fmt.Sprintf("default-src 'self'; base-uri 'self'; object-src 'none'; frame-ancestors 'none'; form-action 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline' %s; script-src 'self' 'unsafe-inline' %s; connect-src 'self' %s %s; font-src 'self'", origin, origin, origin, wsOrigin)
			}
		}
	}
	return productionCSP
}

type securityHeaders struct{}

// SecurityHeaders marks personalized pages private and restricts the page to
// same-origin resources. Pages therefore use external scripts and stylesheets
// only: no inline script or style attributes.
func SecurityHeaders() contractshttp.Middleware { return &securityHeaders{} }

func (*securityHeaders) Signature() string { return "core.security_headers" }

func (*securityHeaders) Handle(ctx contractshttp.Context) {
	ctx.Response().Header("Cache-Control", "no-store, private").Header("Pragma", "no-cache")
	baselineHeaders(ctx)
	ctx.Request().Next()
}

// BaselineSecurityHeaders runs globally, so every response, including the
// public welcome page, the 404 fallback and static files, carries the CSP,
// framing, sniffing and referrer protections. Caching stays per route.
func BaselineSecurityHeaders() contractshttp.Middleware { return &baselineSecurityHeaders{} }

type baselineSecurityHeaders struct{}

func (*baselineSecurityHeaders) Signature() string { return "core.baseline_security_headers" }
func (*baselineSecurityHeaders) Handle(ctx contractshttp.Context) {
	baselineHeaders(ctx)
	ctx.Request().Next()
}

func baselineHeaders(ctx contractshttp.Context) {
	ctx.Response().Header("X-Content-Type-Options", "nosniff").Header("X-Frame-Options", "DENY").Header("Referrer-Policy", "same-origin")
	ctx.Response().Header("Content-Security-Policy", contentSecurityPolicy())
	// Behind a TLS-terminating proxy the process sees plain HTTP, so a secure
	// deployment (session.secure, on by default in production) also sends
	// HSTS (SEC-016). Every host, tenant subdomains included, must serve HTTPS.
	if ctx.Request().Origin().TLS != nil || facades.Config().GetBool("session.secure") {
		ctx.Response().Header("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
	}
}

// AssetRevalidation assigns immutable caching to fingerprinted Vite assets.
func AssetRevalidation() contractshttp.Middleware { return &assetRevalidation{} }

type assetRevalidation struct{}

func (*assetRevalidation) Signature() string { return "core.asset_revalidation" }

func (*assetRevalidation) Handle(ctx contractshttp.Context) {
	path := ctx.Request().Path()
	if strings.HasPrefix(path, "/build/assets/") {
		ctx.Response().Header("Cache-Control", "public, max-age=31536000, immutable")
		ctx.Request().Next()
		return
	}
	ctx.Request().Next()
}

// SanitizeSessionCookie prevents the native length-only validation from
// admitting path characters. Duplicate IDs are ambiguous and discarded too.
func SanitizeSessionCookie() contractshttp.Middleware { return &sanitizeSessionCookie{} }

type sanitizeSessionCookie struct{}

func (*sanitizeSessionCookie) Signature() string { return "core.sanitize_session_cookie" }
func (*sanitizeSessionCookie) Handle(ctx contractshttp.Context) {
	name := facades.Config().GetString("session.cookie")
	ctx.WithValue(sessionCookiePresenceKey{}, rawSessionCookiePresent(ctx.Request().Origin(), name))
	sanitizeSessionHeader(ctx.Request().Origin(), name)
	ctx.Request().Next()
}
func sanitizeSessionHeader(request *nethttp.Request, name string) {
	cookies := request.Cookies()
	count := 0
	valid := true
	for _, cookie := range cookies {
		if cookie.Name == name {
			count++
			valid = valid && coresession.ValidID(cookie.Value)
		}
	}
	if count <= 1 && valid {
		return
	}
	request.Header.Del("Cookie")
	for _, cookie := range cookies {
		if cookie.Name != name {
			request.AddCookie(cookie)
		}
	}
}

// MaxBodyBytes applies a real wire-body bound before parsers, sessions and DB
// lookups. Module-owned exceptions are method + path.Match patterns, not globals.
func MaxBodyBytes(rules map[string]int64) contractshttp.Middleware {
	copyRules := make(map[string]int64, len(rules))
	for pattern, limit := range rules {
		if _, err := path.Match(pattern, ""); err != nil || limit <= 0 || limit > 32<<20 {
			panic("invalid request body limit")
		}
		copyRules[pattern] = limit
	}
	return &maxBodyBytes{rules: copyRules}
}

type maxBodyBytes struct{ rules map[string]int64 }

func (*maxBodyBytes) Signature() string { return "core.max_body_bytes" }
func (m *maxBodyBytes) Handle(ctx contractshttp.Context) {
	request := ctx.Request().Origin()
	limit := int64(64 << 10)
	for pattern, size := range m.rules {
		if matched, _ := path.Match(pattern, request.Method+" "+request.URL.Path); matched && size > limit {
			limit = size
		}
	}
	if err := boundRequestBody(nil, request, limit); err != nil {
		ctx.Request().Abort(nethttp.StatusRequestEntityTooLarge)
		return
	}
	ctx.Request().Next()
}
func boundRequestBody(response nethttp.ResponseWriter, request *nethttp.Request, limit int64) error {
	if request.Body == nil {
		return nil
	}
	original := request.Body
	defer original.Close()
	if request.ContentLength > limit {
		return &nethttp.MaxBytesError{Limit: limit}
	}
	// Eager bounded reading ensures chunked/unknown-length overflow is rejected
	// before framework parsers (which may discard read errors) can mutate state.
	data, err := io.ReadAll(nethttp.MaxBytesReader(response, original, limit))
	if err != nil {
		return err
	}
	request.Body = io.NopCloser(bytes.NewReader(data))
	return nil
}

// ExpiredFormNotice wraps the framework CSRF middleware, which stays the
// enforcer and keeps its signature. On a token mismatch it answers 419 with a
// body instead of an empty response: JSON clients get a message and browsers
// a plain page linking back to the same-origin form they came from.
func ExpiredFormNotice(inner contractshttp.Middleware) contractshttp.Middleware {
	return &expiredFormNotice{inner: inner}
}

type expiredFormNotice struct{ inner contractshttp.Middleware }

func (m *expiredFormNotice) Signature() string { return m.inner.Signature() }
func (m *expiredFormNotice) Handle(ctx contractshttp.Context) {
	request := ctx.Request()
	switch request.Method() {
	case contractshttp.MethodGet, contractshttp.MethodHead, contractshttp.MethodOptions:
		m.inner.Handle(ctx)
		return
	}
	if csrfMatches(ctx) {
		m.inner.Handle(ctx)
		return
	}
	var response contractshttp.Response
	back := backPath(ctx)
	// An in-app visit: back to the page with a notice (MAINT-013). The
	// request itself was refused; nothing it carried is applied.
	if BackWithNotice(ctx, ToneWarning, Text(ctx, "core.session_expired_body", nil)) {
		return
	}
	if WantsJSON(ctx) {
		response = ctx.Response().Json(contractshttp.StatusTokenMismatch, contractshttp.Json{"message": Text(ctx, "core.session_expired_body", nil), "reference_id": kernelscope.From(ctx).Correlation, "reason": "session_expired"})
	} else {
		// The core error page, in the shell or the public frame, with a way
		// back to the page the form came from (UX-W1-01).
		ctx.Response().Header("Cache-Control", "no-store, private")
		response = Page(ctx, ErrorComponent, map[string]any{"code": contractshttp.StatusTokenMismatch, "detail": Text(ctx, "core.session_expired_body", nil), "back": back, "reference_id": kernelscope.From(ctx).Correlation, "retry": back},
			errorFrame(ctx, contractshttp.StatusTokenMismatch), PageOptions{Status: contractshttp.StatusTokenMismatch})
	}
	if err := response.Render(); err != nil {
		request.Abort(contractshttp.StatusInternalServerError)
		return
	}
	// Abort without a code defaults to 400 in the Gin driver; keep 419.
	request.Abort(contractshttp.StatusTokenMismatch)
}

// csrfMatches mirrors the framework rule (http/middleware/verify_csrf_token.go
// isTokenMatch): header X-CSRF-TOKEN, else form field _token, compared in
// constant time with the session token. The framework middleware still decides.
func csrfMatches(ctx contractshttp.Context) bool {
	request := ctx.Request()
	if !request.HasSession() {
		return false
	}
	token := request.Header("X-CSRF-TOKEN")
	if token == "" {
		token = request.Input("_token")
	}
	session := request.Session().Token()
	return token != "" && subtle.ConstantTimeCompare([]byte(token), []byte(session)) == 1
}

// backPath is the same-origin page a request came from, or "/".
func backPath(ctx contractshttp.Context) string {
	request := ctx.Request()
	if referer, err := url.Parse(request.Header("Referer")); err == nil && referer.Host == request.Origin().Host {
		return LocalPath(referer.RequestURI(), "/")
	}
	return "/"
}

// BackWithNotice refuses an in-app (Inertia) visit by sending the browser back
// to the same-origin page it came from with a flashed notice, and reports
// whether it did. Inertia shows any other refusal (a 419, 429 or 503 body) in
// its error dialog, which the strict CSP blocks, so the person would see
// nothing. Other requests are left to the caller.
func BackWithNotice(ctx contractshttp.Context, tone, message string) bool {
	request := ctx.Request()
	if request.Header("X-Inertia") != "true" {
		return false
	}
	FlashNotice(ctx, tone, message)
	ctx.Response().Header("Cache-Control", "no-store, private")
	if err := ctx.Response().Redirect(contractshttp.StatusSeeOther, backPath(ctx)).Render(); err != nil {
		request.Abort(contractshttp.StatusInternalServerError)
		return true
	}
	request.Abort(contractshttp.StatusSeeOther)
	return true
}
