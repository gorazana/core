package http

import (
	"context"

	contractshttp "github.com/goravel/framework/contracts/http"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/kernel/scope"
)

// RequestScope bridges the existing request metadata into the kernel scope.
// It runs after tenant resolution and session/credential validation.
func RequestScope() contractshttp.Middleware {
	return &requestScope{identity: currentIdentity, regional: requestRegional, anonymous: anonymousFallbackRead}
}

type requestScope struct {
	identity  func(context.Context) (uint, error)
	regional  func(context.Context) contracts.Regional
	anonymous func(contractshttp.Context) bool
}

func (*requestScope) Signature() string { return "core.request_scope" }

func (m *requestScope) Handle(ctx contractshttp.Context) {
	resolved := scope.From(ctx)
	previousTenant := resolved.Tenant
	resolved.Tenant, resolved.Actor = 0, scope.Actor{}
	if tenant, ok := contracts.TenantScopeFrom(ctx); ok {
		resolved.Tenant = scope.TenantID(tenant.TenantID)
	}
	if previousTenant != resolved.Tenant {
		resolved.Unit = ""
	}
	resolved.Correlation = CorrelationID(ctx)
	// Identity providers may already consume the new tenant/correlation value.
	// Always derive from the immutable snapshot, never the pooled HTTP wrapper.
	ctx.WithContext(scope.With(ctx.Context(), resolved))
	if !m.anonymous(ctx) {
		if id, err := m.identity(ctx); err == nil && id != 0 {
			resolved.Actor = scope.Actor{ID: scope.ActorID(id), Kind: scope.User}
			switch contracts.IdentityKindOf(id) {
			case contracts.IdentitySupport:
				resolved.Actor.Kind = scope.Support
			case contracts.IdentityService:
				resolved.Actor.Kind = scope.Service
			}
			if prefix, ok := ctx.Value(bearerKey{}).(string); ok && prefix != "" {
				resolved.Actor.Kind = scope.Service
			}
		}
	}
	ctx.WithContext(scope.With(ctx.Context(), resolved))
	regional := m.regional(ctx)
	resolved.Locale, resolved.TimeZone = regional.Locale, regional.TimeZone
	ctx.WithContext(scope.With(ctx.Context(), resolved))
	ctx.Request().Next()
}
