package http

import (
	"fmt"
	nethttp "net/http"
	"path"
	"strconv"
	"strings"

	contractshttp "github.com/goravel/framework/contracts/http"

	"github.com/gorazana/core/facades"
)

// CoreStaticAssets maps core's public URL prefixes to their default directories.
// BrandIconFS combines /brand/icons with the installed modules' owned art.
// Nothing under these prefixes is protected.
var CoreStaticAssets = map[string]string{
	"/public":         "public",
	"/build":          "public/build",
	"/brand/icons":    "core/resources/brand/icons",
	"/brand/identity": "core/resources/brand/identity",
}

// IsStaticAssetRequest reports whether a request is a plain GET or HEAD for a
// clean path under one of prefixes. Paths with dot segments, doubled slashes
// or a bare prefix fall through to the full pipeline.
func IsStaticAssetRequest(method, requestPath string, prefixes []string) bool {
	if method != nethttp.MethodGet && method != nethttp.MethodHead {
		return false
	}
	if requestPath == "" || path.Clean(requestPath) != requestPath || strings.Contains(requestPath, "\\") {
		return false
	}
	for _, prefix := range prefixes {
		if strings.HasPrefix(requestPath, prefix+"/") && len(requestPath) > len(prefix)+1 {
			return true
		}
	}
	return false
}

// IsSignedEndpointRequest reports whether a request is a POST to exactly
// one clean path segment below one of prefixes ("/data/hooks/<key>").
// Deeper paths, the bare prefix, dot segments and other methods do not match.
func IsSignedEndpointRequest(method, requestPath string, prefixes []string) bool {
	if method != nethttp.MethodPost || requestPath == "" || path.Clean(requestPath) != requestPath || strings.Contains(requestPath, "\\") {
		return false
	}
	for _, prefix := range prefixes {
		rest, ok := strings.CutPrefix(requestPath, prefix+"/")
		if ok && prefix != "" && rest != "" && !strings.Contains(rest, "/") && rest != "." && rest != ".." {
			return true
		}
	}
	return false
}

// UnlessSignedEndpoint runs inner (the CSRF check) for every request except
// signed machine endpoints (IsSignedEndpointRequest), whose handlers verify
// a request signature instead. The wrapper keeps inner's signature.
func UnlessSignedEndpoint(prefixes []string, inner contractshttp.Middleware) contractshttp.Middleware {
	for _, prefix := range prefixes {
		if !strings.HasPrefix(prefix, "/") || strings.HasSuffix(prefix, "/") || path.Clean(prefix) != prefix || len(prefix) < 3 {
			panic(fmt.Sprintf("invalid signed endpoint prefix %q", prefix))
		}
	}
	return &unlessSignedEndpoint{prefixes: append([]string(nil), prefixes...), inner: inner, cookie: func() string { return facades.Config().GetString("session.cookie") }}
}

type unlessSignedEndpoint struct {
	prefixes []string
	inner    contractshttp.Middleware
	cookie   func() string
}

func (m *unlessSignedEndpoint) Signature() string { return m.inner.Signature() }
func (m *unlessSignedEndpoint) Handle(ctx contractshttp.Context) {
	request := ctx.Request()
	requestPath := request.Origin().URL.Path
	if IsSignedEndpointRequest(request.Method(), requestPath, m.prefixes) &&
		(!strings.HasPrefix(requestPath, "/api/") || !incomingSessionCookie(ctx, m.cookie())) {
		request.Next()
		return
	}
	m.inner.Handle(ctx)
}

// UnlessStaticAsset runs inner for every request except public static asset
// reads. Tenancy resolution, its operation lock, session start/save, CSRF and
// Inertia sharing are unnecessary there and would write a session per asset.
// The wrapper keeps inner's signature.
func UnlessStaticAsset(prefixes []string, inner contractshttp.Middleware) contractshttp.Middleware {
	return &unlessStaticAsset{prefixes: append([]string(nil), prefixes...), inner: inner}
}

type unlessStaticAsset struct {
	prefixes []string
	inner    contractshttp.Middleware
}

func (m *unlessStaticAsset) Signature() string { return m.inner.Signature() }
func (m *unlessStaticAsset) Handle(ctx contractshttp.Context) {
	request := ctx.Request()
	if IsStaticAssetRequest(request.Method(), request.Origin().URL.Path, m.prefixes) {
		request.Next()
		return
	}
	m.inner.Handle(ctx)
}

// RequestTimeoutSeconds parses HTTP_REQUEST_TIMEOUT for the Gin driver, which
// reads http.request_timeout once at boot (gin@v1.18.0 route.go:61). It
// accepts 1–300 seconds; anything else is 30, because the driver casts an
// invalid value to 0 and would abort every request.
func RequestTimeoutSeconds(value any) int {
	seconds, err := strconv.Atoi(strings.TrimSpace(fmt.Sprint(value)))
	if err != nil || seconds < 1 || seconds > 300 {
		return 30
	}
	return seconds
}

// IsAnonymousFallbackRead reports whether a request is a GET or HEAD that
// matched no route (public content or not found), or the named public root,
// and carries no session cookie. Such reads need no session: starting one would
// write a session per anonymous visitor and make public pages uncacheable
// (SEC-005).
func IsAnonymousFallbackRead(method, originPath string, hasSessionCookie bool) bool {
	return (method == nethttp.MethodGet || method == nethttp.MethodHead) && (originPath == "" || originPath == "/") && !hasSessionCookie
}

// UnlessAnonymousRead runs inner for every request except anonymous
// fallback reads (IsAnonymousFallbackRead). Wrap session start and the CSRF
// check with it; handlers on those reads see no session. The wrapper keeps
// inner's signature.
func UnlessAnonymousRead(inner contractshttp.Middleware) contractshttp.Middleware {
	return &unlessAnonymousRead{inner: inner}
}

type unlessAnonymousRead struct{ inner contractshttp.Middleware }

func (m *unlessAnonymousRead) Signature() string { return m.inner.Signature() }
func (m *unlessAnonymousRead) Handle(ctx contractshttp.Context) {
	if anonymousFallbackRead(ctx) {
		ctx.Request().Next()
		return
	}
	m.inner.Handle(ctx)
}

func anonymousFallbackRead(ctx contractshttp.Context) bool {
	request := ctx.Request()
	_, err := request.Origin().Cookie(facades.Config().GetString("session.cookie"))
	return IsAnonymousFallbackRead(request.Method(), request.OriginPath(), err == nil)
}

// IsProbeRequest reports whether a request is a GET for exactly one of
// paths (health probes such as "/health/live"). Nothing else matches: no
// prefix, trailing slash, query-less variant or other method.
func IsProbeRequest(method, requestPath string, paths []string) bool {
	if method != nethttp.MethodGet {
		return false
	}
	for _, p := range paths {
		if requestPath == p {
			return true
		}
	}
	return false
}

// UnlessProbe runs inner for every request except probe reads
// (IsProbeRequest). Probes must answer on every host, unknown ones
// included, without tenant resolution, its lock, a session or CSRF; their
// handlers read no identity and return no protected content. The wrapper
// keeps inner's signature.
func UnlessProbe(paths []string, inner contractshttp.Middleware) contractshttp.Middleware {
	for _, p := range paths {
		if !strings.HasPrefix(p, "/") || strings.HasSuffix(p, "/") || path.Clean(p) != p || len(p) < 3 {
			panic(fmt.Sprintf("invalid probe path %q", p))
		}
	}
	return &unlessProbe{paths: append([]string(nil), paths...), inner: inner}
}

type unlessProbe struct {
	paths []string
	inner contractshttp.Middleware
}

func (m *unlessProbe) Signature() string { return m.inner.Signature() }
func (m *unlessProbe) Handle(ctx contractshttp.Context) {
	request := ctx.Request()
	if IsProbeRequest(request.Method(), request.Origin().URL.Path, m.paths) {
		request.Next()
		return
	}
	m.inner.Handle(ctx)
}
