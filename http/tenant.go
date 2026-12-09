package http

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"

	"github.com/goravel/framework/contracts/foundation"
	contractshttp "github.com/goravel/framework/contracts/http"
	frameworkfoundation "github.com/goravel/framework/foundation"

	"github.com/gorazana/core/contracts/tenancy"
	"github.com/gorazana/core/contracts/units"
	coredatabase "github.com/gorazana/core/database"
	kernelerrs "github.com/gorazana/core/kernel/errs"
	kernelscope "github.com/gorazana/core/kernel/scope"
)

// Tenant is the core.tenant stage (ADR-23 R40 stage 3, R61.1). It maps the
// request's host and enters its tenant in one call, Tenants.EnterHost, which
// checks the host's binding under the tenant's shared operation lock; it
// never calls Enter or looks a host up itself. Scope tenant 0 is an
// installation request. The returned release runs once the response is
// written, also when a later handler panics. Refusals by kind: Invalid 400,
// NotFound 404, Forbidden 403, Unavailable (tenancy.host.changing included),
// Timeout and any other kind 503 with Retry-After; a client abort 503
// without a log line; an invalid Host 400. Without a tenancy.tenants binding
// every request is an installation request.
func Tenant(app foundation.Application) contractshttp.Middleware {
	return &tenantStage{app: app}
}

type tenantStage struct{ app foundation.Application }

func (*tenantStage) Signature() string { return "core.tenant" }

func (m *tenantStage) Handle(ctx contractshttp.Context) {
	tenants, bound, err := tenantsOf(m.app)
	if err != nil {
		tenantRefused(ctx, err)
		return
	}
	if !bound {
		ctx.Request().Next()
		return
	}
	if !validHost(ctx.Request().Host()) {
		ctx.Request().AbortWithStatus(contractshttp.StatusBadRequest)
		return
	}
	scoped, release, err := tenants.EnterHost(ctx.Context(), identityRequest{ctx: ctx})
	if err != nil {
		tenantRefused(ctx, err)
		return
	}
	defer release()
	ctx.WithContext(scoped)
	ctx.Request().Next()
}

// tenantRefused answers an EnterHost error by its kind.
func tenantRefused(ctx contractshttp.Context, err error) {
	if coredatabase.Aborted(ctx, err) {
		ctx.Request().AbortWithStatus(contractshttp.StatusServiceUnavailable)
		return
	}
	switch kernelerrs.KindOf(err) {
	case kernelerrs.Invalid:
		ctx.Request().AbortWithStatus(contractshttp.StatusBadRequest)
	case kernelerrs.NotFound:
		ctx.Request().AbortWithStatus(contractshttp.StatusNotFound)
	case kernelerrs.Forbidden:
		ctx.Request().AbortWithStatus(contractshttp.StatusForbidden)
	default:
		MarkUnavailable(ctx, err)
		LogUnavailable(ctx, "Tenancy", err)
		AbortUnavailable(ctx)
	}
}

// tenantsOf resolves tenancy.tenants; bound is false when nothing binds it.
func tenantsOf(app foundation.Application) (tenancy.Tenants, bool, error) {
	value, err := app.Make(tenancy.TenantsBinding)
	if err != nil {
		var unbound *frameworkfoundation.BindingNotFoundError
		if errors.As(err, &unbound) {
			return nil, false, nil
		}
		return nil, false, kernelerrs.Wrap(err, kernelerrs.Unavailable, "core.tenancy.unavailable")
	}
	tenants, ok := value.(tenancy.Tenants)
	if !ok || tenants == nil {
		return nil, false, kernelerrs.New(kernelerrs.Unavailable, "core.tenancy.unavailable", "core.errors.unavailable")
	}
	return tenants, true, nil
}

// validHost accepts a request authority: a host name or IP address with an
// optional numeric port.
func validHost(authority string) bool {
	if authority == "" || len(authority) > 255 || strings.ContainsAny(authority, "/\\@?# \t") {
		return false
	}
	host := authority
	if h, port, err := net.SplitHostPort(authority); err == nil {
		if port == "" || strings.Trim(port, "0123456789") != "" {
			return false
		}
		host = h
	} else if strings.HasPrefix(authority, "[") || strings.Count(authority, ":") > 0 {
		return false
	}
	if net.ParseIP(host) != nil {
		return true
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 || strings.Trim(strings.ToLower(label), "abcdefghijklmnopqrstuvwxyz0123456789-_") != "" {
			return false
		}
	}
	return true
}

// Unit is the core.unit stage (ADR-23 R40 stage 6). With units.directory
// bound and a signed-in actor it sets scope.Unit to the working unit
// Directory.Resolve returns, dropping a unit outside the actor's reach (no
// unit u with Within(m, u) for some m in MemberOf(actor)). An error leaves
// Unit "" and is logged.
func Unit(app foundation.Application) contractshttp.Middleware {
	return &unitStage{app: app}
}

type unitStage struct{ app foundation.Application }

func (*unitStage) Signature() string { return "core.unit" }

func (m *unitStage) Handle(ctx contractshttp.Context) {
	resolved := kernelscope.From(ctx)
	resolved.Unit = ""
	if resolved.Actor.Kind != kernelscope.Anonymous && slices.Contains(m.app.Bindings(), any(units.DirectoryBinding)) {
		unit, err := m.unit(ctx, resolved.Actor)
		if err != nil {
			if !coredatabase.Aborted(ctx, err) {
				logUnit(ctx, err)
			}
			unit = ""
		}
		resolved.Unit = unit
	}
	ctx.WithContext(kernelscope.With(ctx.Context(), resolved))
	ctx.Request().Next()
}

func (m *unitStage) unit(ctx contractshttp.Context, actor kernelscope.Actor) (string, error) {
	value, err := m.app.Make(units.DirectoryBinding)
	if err != nil {
		return "", err
	}
	directory, ok := value.(units.Directory)
	if !ok || directory == nil {
		return "", fmt.Errorf("units.directory binds %T", value)
	}
	unit, err := directory.Resolve(ctx, identityRequest{ctx: ctx})
	if err != nil || unit == "" {
		return "", err
	}
	member, err := directory.MemberOf(ctx, actor.ID)
	if err != nil {
		return "", err
	}
	for _, m := range member {
		within, err := directory.Within(ctx, m, unit)
		if err != nil {
			return "", err
		}
		if within {
			return unit, nil
		}
	}
	return "", nil
}

// logUnit logs a failed working-unit lookup (a seam for tests).
var logUnit = func(ctx context.Context, err error) {
	Log(ctx).Warningf("core.unit: the working unit could not be resolved; the request uses the whole tenant: %v", err)
}
