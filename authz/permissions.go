package authz

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/goravel/framework/auth/access"
	contractsaccess "github.com/goravel/framework/contracts/auth/access"
	"github.com/goravel/framework/contracts/foundation"
	contractshttp "github.com/goravel/framework/contracts/http"
	frameworkfoundation "github.com/goravel/framework/foundation"

	corecontracts "github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/security"
	coredatabase "github.com/gorazana/core/database"
	"github.com/gorazana/core/facades"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/kernel/errs"
	kernelscope "github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/kernel/subject"
	"github.com/gorazana/core/module"
)

// Register checks the security bindings and defines one Gate ability per
// declared permission of every owner. Core's provider calls it once in Boot,
// after every provider registered; modules register no abilities.
//
// Open mode: neither security.identity nor security.permissions is bound.
// Exactly one of them is core.security.incomplete. With app.env = production
// open mode needs core.security.open = true, else core.security.open_refused.
// Open mode logs one core.security.open warning per process.
//
// Every ability answers through Allows. Failures (PERF-F2, PA-02) deny without
// ever reading as "not allowed":
//   - a request already marked unavailable, or whose context has ended,
//     denies with no lookup, not even of the module's enablement;
//   - a lookup that failed because the caller's context ended denies
//     silently (no log, no audit row, the request is not marked);
//   - an unavailable store marks the request (FailedResponse answers 503,
//     not 403) and logs one warning per request, with no audit row;
//   - any other lookup error also marks the request (never a false 403) and
//     keeps one Errorf and one lookup_failed audit row per request.
func Register(app foundation.Application) error {
	if missing(app) {
		return errs.New(errs.Invalid, "core.authz.invalid_permission_registration", "core.errors.invalid")
	}
	allowOpen, err := openFlag(app)
	if err != nil {
		return err
	}
	open, err := openMode(app)
	if err != nil {
		return err
	}
	if open {
		if app.MakeConfig().GetString("app.env") == "production" && !allowOpen {
			return errs.New(errs.Invalid, "core.security.open_refused", "core.errors.invalid")
		}
		if openWarned.CompareAndSwap(false, true) {
			warnOpen(app)
		}
	}
	registry, err := module.Of(app)
	if err != nil {
		return err
	}
	if err := registry.Err(); err != nil {
		return errs.Wrap(err, errs.Unavailable, "core.modules.unavailable")
	}
	gate := app.MakeGate()
	if missing(gate) {
		return errs.New(errs.Invalid, "core.authz.invalid_permission_registration", "core.errors.invalid")
	}
	for _, declared := range security.Declarations.All(registry) {
		permission := declared.Name
		gate.Define(permission, func(ctx context.Context, _ map[string]any) contractsaccess.Response {
			allowed, err := allows(app, ctx, permission)
			if err != nil {
				return access.NewDenyResponse("The service is temporarily unavailable.")
			}
			if allowed {
				return access.NewAllowResponse()
			}
			return access.NewDenyResponse("Permission is required.")
		})
	}
	return nil
}

// openFlag reads core.security.open strictly: absent is false; a bool or the
// strings "true"/"false" are accepted; anything else is
// core.security.invalid_open in every environment, so a typo never decides
// security (ADR-23 R59.5).
func openFlag(app foundation.Application) (bool, error) {
	switch value := app.MakeConfig().Get("core.security.open").(type) {
	case nil:
		return false, nil
	case bool:
		return value, nil
	case string:
		switch value {
		case "true":
			return true, nil
		case "false":
			return false, nil
		}
	}
	failure := errs.New(errs.Invalid, "core.security.invalid_open", "core.errors.invalid").
		With(errs.Field{Path: "core.security.open", Code: "core.security.invalid_open"})
	return false, failure
}

// openWarned keeps the open-mode warning to one per process.
var openWarned atomic.Bool

// warnOpen logs the open-mode warning (a seam for tests).
var warnOpen = func(app foundation.Application) {
	app.MakeLog().Warning("core.security.open: no security provider is installed; every request runs as the system actor")
}

// openMode reports open mode, or core.security.incomplete when exactly one of
// the two required bindings is bound.
func openMode(app foundation.Application) (bool, error) {
	bindings := app.Bindings()
	identity := slices.Contains(bindings, any(security.IdentityBinding))
	permissions := slices.Contains(bindings, any(security.PermissionsBinding))
	if identity != permissions {
		name := security.IdentityBinding
		if identity {
			name = security.PermissionsBinding
		}
		failure := errs.New(errs.Invalid, "core.security.incomplete", "core.errors.invalid").
			With(errs.Field{Path: "missing", Code: "core.security.incomplete", Message: name})
		failure.Params = map[string]string{"missing": name}
		return false, failure
	}
	return !identity, nil
}

// Require answers 401 (HTML: a redirect to the route key auth.login) for an
// anonymous actor, 403 for a denied one and 503 when the request is
// unavailable; otherwise the request continues.
func Require(permission string) contractshttp.Middleware {
	return &require{permission: permission}
}

type require struct{ permission string }

func (*require) Signature() string { return "core.authz.require" }

func (m *require) Handle(ctx contractshttp.Context) {
	if corehttp.Unavailable(ctx) {
		corehttp.AbortUnavailable(ctx)
		return
	}
	if kernelscope.From(ctx).Actor.Kind == kernelscope.Anonymous {
		response := corehttp.UnauthorizedResponse(ctx)
		if !corehttp.WantsJSON(ctx) {
			response = corehttp.WorkspaceFailure(ctx, corehttp.ErrUnauthenticated)
		}
		abort(ctx, response, contractshttp.StatusUnauthorized)
		return
	}
	allowed, err := allows(facades.App(), ctx, m.permission)
	switch {
	case err != nil || corehttp.Unavailable(ctx):
		corehttp.AbortUnavailable(ctx)
	case !allowed:
		abort(ctx, corehttp.ForbiddenResponse(ctx), contractshttp.StatusForbidden)
	default:
		ctx.Request().Next()
	}
}

func abort(ctx contractshttp.Context, response contractshttp.Response, status int) {
	if err := response.Render(); err != nil {
		ctx.Request().Abort(contractshttp.StatusInternalServerError)
		return
	}
	ctx.Request().Abort(status)
}

// Allows answers for the actor and tenant in ctx, in this order: anonymous →
// false; a permission no module declares, a TenantOnly permission with no
// tenant in scope or an InstallationOnly one inside a tenant → false; the
// permission's module not enabled for the tenant → false; open mode → true;
// the System actor → true; else security.Permissions. The port is never
// called for a realm denial or for System.
func Allows(ctx context.Context, permission string, s ...subject.Ref) (bool, error) {
	return allows(facades.App(), ctx, permission, s...)
}

func allows(app foundation.Application, ctx context.Context, permission string, s ...subject.Ref) (bool, error) {
	// Before any lookup, the module's enablement included: a cancelled or
	// failed request makes no entitlement or grant lookups at all.
	if ctx == nil {
		return false, errs.New(errs.Invalid, "core.authz.context_required", "core.errors.invalid")
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if corehttp.Unavailable(ctx) {
		return false, errs.New(errs.Unavailable, "core.service.unavailable", "core.errors.unavailable")
	}
	actor := kernelscope.From(ctx).Actor
	if actor.Kind == kernelscope.Anonymous {
		return false, nil
	}
	registry, err := module.Of(app)
	if err != nil {
		corehttp.MarkUnavailable(ctx, err)
		return false, err
	}
	// The realm comes from the declaration (ADR-23 R59.8.3): an undeclared
	// name, a TenantOnly permission outside a tenant and an InstallationOnly
	// permission inside one deny before open mode, System or the port.
	if !inRealm(registry, permission, kernelscope.From(ctx).Tenant) {
		return false, nil
	}
	// A disabled module's abilities deny, which hides its launcher app,
	// sections, insights, report sources and searches.
	owner, _, _ := strings.Cut(permission, ".")
	if !registry.Enabled(ctx, owner) {
		return false, nil
	}
	permissions, open, err := permissionsOf(app)
	if err != nil {
		corehttp.MarkUnavailable(ctx, err)
		return false, err
	}
	// Open mode and System work are authorised by core; System never
	// reaches the port, which denies it (ADR-23 R59.7.4).
	if open || actor.Kind == kernelscope.System {
		return true, nil
	}
	allowed, err := permissions.Allows(ctx, permission, s...)
	if err != nil {
		lookupError(ctx, app, actor.ID, permission, err)
		return false, err
	}
	return allowed, nil
}

// realms memoises each registry's declared availabilities by name.
var realms sync.Map // *module.Registry -> realmIndex

type realmIndex struct {
	count int
	names map[string]security.Availability
}

// inRealm reports whether permission is declared and available in the realm
// of tenant (0 = installation).
func inRealm(registry *module.Registry, permission string, tenant kernelscope.TenantID) bool {
	declared := security.Declarations.Descriptor().Name
	count := len(registry.Contributions(declared))
	index, ok := realms.Load(registry)
	if !ok || index.(realmIndex).count != count {
		built := realmIndex{count: count, names: map[string]security.Availability{}}
		for _, p := range security.Declarations.All(registry) {
			built.names[p.Name] = p.Available
		}
		realms.Store(registry, built)
		index = built
	}
	available, ok := index.(realmIndex).names[permission]
	switch {
	case !ok:
		return false
	case available == security.TenantOnly:
		return tenant != 0
	case available == security.InstallationOnly:
		return tenant == 0
	default:
		return true
	}
}

// permissionsOf resolves security.permissions; open reports that it is unbound.
func permissionsOf(app foundation.Application) (security.Permissions, bool, error) {
	value, err := app.Make(security.PermissionsBinding)
	if err != nil {
		var unbound *frameworkfoundation.BindingNotFoundError
		if errors.As(err, &unbound) && unbound.Key == security.PermissionsBinding {
			return nil, true, nil
		}
		return nil, false, errs.Wrap(err, errs.Unavailable, "core.security.unavailable")
	}
	permissions, ok := value.(security.Permissions)
	if !ok || missing(permissions) {
		return nil, false, errs.New(errs.Unavailable, "core.security.unavailable", "core.errors.unavailable")
	}
	return permissions, false, nil
}

func missing(value any) bool {
	if value == nil {
		return true
	}
	reflected := reflect.ValueOf(value)
	switch reflected.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return reflected.IsNil()
	default:
		return false
	}
}

// lookupError handles a failed permission lookup (see Register).
func lookupError(ctx context.Context, app foundation.Application, actor kernelscope.ActorID, permission string, err error) {
	if coredatabase.Aborted(ctx, err) {
		return
	}
	failures := coredatabase.FailuresFrom(ctx)
	if coredatabase.IsUnavailable(err) || errs.KindOf(err) == errs.Unavailable {
		corehttp.MarkUnavailable(ctx, err)
		if !failures.LogOnce() {
			return
		}
		if allowed, suppressed := lookupLimiter.Allow(coredatabase.Kind(err)); allowed {
			corehttp.LogWith(app.MakeLog(), ctx).Warningf("Permission lookup is unavailable (correlation %s, %d similar suppressed in the last minute): %v", kernelscope.From(ctx).Correlation, suppressed, err)
		}
		return
	}
	corehttp.MarkUnavailable(ctx, err)
	if !failures.Once("authz.lookup_failed") {
		return
	}
	corehttp.LogWith(app.MakeLog(), ctx).Errorf("Permission lookup failed: %v", err)
	recordLookupFailure(ctx, actor, permission, err)
}

// lookupLimiter limits unavailable-store warnings per error kind.
var lookupLimiter = coredatabase.NewLimiter(coredatabase.FailureLogWindow, coredatabase.FailureLogKeys, nil)

// recordLookupFailure is lookupFailed (a seam for tests).
var recordLookupFailure = lookupFailed

// lookupFailed records an unclassified Gate lookup error (MAINT-010) when an
// Audit module is installed, once per request; the deny response stands
// either way. Infrastructure failures are not recorded (PERF-F2).
func lookupFailed(ctx context.Context, actor kernelscope.ActorID, permission string, err error) {
	writer, resolveErr := facades.Resolve[corecontracts.AuditWriter](corecontracts.AuditWriterBinding)
	if resolveErr != nil {
		return
	}
	_ = writer.Record(ctx, corecontracts.AuditEvent{Type: "core.authorization.lookup_failed", Module: "core", Action: "authorization.lookup_failed", Outcome: corecontracts.AuditFailed,
		ActorID: uint(actor), ActorRealm: corecontracts.AuditSystem, SubjectKind: "permission", SubjectID: permission, Metadata: map[string]string{"error": err.Error()}})
}
