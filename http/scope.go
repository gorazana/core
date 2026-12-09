package http

import (
	"context"

	contractshttp "github.com/goravel/framework/contracts/http"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/kernel/scope"
)

// RequestScope sets the request locale and time zone. It runs after the
// tenant and identity stages and keeps their scope.
func RequestScope() contractshttp.Middleware {
	return &requestScope{regional: requestRegional}
}

type requestScope struct {
	regional func(context.Context) contracts.Regional
}

func (*requestScope) Signature() string { return "core.request_scope" }

func (m *requestScope) Handle(ctx contractshttp.Context) {
	resolved := scope.From(ctx)
	regional := m.regional(ctx)
	resolved.Locale, resolved.TimeZone = regional.Locale, regional.TimeZone
	ctx.WithContext(scope.With(ctx.Context(), resolved))
	ctx.Request().Next()
}
