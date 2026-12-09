package http

import (
	"time"

	kernelscope "github.com/gorazana/core/kernel/scope"

	contractshttp "github.com/goravel/framework/contracts/http"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/facades"
)

// SupportEndPaths are the only state-changing requests a read-only support
// session may make: ending the session and signing out.
var SupportEndPaths = map[string]bool{"/support/session/end": true, "/logout": true, "/api/logout": true}

// SupportReadOnly refuses (403) every state-changing request of a read-only
// support session, whatever the route, before any handler runs. It is a
// no-op without a Support module, on central hosts and for safe methods.
func SupportReadOnly() contractshttp.Middleware { return &supportReadOnly{} }

type supportReadOnly struct{}

func (*supportReadOnly) Signature() string { return "core.support_read_only" }

func (*supportReadOnly) Handle(ctx contractshttp.Context) {
	request := ctx.Request()
	if contracts.SafeMethod(request.Method()) || SupportEndPaths[request.Path()] {
		request.Next()
		return
	}
	if actor, ok := CurrentSupport(ctx); ok && actor.ReadOnly {
		abort(ctx, FailedResponse(ctx, contractshttp.StatusForbidden, Text(ctx, "core.error_support_read_only", nil)), contractshttp.StatusForbidden)
		return
	}
	request.Next()
}

// CurrentSupport is the support session the tenant request acts in, if any:
// only a Support actor is looked up, by its operator id (ADR-23 R59.7.3).
func CurrentSupport(ctx contractshttp.Context) (contracts.SupportActor, bool) {
	current := kernelscope.From(ctx)
	if current.Tenant == 0 || current.Actor.Kind != kernelscope.Support {
		return contracts.SupportActor{}, false
	}
	sessions, err := facades.Resolve[contracts.SupportSessions](contracts.SupportSessionsBinding)
	if err != nil {
		return contracts.SupportActor{}, false
	}
	return sessions.Active(ctx, current.Actor.ID)
}

// ShellSupport is the shell's support-session banner.
type ShellSupport struct {
	SessionID string `json:"sessionId"`
	Tenant    string `json:"tenant"`
	Operator  string `json:"operator"`
	ReadOnly  bool   `json:"readOnly"`
	ExpiresAt string `json:"expiresAt"` // RFC 3339, UTC
	EndURL    string `json:"endUrl"`
}

// supportBanner asks the optional Support module for the banner of the
// request's support session; only a Support actor has one (ADR-23 R59.9).
func supportBanner(ctx contractshttp.Context) *ShellSupport {
	actor := kernelscope.From(ctx).Actor
	if actor.Kind != kernelscope.Support {
		return nil
	}
	sessions, err := facades.Resolve[contracts.SupportSessions](contracts.SupportSessionsBinding)
	if err != nil {
		return nil
	}
	banner, err := sessions.Banner(ctx, uint(actor.ID))
	if err != nil {
		Log(ctx).Warningf("Support session banner is unavailable: %v", err)
		return nil
	}
	if banner == nil {
		return nil
	}
	return &ShellSupport{SessionID: banner.SessionID, Tenant: banner.Tenant, Operator: banner.Operator, ReadOnly: banner.ReadOnly,
		ExpiresAt: banner.ExpiresAt.UTC().Format(time.RFC3339), EndURL: banner.EndURL}
}
