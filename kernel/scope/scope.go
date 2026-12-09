package scope

import (
	"context"
	"strconv"
	"strings"

	"github.com/gorazana/core/kernel/errs"
)

// TenantID identifies an isolation boundary. Zero means installation-wide.
type TenantID uint64

// ActorID identifies an actor. Zero means nobody.
type ActorID uint64

// ActorKind records how an actor is participating in the current work.
type ActorKind uint8

const (
	Anonymous ActorKind = iota
	User
	Service // An API token or integration.
	System  // A scheduler, migration, or relay.
	Support // An installation operator acting in a tenant (ADR-23 R59.7.2).
)

// Actor identifies who is performing work and any represented actor. Kind
// fixes the realm of ID: an ActorID is never read without its Kind.
//
//	Kind                ID                                   OnBehalfOf
//	Anonymous, System   0                                    0
//	User                an account of the realm in scope     0
//	Support             the operator's installation account  0, or an account of the tenant in scope
//	Service             the provider's credential id         0
type Actor struct {
	ID         ActorID
	Kind       ActorKind
	OnBehalfOf ActorID
}

// Account is the account of the realm in scope that a is or acts for:
// ID for User; OnBehalfOf for Support (false when it is 0); false for every
// other kind. Code that stores or looks up "which account of this realm did
// it" (created_by columns, Accounts.Find, mentions) uses Account, never ID.
func (a Actor) Account() (ActorID, bool) {
	switch a.Kind {
	case User:
		return a.ID, a.ID != 0
	case Support:
		return a.OnBehalfOf, a.OnBehalfOf != 0
	default:
		return 0, false
	}
}

// Scope is the value carried across request, job, and event boundaries.
// Tenant is the isolation boundary; Unit is an optional subject reference inside
// that tenant, with access decided by permissions.
type Scope struct {
	Tenant      TenantID
	Unit        string
	Actor       Actor
	Correlation string
	Causation   string
	Locale      string // BCP 47 language tag.
	TimeZone    string // IANA time zone name.
}

type contextKey struct{}

// With returns a child context holding a value snapshot of s. It preserves the
// parent's cancellation, deadline, and other values. The parent must be non-nil.
func With(ctx context.Context, s Scope) context.Context {
	return context.WithValue(ctx, contextKey{}, s)
}

// From returns a value snapshot of the scope, or its zero value when absent.
func From(ctx context.Context) Scope {
	if ctx == nil {
		return Scope{}
	}
	s, _ := ctx.Value(contextKey{}).(Scope)
	return s
}

// WithTenant returns a child scope with only its tenant changed.
func WithTenant(ctx context.Context, id TenantID) context.Context {
	s := From(ctx)
	s.Tenant = id
	return With(ctx, s)
}

// WithActor returns a child scope with only its actor changed.
func WithActor(ctx context.Context, a Actor) context.Context {
	s := From(ctx)
	s.Actor = a
	return With(ctx, s)
}

// Tenant returns the current tenant, or Forbidden when the scope has none.
func Tenant(ctx context.Context) (TenantID, error) {
	id := From(ctx).Tenant
	if id == 0 {
		return 0, errs.New(errs.Forbidden, "core.scope.tenant_required", "core.errors.tenant_required")
	}
	return id, nil
}

// CacheKey prefixes parts with the tenant isolation boundary. It escapes percent
// signs and colons in each part before joining with colons, so separators inside
// a part cannot collide with separators between parts. It does not mutate parts.
func CacheKey(ctx context.Context, parts ...string) string {
	var key strings.Builder
	key.WriteByte('t')
	key.WriteString(strconv.FormatUint(uint64(From(ctx).Tenant), 10))
	key.WriteByte(':')
	for i, part := range parts {
		if i > 0 {
			key.WriteByte(':')
		}
		part = strings.ReplaceAll(part, "%", "%25")
		part = strings.ReplaceAll(part, ":", "%3A")
		key.WriteString(part)
	}
	return key.String()
}
