package authz

import (
	"context"
	"fmt"
	"reflect"

	"github.com/gorazana/core/facades"
	corehttp "github.com/gorazana/core/http"
	kernelscope "github.com/gorazana/core/kernel/scope"

	contractsorm "github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/foundation"
	corecontracts "github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/security"
	coredatabase "github.com/gorazana/core/database"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"

	"github.com/goravel/framework/auth/access"
	contractsaccess "github.com/goravel/framework/contracts/auth/access"
	contractslog "github.com/goravel/framework/contracts/log"
)

// RegisterPermissions defines named abilities backed by current persisted grants.
// The owner and complete batch are validated before changing the Gate.
// Declarations are contributed separately through security.Declarations.
//
// Every check goes to checker (PERF-F4, PA-05): the access checker answers
// from the request's or job attempt's permission set (core/authz/permissionset),
// one lookup per actor until that request or attempt writes grants. The Gate
// keeps no memo of its own.
//
// Failures (PERF-F2, PA-02) deny without ever reading as "not allowed":
//   - a request already marked unavailable, or whose context has ended,
//     denies with no lookup, not even of the module's enablement;
//   - a lookup that failed because the caller's context ended denies
//     silently (no log, no audit row, the request is not marked);
//   - an unavailable store marks the request (FailedResponse answers 503,
//     not 403) and logs one warning per request, with no audit row;
//   - any other lookup error also marks the request (never a false 403) and
//     keeps one Errorf and one lookup_failed audit row per request.
func RegisterPermissions(app foundation.Application, gate contractsaccess.Gate, owner string, definitions []security.Permission, identity func(context.Context) (uint, error), checker corecontracts.PermissionChecker, logger contractslog.Log) error {
	for _, definition := range definitions {
		if !ValidPermissionName(definition.Name, owner) {
			return errs.Wrap(fmt.Errorf("invalid permission %q for module %q: name must be <module>.<resource>.<action> with the declared module prefix", definition.Name, owner), errs.Invalid, "core.authz.invalid_permission")
		}
	}
	if missingPermissionDependency(gate) || identity == nil || missingPermissionDependency(checker) {
		return errs.New(errs.Invalid, "core.authz.invalid_permission_registration", "core.errors.invalid")
	}
	registry, err := module.Of(app)
	if err != nil {
		return err
	}
	if err := registry.Err(); err != nil {
		return errs.Wrap(err, errs.Unavailable, "core.modules.unavailable")
	}
	for _, definition := range definitions {
		permission := definition.Name
		gate.Define(permission, func(ctx context.Context, _ map[string]any) contractsaccess.Response {
			// Before any lookup, the module's enablement included: a
			// cancelled or failed request makes no entitlement or grant
			// lookups at all.
			if ctx == nil || ctx.Err() != nil || corehttp.Unavailable(ctx) {
				return access.NewDenyResponse("The service is temporarily unavailable.")
			}
			// A disabled module's abilities deny, which hides its launcher
			// app, sections, insights, report sources and searches.
			registry, err := module.Of(app)
			if err != nil {
				corehttp.MarkUnavailable(ctx, err)
				return access.NewDenyResponse("The service is temporarily unavailable.")
			}
			if !registry.Enabled(ctx, owner) {
				return access.NewDenyResponse("The module is disabled.")
			}
			userID, err := identity(ctx)
			if err != nil || userID == 0 {
				return access.NewDenyResponse("Authentication is required.")
			}
			allowed, err := checker.Allows(ctx, userID, permission)
			if err != nil {
				lookupError(ctx, logger, userID, permission, err)
				return access.NewDenyResponse("Permission is required.")
			}
			if allowed {
				return access.NewAllowResponse()
			}
			return access.NewDenyResponse("Permission is required.")
		})
	}
	return nil
}

// permissionORM uses the same synchronized, detached-context adapter for all
// retained permission SQL, regardless of the application owning the store.
func permissionORM(app foundation.Application) contractsorm.Orm {
	return coredatabase.SafeOrm(app.MakeOrm())
}

func missingPermissionDependency(value any) bool {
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

// lookupError handles a failed permission lookup (see RegisterPermissions).
func lookupError(ctx context.Context, logger contractslog.Log, userID uint, permission string, err error) {
	if coredatabase.Aborted(ctx, err) {
		return
	}
	failures := coredatabase.FailuresFrom(ctx)
	if coredatabase.IsUnavailable(err) {
		corehttp.MarkUnavailable(ctx, err)
		if !failures.LogOnce() {
			return
		}
		if allowed, suppressed := lookupLimiter.Allow(coredatabase.Kind(err)); allowed {
			corehttp.LogWith(logger, ctx).Warningf("Permission lookup is unavailable (correlation %s, %d similar suppressed in the last minute): %v", kernelscope.From(ctx).Correlation, suppressed, err)
		}
		return
	}
	corehttp.MarkUnavailable(ctx, err)
	if !failures.Once("authz.lookup_failed") {
		return
	}
	corehttp.LogWith(logger, ctx).Errorf("Permission lookup failed: %v", err)
	recordLookupFailure(ctx, userID, permission, err)
}

// lookupLimiter limits unavailable-store warnings per error kind.
var lookupLimiter = coredatabase.NewLimiter(coredatabase.FailureLogWindow, coredatabase.FailureLogKeys, nil)

// recordLookupFailure is lookupFailed (a seam for tests).
var recordLookupFailure = lookupFailed

// lookupFailed records an unclassified Gate lookup error (MAINT-010) when an
// Audit module is installed, once per request; the deny response stands
// either way. Infrastructure failures are not recorded (PERF-F2): the event
// type stays registered for existing rows.
func lookupFailed(ctx context.Context, userID uint, permission string, err error) {
	writer, resolveErr := facades.Resolve[corecontracts.AuditWriter](corecontracts.AuditWriterBinding)
	if resolveErr != nil {
		return
	}
	_ = writer.Record(ctx, corecontracts.AuditEvent{Type: "core.authorization.lookup_failed", Module: "core", Action: "authorization.lookup_failed", Outcome: corecontracts.AuditFailed,
		ActorID: userID, ActorRealm: corecontracts.AuditSystem, SubjectKind: "permission", SubjectID: permission, Metadata: map[string]string{"error": err.Error()}})
}
