// support.go: support sessions, implemented by Support.
//
// Contract         Binding key              Implemented by  Used by
// SupportSessions  SupportSessionsBinding   Support         Access (tenant identity, permission checker,
//
//	workspace actors), Audit (on-behalf-of),
//	core HTTP (read-only guard, shell banner)
//
// A support session lets a landlord operator act on a tenant host through a
// synthetic support identity that carries only the abilities the tenant
// granted. Every consumer resolves the binding optionally: without a Support
// module no identity is ever a support identity.
package contracts

import (
	"context"
	"slices"
	"strings"
	"time"
)

const SupportSessionsBinding = "support.sessions"

// SupportIdentityBase is the exclusive lower bound of support identities.
// IdentityKindOf and IsSupportIdentity in access.go own classification;
// service accounts occupy the separate upper synthetic range.
const SupportIdentityBase uint = HumanIdentityMax

// SupportActor is the active support session a tenant request acts in.
type SupportActor struct {
	SessionID     string
	TenantID      uint
	IdentityID    uint   // the effective (synthetic) identity
	OperatorID    uint   // the landlord operator behind it
	OperatorLabel string // the operator's name when the session was requested
	ReadOnly      bool
	Permissions   []string // the exact tenant permissions granted
	ExpiresAt     time.Time
}

// Grants reports whether the session carries permission for a request with
// method. Support permissions are never delegable; a read-only session
// grants nothing to a state-changing request.
func (a SupportActor) Grants(permission, method string) bool {
	if permission == "" || strings.HasPrefix(permission, "support.") || !slices.Contains(a.Permissions, permission) {
		return false
	}
	return !a.ReadOnly || SafeMethod(method)
}

// SafeMethod is GET or HEAD (or a method-less context such as a job).
func SafeMethod(method string) bool {
	return method == "" || method == "GET" || method == "HEAD"
}

// SupportBanner is the non-dismissable notice the workspace shell shows in
// both realms while a support session is active for the signed-in actor.
type SupportBanner struct {
	SessionID string
	Tenant    string
	Operator  string
	ReadOnly  bool
	ExpiresAt time.Time
	// EndURL receives a POST that ends the session on the current host.
	EndURL string
}

// SupportSessions answers which support session a request acts in.
type SupportSessions interface {
	// Current is the active, unexpired support session of a tenant request
	// whose tenant session guard holds the session's identity. It fails
	// closed: any lookup error reports false.
	Current(ctx context.Context) (SupportActor, bool)
	// Banner is the session to show the signed-in actor of the request's
	// realm (the operator on central hosts, the support identity on the
	// tenant host), or nil.
	Banner(ctx context.Context, actorID uint) (*SupportBanner, error)
}
