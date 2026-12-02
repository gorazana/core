// access.go: ports implemented by Access.
//
// Contract                  Binding key                 Implemented by  Used by
// PermissionDefinition      (value)                     module owners   core/authz, providers
// PermissionChecker         PermissionCheckerBinding    Access          core/authz, adapters
// PermissionBatch           (optional, on PermissionCheckerBinding) Access  Notifications, reminder jobs via AllowsEach
// CurrentIdentity           CurrentIdentityBinding      Access          core workspace
// TenantAccounts            TenantAccountsBinding       Access          Tenancy
// TenantPermissionInstaller TenantPermissionsBinding    Access          Tenancy, module permission commands
// PermissionDirectory       PermissionDirectoryBinding  Access          Support
// LandlordAccounts          LandlordAccountsBinding     Access          Tenancy (tenant:create)
// MemberAccounts            MemberAccountsBinding       Access          Directory ("Give access"), modules with automatic accounts (InviteAutomatically)
// AccountPersonLinks        AccountPersonLinksBinding   Directory       Access (MemberAccounts, the users page); consumer-owned port of Access
package contracts

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Identity ranges preserve existing human IDs and keep synthetic identities
// disjoint. All valid identities fit a signed 64-bit database integer.
const (
	HumanIdentityMax    uint = 1 << 62
	ServiceIdentityBase uint = HumanIdentityMax + (1 << 61)
	MaxIdentityID       uint = (1 << 63) - 1
)

type IdentityKind string

const (
	IdentityUnknown IdentityKind = ""
	IdentityHuman   IdentityKind = "human"
	IdentitySupport IdentityKind = "support"
	IdentityService IdentityKind = "service"
)

func IdentityKindOf(id uint) IdentityKind {
	switch {
	case id > 0 && id <= HumanIdentityMax:
		return IdentityHuman
	case id > HumanIdentityMax && id < ServiceIdentityBase:
		return IdentitySupport
	case id >= ServiceIdentityBase && id <= MaxIdentityID:
		return IdentityService
	default:
		return IdentityUnknown
	}
}
func IsSupportIdentity(id uint) bool { return IdentityKindOf(id) == IdentitySupport }
func IsServiceIdentity(id uint) bool { return IdentityKindOf(id) == IdentityService }

// RolePresetDefinition is a startup-only suggestion, not an assigned role or grant.
// Permissions are explicit catalogue names; the organisation owns every role
// created from a preset and can change its title and grants independently.
type RolePresetDefinition struct {
	Key         string
	Permissions []string
}

// PermissionDefinition is declared by each owning module and aggregated at boot.
type PermissionDefinition struct {
	Name        string
	Module      string
	Description string
}

const PermissionCheckerBinding = "security.permission_checker"

// PermissionChecker is the persistence boundary used by Goravel Gate callbacks.
// Other modules use facades.Gate(ctx), without importing the auth module.
// A store failure is an error (errs.Unavailable when classified), never false.
type PermissionChecker interface {
	Allows(ctx context.Context, userID uint, permission string) (bool, error)
}

// LandlordPermissionCatalogue is an optional capability at
// PermissionCheckerBinding for identity providers with their own authorization
// storage. Seeding installs definitions without granting any permission. Every
// method addresses the landlord realm even if ctx contains a tenant scope.
// Core validates definition ownership and owner names before calling it.
type LandlordPermissionCatalogue interface {
	SeedLandlordPermissions(context.Context, []PermissionDefinition) error
	LandlordPermissionNames(context.Context) (map[string]bool, error)
	PrunableLandlordPermissions(context.Context, string) (PermissionPrune, error)
	PruneLandlordPermissions(context.Context, string) (PermissionPrune, error)
}

// TenantTransactionPermissionChecker is the optional form of PermissionChecker
// for an owner already holding a tenant transaction. It checks all supplied
// grants against the current active stored account through that transaction,
// without acquiring another connection or using a cached request decision.
type TenantTransactionPermissionChecker interface {
	AllowsInTenantTransaction(ctx context.Context, tx TenantTransaction, userID uint, permissions ...string) (bool, error)
}

// PermissionBatch is the optional batch form of PermissionChecker.Allows
// (PERF-F15a, PA-13), implemented by the PermissionCheckerBinding value:
// one permission for several users in a fixed number of reads. The map
// holds the answer for each user asked; a missing user is not allowed. An
// error is returned for the whole call, never as false.
type PermissionBatch interface {
	AllowsEach(ctx context.Context, users []uint, permission string) (map[uint]bool, error)
}

// AllowsEach checks permission for every distinct non-zero user through
// checker: one batch when checker implements PermissionBatch and more than
// one user is asked (retried per user when the batch fails), otherwise one
// Allows per user, which fills the checker's request cache. A user whose
// check fails is false and the first error is returned with the answers. A
// nil checker or no users give an empty map. The map is never nil.
func AllowsEach(ctx context.Context, checker PermissionChecker, users []uint, permission string) (map[uint]bool, error) {
	out := map[uint]bool{}
	seen := make(map[uint]bool, len(users))
	distinct := make([]uint, 0, len(users))
	for _, id := range users {
		if id != 0 && !seen[id] {
			seen[id] = true
			distinct = append(distinct, id)
		}
	}
	if checker == nil || len(distinct) == 0 {
		return out, nil
	}
	// One user keeps Allows, which fills the request's permission cache
	// where the checker has one.
	if batch, ok := checker.(PermissionBatch); ok && len(distinct) > 1 {
		if answers, err := batch.AllowsEach(ctx, distinct, permission); err == nil {
			for _, id := range distinct {
				out[id] = answers[id]
			}
			return out, nil
		}
	}
	var first error
	for _, id := range distinct {
		allowed, err := checker.Allows(ctx, id, permission)
		if err != nil {
			if first == nil {
				first = err
			}
			out[id] = false
			continue
		}
		out[id] = allowed
	}
	return out, first
}

const CurrentIdentityBinding = "security.current_identity"

// CurrentIdentity resolves the authenticated account in the trusted request realm.
// A store failure returns an error classified errs.Unavailable, never "not found",
// so an outage does not sign anyone out (PERF-F2).
type CurrentIdentity interface {
	UserID(context.Context) (uint, error)
}

var ErrTenantOwnerExists = errors.New("tenant owner has already been provisioned")
var ErrInvalidTenantOwner = errors.New("valid owner name, email and password of eight characters to 72 bytes are required")

// ErrTenantOwnerMissing reports a tenant whose owner was never provisioned.
var ErrTenantOwnerMissing = errors.New("tenant owner has not been provisioned")

var ErrTenantOwnerInvitationLimited = errors.New("too many owner invitations were requested")

const TenantAccountsBinding = "security.tenant_accounts"

// TenantOwnerInput creates a tenant's first explicitly privileged identity.
// Password is optional and plaintext only at this application boundary. An
// operator never chooses it (PWD-01): left empty, Access generates a temporary
// password, returns it once and the owner must choose their own when they
// first sign in. A Password given here (deployment seeding and tests, like
// AUTH_SEED_*) is the owner's own and is not flagged.
type TenantOwnerInput struct{ Name, Email, Password string }

// TenantOwnerSummary describes a tenant's provisioned owner for the platform
// tenant page. It never carries a credential.
type TenantOwnerSummary struct {
	ID                     uint
	Name, Email, Status    string
	PasswordChangeRequired bool
}

// TenantAccounts is implemented by access. Callers must authorize platform
// tenant management, resolve the tenant, retain its operation lock and carry
// its kernel scope for every call (exclusive for writes).
type TenantAccounts interface {
	// ProvisionOwner creates the owner and returns its ID and, when Access
	// generated it, the temporary password to show the operator once.
	ProvisionOwner(context.Context, TenantOwnerInput) (id uint, temporaryPassword string, err error)
	// ResetOwnerPassword gives the owner a new generated temporary password,
	// returned once; the owner's sessions end and they must choose their own
	// when they next sign in. ErrTenantOwnerMissing when there is no owner.
	ResetOwnerPassword(context.Context) (temporaryPassword string, err error)
	// Owner reports the provisioned owner, if any.
	Owner(context.Context) (TenantOwnerSummary, bool, error)
}

// TenantOwnerInvitations is an optional TenantAccounts capability. Callers
// authorize landlord management and retain the tenant's exclusive operation
// lock and resolved scope. Invitations never expose or email a password.
type TenantOwnerInvitations interface {
	InvitationsAvailable(context.Context) bool
	InviteOwner(context.Context, TenantOwnerInput) (uint, error)
}

// TenantPermissionsBinding resolves TenantPermissionInstaller. Access binds it.
const TenantPermissionsBinding = "security.tenant_permissions"

// ErrPermissionOutsideCatalogue rejects definitions that a tenant store must
// never hold, such as landlord platform permissions.
var ErrPermissionOutsideCatalogue = errors.New("permission is outside the tenant catalogue")

// TenantPermissionInstaller adds a module's tenant permission catalogue to the
// tenant in ctx's trusted kernel scope. Installing is idempotent. Granting adds
// the definitions to the tenant's provisioned owner role only, as the initial
// administrator receives registered permissions on the landlord; every other
// role still needs an explicit grant. Callers hold the tenant operation lock.
type TenantPermissionInstaller interface {
	Install(ctx context.Context, definitions []PermissionDefinition, grantOwner bool) (added int, err error)
	// InstallRegistered installs every tenant catalogue registered with
	// core/module TenantPermissions, under the same rules as Install. Tenancy
	// calls it when a tenant is created or its owner provisioned, and from
	// tenant:permissions.
	InstallRegistered(ctx context.Context, grantOwner bool) (added int, err error)
	// Prunable counts the permission rows one module owns in the tenant in
	// ctx and the role and user grants that name them. It changes nothing.
	Prunable(ctx context.Context, module string) (PermissionPrune, error)
	// Prune deletes those rows and grants in one transaction (module:purge).
	// Only that tenant and that module are touched; Access's own and
	// Tenancy's catalogues are refused. The caller holds the tenant's
	// exclusive operation lock.
	Prune(ctx context.Context, module string) (PermissionPrune, error)
}

// PermissionPrune counts the permission rows of one module in one realm (the
// landlord, or one tenant) and the grants that name them.
type PermissionPrune struct {
	Permissions int64
	RoleGrants  int64
	UserGrants  int64
}

// PermissionDirectoryBinding resolves PermissionDirectory. Access binds it.
const PermissionDirectoryBinding = "access.permission_directory"

// PermissionDirectory reads the tenant realm in ctx's trusted kernel scope:
// the permissions installed there and the active accounts that hold one
// (directly or through a role), for choosing grants and notice recipients.
// Callers hold the tenant operation lock.
type PermissionDirectory interface {
	Installed(ctx context.Context) ([]PermissionDefinition, error)
	Holders(ctx context.Context, permission string) ([]uint, error)
}

// LandlordAccountsBinding resolves the installed identity provider's landlord
// account ports. Consumers never depend on its package or database schema.
const LandlordAccountsBinding = "security.landlord_accounts"

// LandlordAccounts finds a landlord (platform) account for operator tools
// such as tenant:create, which run outside a request and need an owner.
type LandlordAccounts interface {
	// LandlordUserID returns the account with this e-mail address, or
	// ErrLandlordAccountNotFound.
	LandlordUserID(ctx context.Context, email string) (uint, error)
}

// LandlordAccount is the credential-free projection needed by tenant membership
// and administration. Status is explicit: providers normalize legacy defaults
// to "active"; consumers must not treat an empty or unknown status as active.
type LandlordAccount struct {
	ID                  uint
	Name, Email, Status string
}

// LandlordAccountDirectory is an additional capability of LandlordAccountsBinding.
// It always reads the landlord realm, regardless of ctx's tenant scope. Missing,
// deleted and zero IDs are omitted. Inactive accounts remain visible by their
// explicit status. Errors return no usable partial result. Batching avoids one
// storage lookup per membership and exposes no provider tables or credentials.
// Account IDs are stable and must never be reassigned to another person after
// deletion; consumers retain their own references for audit and preferences.
type LandlordAccountDirectory interface {
	LandlordAccountsByID(context.Context, []uint) (map[uint]LandlordAccount, error)
}

// IsSecurityBinding identifies the exact provider-neutral identity contracts.
// These are supplied by an installed package, never implicitly by core. A
// security.* prefix alone grants neither ownership nor availability.
func IsSecurityBinding(name string) bool {
	switch name {
	case LandlordAccountsBinding, TenantAccountsBinding, CurrentIdentityBinding,
		PermissionCheckerBinding, TenantPermissionsBinding:
		return true
	default:
		return false
	}
}

var ErrLandlordAccountNotFound = errors.New("no landlord account has this e-mail address")

// ExternalIdentities is Access's trusted internal SSO port. The caller verifies
// OIDC and supplies policy from the provider in this exact resolved realm.
const ExternalIdentitiesBinding = "access.external_identities"

var ErrExternalIdentity = errors.New("external identity rejected")
var ErrSSORequired = errors.New("SSO is required")

type VerifiedExternalIdentity struct {
	Subject, Email, Name string
	EmailVerified        bool
}
type ExternalProviderPolicy struct {
	ProviderID, ProviderLabel string
	AllowedDomains            []string
	CreateAccounts            bool
	DefaultRoleID             uint
}
type ExternalSignIn struct {
	UserID     uint
	PendingMFA bool
	Linked     bool
	Created    bool
}
type ExternalLink struct {
	ProviderID, ProviderLabel, Subject string
	UserID                             uint
	CreatedAt                          string
}
type ExternalAccount struct {
	ID          uint
	Name, Email string
}
type ExternalRole struct {
	ID   uint
	Name string
}
type SSOPolicy struct {
	Required         bool
	BreakGlassUserID uint
}
type ExternalIdentities interface {
	SignIn(context.Context, VerifiedExternalIdentity, ExternalProviderPolicy) (ExternalSignIn, error)
	Links(context.Context, uint) ([]ExternalLink, error)
	Unlink(context.Context, string, string) error
	BreakGlassAccounts(context.Context) ([]ExternalAccount, error)
	Roles(context.Context) ([]ExternalRole, error)
	ValidateRole(context.Context, uint) error
	Policy(context.Context) (SSOPolicy, error)
	// enabledProviders comes from SSO's current-realm provider store, never input.
	ConfigurePolicy(context.Context, SSOPolicy, int) error
	CheckProviderDisable(context.Context, int) error
	// Privacy callers authorize their job before using these internal methods.
	ExportLinks(context.Context, uint) ([]ExternalLink, error)
	EraseLinks(context.Context, uint) error
}

// SignInOptions supplies optional, safe current-realm login metadata.
const SignInOptionsBinding = "access.sign_in_options"

type SignInOption struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}
type SignInOptions interface {
	Options(context.Context) ([]SignInOption, error)
}

// MemberAccountsBinding resolves MemberAccounts. Access binds it.
const MemberAccountsBinding = "access.member_accounts"

// MemberAccountLinkPermission is Access's permission that linking an
// existing account to a person needs, with the account inside the actor's
// authority (MemberAccounts.CanManageAccount).
const MemberAccountLinkPermission = "access.users.update"

// MemberAccountsPermission is Access's user-management permission that
// creating an account for a person needs. A caller checks it (by name, with
// its own Gate) before calling InviteMember, and InviteMember checks it
// again for MemberInvite.Actor.
const MemberAccountsPermission = "access.users.invite"

// Account statuses reported by MemberAccounts.
const (
	MemberAccountActive   = "active"
	MemberAccountInactive = "inactive"
	MemberAccountInvited  = "invited"
)

// MemberInvite asks Access to create a sign-in account for a person of the
// tenant in ctx and to send it the emailed invitation, in which its owner
// chooses a password. Nobody sets or sees that password.
//
//   - Email is required; Name is the account's display name (required).
//   - Locale ("en", "fr") is the language of the invitation email; empty
//     uses the request's.
//   - PersonID is the Directory person the account is for. When it is set
//     and Directory is installed, the account is linked to that person in
//     the same call (AccountPersonLinks).
//   - RoleKeys are role machine names ("member"); each must exist and be
//     a role Actor may give (Access's administration rules).
//   - Actor is the account that asks; it must hold MemberAccountsPermission.
type MemberInvite struct {
	Email    string
	Name     string
	Locale   string
	PersonID string
	RoleKeys []string
	Actor    uint
}

// MemberAccount is a tenant account as MemberAccounts reports it. It never
// carries a credential.
type MemberAccount struct {
	ID     uint
	Name   string
	Email  string
	Status string
}

// MemberInvitation is what InviteMember did: the account, and whether the
// invitation email was handed to a configured mail delivery. Sent is false
// when no delivery is configured, the person's email limit was reached or
// issuing the link failed: the account and its link are kept, and the
// invitation can be resent from the users page.
type MemberInvitation struct {
	AccountID uint
	Sent      bool
}

// MemberRole is a role an actor may give: Key is the machine name, Label
// the tenant's title for it.
type MemberRole struct {
	Key         string
	Label       string
	Description string
}

var (
	// ErrMemberInviteForbidden: the actor lacks MemberAccountsPermission,
	// or asked for a role it may not give.
	ErrMemberInviteForbidden = errors.New("the actor may not create this account")
	// ErrMemberInviteInvalid: a missing or malformed email or name, or an
	// unknown role.
	ErrMemberInviteInvalid = errors.New("a valid email, name and known roles are required")
	// ErrMemberInviteConflict: this person was already given an account with
	// other details (another email, name, language or roles). Nothing changed.
	ErrMemberInviteConflict = errors.New("this person was already invited with other details")
	// ErrMemberEmailTaken: another account already uses the email. The
	// error is a *MemberEmailTakenError that names that account. It is never
	// linked automatically: an administrator links it explicitly.
	ErrMemberEmailTaken = errors.New("another account already uses this email")
	// ErrMemberPersonLinked: the person is already linked to another account.
	ErrMemberPersonLinked = errors.New("the person is already linked to another account")
	// ErrMemberAccountLinked: the account is already linked to another person.
	ErrMemberAccountLinked = errors.New("the account is already linked to another person")
	// ErrMemberPersonMissing: no person of the tenant has this ID.
	ErrMemberPersonMissing = errors.New("no person has this ID")
	// ErrMemberLinksUnavailable: a person was named but no module links
	// accounts to people (Directory is not installed).
	ErrMemberLinksUnavailable = errors.New("accounts cannot be linked to people here")
)

// MemberEmailTakenError is ErrMemberEmailTaken with the account that holds
// the email, so the caller can offer to link it instead.
type MemberEmailTakenError struct {
	Email     string
	AccountID uint
}

func (e *MemberEmailTakenError) Error() string {
	return fmt.Sprintf("%s: %s (account %d)", ErrMemberEmailTaken, e.Email, e.AccountID)
}

func (e *MemberEmailTakenError) Is(target error) bool { return target == ErrMemberEmailTaken }

// MemberAccounts creates and reads tenant accounts for people, in the tenant
// of ctx's trusted kernel scope (it refuses outside a tenant).
//
// InviteMember is idempotent on PersonID: a repeat of the same request
// (email, name, language and roles compared as a whole) returns the same
// account, sends no second email and repairs a missing link, provided the
// actor may still manage that account and its email is still the one
// recorded; otherwise, and for a different request for the same person, it
// is ErrMemberInviteConflict. Locale must be one of the configured locales. Without PersonID
// every call creates an account. An email already used by another account
// is a *MemberEmailTakenError, never a silent link. The account is created
// invited (it cannot sign in until its owner accepts the emailed link and
// chooses a password), with the roles asked, and the creation, the
// invitation and the link are audited.
//
// AccountOf and AccountByEmail read one account (found=false when there is
// none); GrantableRoles lists the roles actor may give. These reads check no
// permission: callers authorize their own operation.
//
// CanManageAccount reports whether actor may link that account to a person:
// actor holds MemberAccountLinkPermission, the account is inside the
// actor's authority (Access's administration rules) and it is not the
// actor's own account (an administrator links that). Every path that links
// an existing account asks it first.
type MemberAccounts interface {
	InviteMember(ctx context.Context, invite MemberInvite) (MemberInvitation, error)
	CanManageAccount(ctx context.Context, actor, accountID uint) (bool, error)
	AccountOf(ctx context.Context, accountID uint) (account MemberAccount, found bool, err error)
	AccountByEmail(ctx context.Context, email string) (account MemberAccount, found bool, err error)
	GrantableRoles(ctx context.Context, actor uint) ([]MemberRole, error)
}

// AccountPersonLinksBinding resolves AccountPersonLinks. Directory binds it;
// Access consumes it and degrades (no person links) when it is absent.
const AccountPersonLinksBinding = "directory.account_links"

// AccountPersonLink links one account to one person.
type AccountPersonLink struct {
	PersonID  string
	AccountID uint
	// Actor is the account recorded as the author (0 for a system job).
	Actor uint
}

// AccountPersonLinks is a trusted capability, implemented by the module that
// keeps people (Directory), for the tenant of ctx's kernel scope: it checks no
// viewer permission, so callers authorize their own operation. A person has
// at most one account and an account at most one person.
//
//   - PersonOf returns the person linked to the account ("" when none);
//     PeopleOf does the same for many accounts (a missing key: none).
//   - AccountOfPerson returns the account linked to the person (0 when none)
//     or ErrMemberPersonMissing.
//   - LinkAccount links them; linking the same pair again is a no-op. It
//     refuses with ErrMemberPersonLinked, ErrMemberAccountLinked or
//     ErrMemberPersonMissing, changing nothing, and is audited.
//   - UnlinkAccount forgets the account's person, if any (Access calls it
//     when it deletes or erases the account); idempotent and audited.
//
// A link to an account that no longer exists counts as no link.
type AccountPersonLinks interface {
	PersonOf(ctx context.Context, accountID uint) (string, error)
	PeopleOf(ctx context.Context, accountIDs []uint) (map[uint]string, error)
	AccountOfPerson(ctx context.Context, personID string) (uint, error)
	LinkAccount(ctx context.Context, link AccountPersonLink) error
	UnlinkAccount(ctx context.Context, accountID, actor uint) error
}

// Automatic accounts per kind of person.
//
// A module that creates people (workers, participants, contacts) may offer
// to give each new person with an email a sign-in account. The offer is
// opt-in per organisation and per kind of person, through two tenant
// settings the module declares with AutoAccountSettings (core/module
// AutoAccounts registers them):
//
//	<module>.accounts.auto[_<kind>]   bool, default false
//	<module>.accounts.roles[_<kind>]  role machine names, comma separated
//
// After writing the person, the module calls InviteAutomatically (or
// core/module.InviteAutomatically, which resolves the ports). The module
// never imports Access, and an email already used by an account is reported
// (ErrMemberEmailTaken), never linked: linking stays an explicit choice.

// AutoAccountKeys returns the two setting keys of one kind ("" for a module
// with a single kind of person).
func AutoAccountKeys(module, kind string) (auto, roles string) {
	suffix := ""
	if kind = strings.TrimSpace(kind); kind != "" {
		suffix = "_" + kind
	}
	return module + ".accounts.auto" + suffix, module + ".accounts.roles" + suffix
}

var autoRoleKey = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,99}$`)

// NormaliseRoleKeys validates a comma-separated list of role machine names
// and returns it trimmed, lower-cased, deduplicated and sorted.
func NormaliseRoleKeys(value string) (string, error) {
	keys := ParseRoleKeys(value)
	for _, key := range keys {
		if !autoRoleKey.MatchString(key) {
			return "", fmt.Errorf("invalid role %q", key)
		}
	}
	if len(keys) > 20 {
		return "", errors.New("at most 20 roles")
	}
	return strings.Join(keys, ","), nil
}

// ParseRoleKeys splits a comma-separated list of role machine names
// (trimmed, lower-cased, deduplicated, sorted; empty entries dropped).
func ParseRoleKeys(value string) []string {
	out := []string{}
	for _, part := range strings.Split(value, ",") {
		if part = strings.ToLower(strings.TrimSpace(part)); part != "" && !slices.Contains(out, part) {
			out = append(out, part)
		}
	}
	slices.Sort(out)
	return out
}

// AutoAccountSettings declares the two tenant settings of one kind of person
// (see AutoAccountKeys). Both default to off and no roles.
func AutoAccountSettings(module, kind string) []SettingDefinition {
	auto, roles := AutoAccountKeys(module, kind)
	return []SettingDefinition{
		{Key: auto, Type: SettingBool, Default: "false", Scopes: []string{SettingTenant}, Update: MemberAccountsPermission},
		{Key: roles, Type: SettingString, Default: "", Max: 500, Scopes: []string{SettingTenant}, Update: MemberAccountsPermission, Normalise: NormaliseRoleKeys},
	}
}

// AutoAccount is one new person a module may give an account to.
type AutoAccount struct {
	Module   string
	Kind     string
	PersonID string
	Email    string
	Name     string
	Locale   string
	// Actor is the account whose action created the person; it must hold
	// MemberAccountsPermission (a system job, actor 0, never invites).
	Actor uint
}

// AutoAccountResult is what InviteAutomatically did. Invited is false when
// nothing was asked of Access. SkippedRoles are the setting's roles the
// creating actor may not give: they were left out (the caller logs them).
type AutoAccountResult struct {
	Invited      bool
	Invitation   MemberInvitation
	SkippedRoles []string
}

// InviteAutomatically invites the person when the organisation turned the
// kind's automatic accounts on: Invited=false with a nil error when the
// setting is off or unreadable, the email is empty, or accounts or settings
// is nil. Otherwise it is MemberAccounts.InviteMember with the setting's
// roles that the actor may give (GrantableRoles); the others are reported in
// SkippedRoles, never given. A module must not fail its own write on the
// error: it reports it (for example ErrMemberEmailTaken, to be linked by an
// administrator).
func InviteAutomatically(ctx context.Context, settings SettingsReader, accounts MemberAccounts, a AutoAccount) (AutoAccountResult, error) {
	if settings == nil || accounts == nil || strings.TrimSpace(a.Email) == "" || strings.TrimSpace(a.PersonID) == "" {
		return AutoAccountResult{}, nil
	}
	autoKey, rolesKey := AutoAccountKeys(a.Module, a.Kind)
	on, err := settings.Effective(ctx, autoKey)
	if err != nil {
		return AutoAccountResult{}, nil
	}
	if enabled, perr := strconv.ParseBool(strings.TrimSpace(on.Value)); perr != nil || !enabled {
		return AutoAccountResult{}, nil
	}
	roles := ""
	if v, err := settings.Effective(ctx, rolesKey); err == nil {
		roles = v.Value
	}
	var given, skipped []string
	if wanted := ParseRoleKeys(roles); len(wanted) > 0 {
		grantable, err := accounts.GrantableRoles(ctx, a.Actor)
		if err != nil {
			return AutoAccountResult{}, err
		}
		allowed := map[string]bool{}
		for _, r := range grantable {
			allowed[r.Key] = true
		}
		for _, key := range wanted {
			if allowed[key] {
				given = append(given, key)
			} else {
				skipped = append(skipped, key)
			}
		}
	}
	invitation, err := accounts.InviteMember(ctx, MemberInvite{Email: a.Email, Name: a.Name, Locale: a.Locale, PersonID: a.PersonID, RoleKeys: given, Actor: a.Actor})
	if err != nil {
		return AutoAccountResult{SkippedRoles: skipped}, err
	}
	return AutoAccountResult{Invited: true, Invitation: invitation, SkippedRoles: skipped}, nil
}
