// support.go: support sessions, implemented by Support.
//
// Contract         Binding key              Implemented by  Used by
// SupportSessions  SupportSessionsBinding   Support         Access (tenant identity, permission checker,
//
//	workspace actors), Audit (on-behalf-of),
//	core HTTP (read-only guard, shell banner)
//
// A support session acts on a tenant host as the operator, with only the
// abilities the tenant granted (ADR-23 R59.7.2): its actor is
// scope.Actor{Kind: scope.Support, ID: operator, OnBehalfOf: 0}, where
// operator is the operator's installation account id. There is no synthetic
// support identity. Every consumer resolves the binding optionally: without a
// Support module no request is a support request.
package contracts

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/gorazana/core/kernel/scope"
)

const SupportSessionsBinding = "support.sessions"

// SupportSessionKey is the tenant host's session key under which the provider
// of support.sessions stores the opaque SupportActor.SessionID (ADR-23
// R59.7.3). A support session is recognised by this value, never by
// comparing account ids.
const SupportSessionKey = "support.session"

// SupportActor is the active support session a tenant request acts in.
type SupportActor struct {
	SessionID     string // random, at least 128 bits
	TenantID      uint
	OperatorID    uint   // the operator's installation account id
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
	// Current is the active, unexpired session with id in the tenant in
	// scope. "" or any lookup error reports false (fails closed).
	Current(ctx context.Context, id string) (SupportActor, bool)
	// Active is operator's active, unexpired session in the tenant in scope.
	Active(ctx context.Context, operator scope.ActorID) (SupportActor, bool)
	// Banner is the session to show the signed-in actor of the request's
	// realm, or nil; actorID is the operator's installation id on both hosts.
	Banner(ctx context.Context, actorID uint) (*SupportBanner, error)
}
