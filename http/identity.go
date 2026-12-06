package http

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/goravel/framework/contracts/foundation"
	contractshttp "github.com/goravel/framework/contracts/http"

	"github.com/gorazana/core/contracts/security"
	coredatabase "github.com/gorazana/core/database"
	kernelerrs "github.com/gorazana/core/kernel/errs"
	kernelscope "github.com/gorazana/core/kernel/scope"
)

var ErrUnauthenticated = errors.New("authentication is required")

// Identity is the core.identity stage. It sets scope.Actor once per request:
// the actor security.identity authenticates, the anonymous actor when it
// answers errs.Unauthenticated, and scope.System in open mode (neither
// security.identity nor security.permissions bound). A store that cannot
// answer marks the request unavailable, so protected routes answer 503 and
// nobody is signed out (PERF-F2). A validated bearer request is a Service
// actor. Anonymous reads of unmatched paths never authenticate.
func Identity(app foundation.Application) contractshttp.Middleware {
	return &identity{app: app, anonymous: anonymousFallbackRead}
}

type identity struct {
	app       foundation.Application
	anonymous func(contractshttp.Context) bool
}

func (*identity) Signature() string { return "core.identity" }

func (m *identity) Handle(ctx contractshttp.Context) {
	resolved := kernelscope.From(ctx)
	resolved.Actor = m.actor(ctx)
	ctx.WithContext(kernelscope.With(ctx.Context(), resolved))
	ctx.Request().Next()
}

func (m *identity) actor(ctx contractshttp.Context) kernelscope.Actor {
	bindings := m.app.Bindings()
	if !slices.Contains(bindings, any(security.IdentityBinding)) {
		if !slices.Contains(bindings, any(security.PermissionsBinding)) {
			return kernelscope.Actor{Kind: kernelscope.System}
		}
		return kernelscope.Actor{}
	}
	if m.anonymous(ctx) || Unavailable(ctx) {
		return kernelscope.Actor{}
	}
	value, err := m.app.Make(security.IdentityBinding)
	provider, ok := value.(security.Identity)
	if err != nil || !ok {
		ReportFailure(ctx, "Identity", kernelerrs.Wrap(fmt.Errorf("security.identity: %v", err), kernelerrs.Unavailable, "core.security.unavailable"))
		return kernelscope.Actor{}
	}
	actor, err := provider.Authenticate(ctx, identityRequest{ctx: ctx})
	if err != nil {
		if coredatabase.Aborted(ctx, err) || coredatabase.IsUnavailable(err) || kernelerrs.KindOf(err) == kernelerrs.Unavailable || kernelerrs.KindOf(err) == kernelerrs.Timeout {
			ReportFailure(ctx, "Identity", kernelerrs.Wrap(err, kernelerrs.Unavailable, "core.security.unavailable"))
		}
		return kernelscope.Actor{}
	}
	if prefix, ok := ctx.Value(bearerKey{}).(string); ok && prefix != "" && actor.Kind != kernelscope.Anonymous {
		actor.Kind = kernelscope.Service
	}
	return actor
}

// identityRequest is the security.Request view of an HTTP request.
type identityRequest struct{ ctx contractshttp.Context }

func (r identityRequest) Host() string              { return r.ctx.Request().Host() }
func (r identityRequest) Header(name string) string { return r.ctx.Request().Header(name) }
func (r identityRequest) Cookie(name string) string { return r.ctx.Request().Cookie(name) }
func (r identityRequest) Session(key string) string {
	request := r.ctx.Request()
	if !request.HasSession() || request.Session() == nil {
		return ""
	}
	switch value := request.Session().Get(key).(type) {
	case nil:
		return ""
	case string:
		return value
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return fmt.Sprint(value)
	default:
		return ""
	}
}

// signedIn returns the request's signed-in actor id: ErrUnauthenticated for
// the anonymous actor, and ErrUnauthenticated joined with an Unavailable error
// when identity could not be resolved (FailedResponse answers 503).
func signedIn(ctx context.Context) (uint, error) {
	if ctx == nil {
		return 0, ErrUnauthenticated
	}
	if Unavailable(ctx) {
		return 0, errors.Join(ErrUnauthenticated, kernelerrs.New(kernelerrs.Unavailable, "core.service.unavailable", "core.errors.unavailable"))
	}
	actor := kernelscope.From(ctx).Actor
	if actor.Kind == kernelscope.Anonymous || actor.ID == 0 {
		return 0, ErrUnauthenticated
	}
	return uint(actor.ID), nil
}
