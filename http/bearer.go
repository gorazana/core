package http

import (
	"context"
	"errors"
	"github.com/goravel/framework/contracts/foundation"
	contractshttp "github.com/goravel/framework/contracts/http"
	corecontracts "github.com/gorazana/core/contracts"
	"github.com/gorazana/core/facades"
	"github.com/gorazana/core/kernel/errs"
	"net"
	nethttp "net/http"
	"path"
	"strconv"
	"strings"
)

// BearerEligible selects only clean API paths with a single bearer credential
// and no incoming session cookie. Cookie requests always use session CSRF.
func BearerEligible(requestPath, authorization string, sessionCookie bool) bool {
	if sessionCookie || !strings.HasPrefix(requestPath, "/api/") || path.Clean(requestPath) != requestPath || strings.Contains(requestPath, "\\") {
		return false
	}
	parts := strings.Fields(authorization)
	return len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") && parts[1] != ""
}

type bearerKey struct{}
type sessionCookiePresenceKey struct{}

// Remember the wire-level cookie boundary before sanitization discards invalid
// or duplicate IDs. A malformed cookie must never opt a request into bearer
// authentication or out of session CSRF.
func rawSessionCookiePresent(request *nethttp.Request, name string) bool {
	for _, header := range request.Header.Values("Cookie") {
		for _, part := range strings.Split(header, ";") {
			key, _, _ := strings.Cut(strings.TrimSpace(part), "=")
			if strings.TrimSpace(key) == name {
				return true
			}
		}
	}
	return false
}

func incomingSessionCookie(ctx contractshttp.Context, name string) bool {
	if present, recorded := ctx.Value(sessionCookiePresenceKey{}).(bool); recorded {
		return present
	}
	return rawSessionCookiePresent(ctx.Request().Origin(), name)
}

// BearerCSRF preserves the session middleware position. Authentication happens
// here, after StartSession and before a possible exemption from CSRF.
func BearerCSRF(app foundation.Application, inner contractshttp.Middleware, rule func(method, pattern string) (public bool, permission string, anyActor bool, found bool, err error)) contractshttp.Middleware {
	return &bearerCSRF{inner: inner, cookie: func() (cookie string, err error) {
		defer func() {
			if recover() != nil {
				cookie, err = "", registryUnavailable(nil)
			}
		}()
		if nilRuntimeValue(app) {
			return "", registryUnavailable(nil)
		}
		config := app.MakeConfig()
		if nilRuntimeValue(config) {
			return "", registryUnavailable(nil)
		}
		return config.GetString("session.cookie"), nil
	}, credentials: func() (corecontracts.APICredentials, error) { return credentialsFor(app) }, rule: rule}
}

type bearerCSRF struct {
	inner       contractshttp.Middleware
	cookie      func() (string, error)
	credentials func() (corecontracts.APICredentials, error)
	rule        func(method, pattern string) (public bool, permission string, anyActor bool, found bool, err error)
}

func (m *bearerCSRF) Signature() string { return m.inner.Signature() }
func (m *bearerCSRF) Handle(ctx contractshttp.Context) {
	request := ctx.Request().Origin()
	cookie, err := m.cookie()
	if err != nil {
		refuseBearer(ctx, contractshttp.StatusServiceUnavailable)
		return
	}
	if !BearerEligible(request.URL.Path, request.Header.Get("Authorization"), incomingSessionCookie(ctx, cookie)) {
		m.inner.Handle(ctx)
		return
	}
	service, err := m.credentials()
	if err != nil {
		refuseBearer(ctx, contractshttp.StatusUnauthorized)
		return
	}
	ip := request.RemoteAddr
	if host, _, splitErr := net.SplitHostPort(ip); splitErr == nil {
		ip = host
	}
	actor, err := service.Authenticate(ctx, strings.Fields(request.Header.Get("Authorization"))[1], ip)
	if err != nil || actor.ID == 0 || actor.Prefix == "" {
		status := contractshttp.StatusUnauthorized
		if errors.Is(err, corecontracts.ErrAPIUnavailable) {
			status = contractshttp.StatusServiceUnavailable
		}
		if errors.Is(err, corecontracts.ErrAPIRateLimited) {
			status = contractshttp.StatusTooManyRequests
		}
		refuseBearer(ctx, status)
		return
	}
	ctx.WithValue(bearerKey{}, actor.Prefix)
	// A credential reaches only declared machine operations: identity-only
	// and public routes (sign-in, /api/me, workspace, task lists) stay
	// session-only, so a token's scope bounds everything it can do.
	if m.rule == nil {
		refuseBearer(ctx, contractshttp.StatusServiceUnavailable)
		return
	}
	public, permission, anyActor, found, err := m.rule(request.Method, ctx.Request().OriginPath())
	if err != nil {
		refuseBearer(ctx, contractshttp.StatusServiceUnavailable)
		return
	}
	if !found || public || (permission == "" && !anyActor) {
		refuseBearer(ctx, contractshttp.StatusForbidden)
		return
	}
	if permission != "" {
		allowed, err := service.Allows(ctx, actor.Prefix, actor.ID, permission)
		if err != nil {
			status := contractshttp.StatusUnauthorized
			if errors.Is(err, corecontracts.ErrAPIUnavailable) {
				status = contractshttp.StatusServiceUnavailable
			}
			refuseBearer(ctx, status)
			return
		}
		if !allowed {
			refuseBearer(ctx, contractshttp.StatusForbidden)
			return
		}
	}
	ctx.Request().Next()
}

func refuseBearer(ctx contractshttp.Context, status int) {
	ctx.Response().Header("Cache-Control", "no-store")
	if status == contractshttp.StatusServiceUnavailable {
		ctx.Response().Header("Retry-After", strconv.Itoa(RetryAfterSeconds))
	}
	if err := ctx.Response().Json(status, corecontracts.APIErrorResponse{Message: nethttp.StatusText(status)}).Abort(); err != nil {
		ctx.Request().Abort(status)
	}
}

func apiCredentials() (corecontracts.APICredentials, error) {
	return facades.Resolve[corecontracts.APICredentials](corecontracts.APICredentialsBinding)
}

func credentialsFor(app foundation.Application) (service corecontracts.APICredentials, err error) {
	defer func() {
		if recover() != nil {
			service, err = nil, registryUnavailable(nil)
		}
	}()
	if nilRuntimeValue(app) {
		return nil, registryUnavailable(nil)
	}
	value, err := app.Make(corecontracts.APICredentialsBinding)
	if err != nil {
		return nil, errs.Wrap(err, errs.Unavailable, "core.credentials.unavailable")
	}
	service, ok := value.(corecontracts.APICredentials)
	if !ok || nilRuntimeValue(service) {
		return nil, errs.New(errs.Unavailable, "core.credentials.unavailable", "core.errors.unavailable")
	}
	return service, nil
}

// BearerIdentity bridges the optional credentials capability into Access's
// CurrentIdentity implementation. An established bearer context never falls
// back to a session if the credential has since been revoked.
func BearerIdentity(ctx context.Context) (actor corecontracts.APIActor, handled bool, err error) {
	if ctx == nil {
		return actor, false, nil
	}
	prefix, handled := ctx.Value(bearerKey{}).(string)
	if !handled {
		return actor, false, nil
	}
	service, err := apiCredentials()
	if err != nil {
		return actor, true, ErrUnauthenticated
	}
	actor, err = service.Current(ctx, prefix)
	return actor, true, err
}

// BearerPermission applies token attenuation through the same Gate checker
// used for sessions. It cannot grant permissions to any other principal.
func BearerPermission(ctx context.Context, userID uint, permission string) (bool, bool, error) {
	if ctx == nil {
		return false, false, nil
	}
	prefix, handled := ctx.Value(bearerKey{}).(string)
	if !handled {
		return false, false, nil
	}
	service, err := apiCredentials()
	if err != nil {
		return false, true, err
	}
	allowed, err := service.Allows(ctx, prefix, userID, permission)
	return allowed, true, err
}

// SessionAuthorizationContext removes bearer attenuation while API's adapters
// read owner records or realm settings. Settings may consult current identity,
// so retaining a bearer here would recursively validate the same credential.
// Trusted tenant scope remains; this is never installed on an HTTP request.
func SessionAuthorizationContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, bearerKey{}, nil)
}
