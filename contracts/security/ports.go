package security

import (
	"context"
	"time"

	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/kernel/subject"
)

// Binding names. IdentityBinding and PermissionsBinding are bound together or
// not at all: neither is open mode, one alone is a boot error.
const (
	IdentityBinding    = "security.identity"    // required whenever PermissionsBinding is bound
	PermissionsBinding = "security.permissions" // required whenever IdentityBinding is bound
	CatalogueBinding   = "security.catalogue"   // optional
	AccountsBinding    = "security.accounts"    // optional
)

// Identity answers who is calling, in the realm of the tenant in ctx
// (tenant 0 = installation accounts).
//
// No credentials, an unknown or inactive account, or a session of another
// realm return errs.Unauthenticated. A store that cannot answer returns
// errs.Unavailable: the caller answers 503 and never signs anyone out.
type Identity interface {
	Authenticate(ctx context.Context, req Request) (scope.Actor, error)
}

// Request is a read-only view of the current request; its methods do no I/O and never fail.
type Request interface {
	Host() string // authority; X-Forwarded-Host only from trusted proxies
	Header(name string) string
	Cookie(name string) string
	Session(key string) string // "" when absent
}

// Permissions answers for the actor and tenant in ctx's scope. Only an
// active account holds anything: an anonymous or System actor and an account
// that is not active (invited and not yet accepted, or deactivated) get
// false, nil from Allows, all false from AllowsEach and (empty, false, nil)
// from Where, owner standing included. System work is authorised by core's
// authz before any port is called (ADR-23 R59.7.1, R59.7.4). Allows with no subject asks about the whole tenant:
// only a whole-tenant grant or owner standing answers true, never a unit
// grant; Allows(ctx, p) == AllowsEach(ctx, [p])[p] == Where(ctx, p)'s all. A subject.Ref of another tenant is denied
// (false, nil), never an error.
type Permissions interface {
	Allows(ctx context.Context, permission string, subject ...subject.Ref) (bool, error)
	AllowsEach(ctx context.Context, permissions []string) (map[string]bool, error)
	// Where lists the units where the permission is held; all reports a
	// grant on the whole tenant (units is then nil).
	Where(ctx context.Context, permission string) (units []string, all bool, err error)
}

// Catalogue keeps the grantable permissions of the tenant in ctx
// (tenant 0 = installation catalogue).
type Catalogue interface {
	// Sync adds or relabels the declared permissions of module in the catalogue
	// of the tenant in ctx (tenant 0 = installation catalogue). It never removes.
	// A name owned by another module is errs.Conflict; a name that is not
	// <module>.<resource>.<action> with first segment module, or a Permission
	// whose Available excludes the realm in scope (TenantOnly at tenant 0,
	// InstallationOnly in a tenant; field available), is errs.Invalid, and
	// nothing of the call is written.
	Sync(ctx context.Context, module string, declared []Permission) (added int, err error)
	// Prune removes module's permissions not named in keep, with their grants.
	// keep == nil removes all of them. apply == false only counts. A name it
	// would remove that a module installed in the application declares now
	// (security.Declarations, whatever its Available) is errs.Conflict with the
	// provider's code <key>.catalogue.declared and one errs.Field{Path:
	// "permission"} naming the first such name in name order; nothing is
	// written and apply == false answers the same (ADR-23 R63.2).
	Prune(ctx context.Context, module string, keep []string, apply bool) (Pruned, error)
}

// Pruned counts what Prune removed, or would remove.
type Pruned struct {
	Permissions int64
	Grants      int64 // every grant (role or direct) that named a pruned permission
}

// Account is a credential-free account of one realm.
type Account struct {
	ID     scope.ActorID
	Name   string
	Email  string
	Active bool
	Owner  bool // owner standing in the tenant in scope (R43); always false in installation scope
}

// LinkPurpose is what a one-time account link completes.
type LinkPurpose string

const (
	LinkInvitation LinkPurpose = "invitation"
	LinkReset      LinkPurpose = "reset"
)

// Link is a one-time account link just issued. URL carries the secret: the
// caller shows it once to the person who asked and never stores, logs,
// audits or forwards it (ADR-23 R62.1).
type Link struct {
	Account scope.ActorID
	Purpose LinkPurpose
	URL     string    // absolute, on the realm's own host; "" after a revoke
	Expires time.Time // zero after a revoke
	Mailed  bool      // the provider handed it to a delivering mailer
}

// PendingLink is an unused, unexpired link, without its secret. Mailed is
// the Link.Mailed its issuing call returned, recorded at issue and never
// changed afterwards (ADR-23 R64.3 §4).
type PendingLink struct {
	Account  scope.ActorID
	Name     string
	Email    string
	Owner    bool
	Purpose  LinkPurpose
	IssuedAt time.Time
	Expires  time.Time
	Mailed   bool // the issuing call handed this link to a delivering mailer
}

// LinkRequest names one account's link of one purpose in the realm in scope.
// Revoke false issues a new link (every earlier unused one of that account
// and purpose stops working); Revoke true withdraws them: for an invitation
// the invited account is deleted with its grants and owner standing, for a
// reset only the links go.
type LinkRequest struct {
	Account scope.ActorID
	Purpose LinkPurpose
	Revoke  bool
}

// Invitation asks the provider for a new account in the realm in scope. The
// provider sends its own invitation; no password crosses the port.
//
//   - Owner false, Grant nil: an account holding no permission.
//   - Owner false, Grant [p…]: an account holding exactly p… on the whole
//     realm; every p must be in the realm's catalogue now, else errs.Invalid
//     (field grant) and nothing is written. Permissions synced later are not held.
//   - Owner true, Grant nil: owner standing in the tenant in scope, every
//     permission of its catalogue now and every one Sync adds later.
//   - Owner true with Grant: errs.Invalid (field grant); Owner true in
//     installation scope: errs.Invalid (field owner).
type Invitation struct {
	Name  string
	Email string
	Grant []string // permission names held directly by the new account
	Owner bool
}

// Accounts reads and invites the accounts of the realm in scope (tenant 0 =
// installation accounts) and issues their one-time links (ADR-23 R62). An
// invited account is reported with Active false until it accepts; its grants
// and owner standing are stored at Invite and take effect then. Invite of an
// email already in the realm is errs.Conflict and an invalid name or email
// errs.Invalid. A provider that cannot hold invited accounts answers
// errs.Unsupported to every Invitation and Link of the realm, before
// validating it and without writing anything, and an empty Pending.
//
// The port does not authorise: the caller has checked authz. A link is on
// the realm's own host; when none can be resolved Invite and Link answer
// errs.Unavailable and write nothing. Link answers errs.NotFound for an
// unknown account, errs.Conflict for an invitation of an account that is
// not invited or a reset of one that is not active, errs.Invalid (field
// purpose) for an unknown purpose and errs.RateLimited beyond three issues
// per account and purpose in 15 minutes; a revoke with nothing pending
// succeeds and writes nothing.
type Accounts interface {
	// Find omits unknown ids.
	Find(ctx context.Context, ids ...scope.ActorID) (map[scope.ActorID]Account, error)
	// ByEmail compares case-insensitively within the realm.
	ByEmail(ctx context.Context, email string) (Account, bool, error)
	// Invite creates the invited account and issues its first invitation
	// link (R59.2 semantics unchanged).
	Invite(ctx context.Context, inv Invitation) (Link, error)
	// Pending lists the realm's pending links of purpose, oldest first.
	Pending(ctx context.Context, purpose LinkPurpose) ([]PendingLink, error)
	// Link issues or revokes one account's link (LinkRequest).
	Link(ctx context.Context, req LinkRequest) (Link, error)
}
