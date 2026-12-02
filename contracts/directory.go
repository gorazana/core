// directory.go: people and organisation units, implemented by Directory.
//
// Contract                   Binding key              Implemented by  Used by
// PeopleDirectory            PeopleDirectoryBinding   Directory       modules that reference people by ID, pickers, recipients
// OrganisationExists         PeopleDirectoryBinding   Directory       optional; trusted internal organisation ID validation
// OrganisationDirectory      PeopleDirectoryBinding   Directory       optional; organisations, sites and dated unit scope
// StaffingDirectory          PeopleDirectoryBinding   Directory       optional; Messages, Calendar, Workflow audience/assignee pickers
// DirectoryAudienceResolver  PeopleDirectoryBinding   Directory       optional; trusted resolution of stored audience choices
// DirectoryWrites            DirectoryWritesBinding   Directory       optional; imports, payers, suppliers and conversions that create people or organisations
// DirectorySelfIdentity      PeopleDirectoryBinding   Directory       optional; Pipelines, People, Participants ("my own" pages and rules)
// DirectoryPersonLookup      PeopleDirectoryBinding   Directory       optional; trusted "person exists" (Participants automatic conversions)
// DirectoryPersonSearch      PeopleDirectoryBinding   Directory       optional; pickers and duplicate checks that must tell namesakes apart
// DirectoryTeamRoster        PeopleDirectoryBinding   Directory       optional; Participants (group holders: team owners)
// DirectoryExternalOrganisations PeopleDirectoryBinding Directory     optional; Receivables (organisation payers written by Fees)
// DirectoryPersonErasure     DirectoryWritesBinding   Directory       optional; Pipelines (anonymise), any module holding or erasing a person it created
// DirectoryTeamWrites        DirectoryWritesBinding   Directory       optional; Participants (groups as teams, dated members)
//
// The optional capabilities are type assertions on the value bound at their
// binding key (the PeopleDirectory value, or the DirectoryWrites value);
// consumers degrade when they are absent.
//
// A person's photo has no port here: Directory's read source
// "directory.people" (ReadSourceRegistry) carries the media field "photo"
// and implements SourceMedia, with Directory's own viewer rule.
//
// A person is separate from any sign-in account; Directory links them only
// through Access (WorkspaceActors). Unit membership labels never grant
// permissions: Access stays the only authority.
package contracts

import (
	"context"
	"errors"
)

const (
	PeopleDirectoryBinding = "directory.people"
	DirectoryWritesBinding = "directory.writes"
)

// DirectoryUnit is a unit a person belongs to, with the membership label.
type DirectoryUnit struct {
	ID    string
	Name  string
	Kind  string
	Label string
}

// DirectoryPerson is a person as one viewer may see them: Fields holds only
// the values that viewer may see.
type DirectoryPerson struct {
	ID        string
	Name      string
	Title     string
	AccountID uint
	Units     []DirectoryUnit
	Fields    map[string]string
}

// DirectoryRegister is the optional list projection, with uniformly visible
// field keys and values. It never exposes fields visible only to oneself.
type DirectoryRegister interface {
	RegisterFields(ctx context.Context, viewer uint, ids []string) (columns []string, rows map[string]map[string]string, err error)
}

// PeopleDirectory answers for the tenant in the context. Every call that
// returns people checks the viewer's permission to view the directory.
type PeopleDirectory interface {
	Search(ctx context.Context, viewer uint, query string, limit int) ([]DirectoryPerson, error)
	Resolve(ctx context.Context, viewer uint, ids []string) ([]DirectoryPerson, error)
	// UnitAccounts returns the linked account IDs of the people in the units
	// and their sub-units (for recipients and audiences).
	UnitAccounts(ctx context.Context, unitIDs []string) ([]uint, error)
	// Units lists the units (name and kind) for pickers; the viewer needs
	// the directory's permission to view units.
	Units(ctx context.Context, viewer uint) ([]DirectoryUnit, error)
}

// OrganisationDirectory is an optional additive capability at
// PeopleDirectoryBinding. Consumers may resolve/assert it when installed;
// existing PeopleDirectory implementations need not implement organisation.
// All reads require directory.units.view for viewer. Dates are civil YYYY-MM-DD;
// an empty date selects today UTC. Active bounds are inclusive and descriptive.
type OrganisationDirectory interface {
	PeopleDirectory
	Organisations(context.Context, uint) ([]DirectoryOrganisation, error)
	Sites(context.Context, uint) ([]DirectorySite, error)
	UnitOrganisation(context.Context, uint, string, string) (DirectoryUnitOrganisation, error)
}

type DirectoryOrganisation struct {
	ID, Name, RegistrationID, TaxID, CountryCode, RegisteredAddress, CurrencyCode, ParentID string
	ActiveFrom, ActiveTo                                                                    string
}
type DirectorySite struct {
	ID, Name, Address, TimeZone, OrganisationID, CalendarID string
	ActiveFrom, ActiveTo                                    string
}
type DirectoryUnitOrganisation struct{ UnitID, OrganisationID, SiteID, EffectiveFrom string }

// DirectoryScopeKind is a neutral place or membership audience kind.
type DirectoryScopeKind string

const (
	DirectoryTenant            DirectoryScopeKind = "tenant"
	DirectoryOrganisationScope DirectoryScopeKind = "organisation"
	DirectorySiteScope         DirectoryScopeKind = "site"
	DirectoryDepartment        DirectoryScopeKind = "department"
	DirectoryTeamScope         DirectoryScopeKind = "team"
)

type DirectoryScope struct {
	Kind DirectoryScopeKind
	ID   string
}
type DirectoryTeam struct{ ID, Name, Description, Visibility string }
type DirectoryPosition struct {
	ID, PersonID, Title  string
	Scope                DirectoryScope
	ActiveFrom, ActiveTo string
	Primary              bool
}
type DirectoryUnitScope struct {
	UnitID, OrganisationID, SiteID, EffectiveFrom, ParentID string
	Scope                                                   DirectoryScope
}

// StaffingDirectory is optional at PeopleDirectoryBinding. Viewer reads enforce
// Directory abilities and members-only team visibility. Dates are explicit civil
// YYYY-MM-DD (empty means today UTC), inclusive. Results are deduplicated/bounded.
// PeopleIn selects effective memberships/positions HELD in scope or descendants;
// covering ancestor positions never confer narrower audience membership.
// PositionHolders matches trimmed case-insensitive exact titles; covering=true
// explicitly includes ancestors. Team is not a position scope.
type StaffingDirectory interface {
	OrganisationDirectory
	Teams(context.Context, uint, string) ([]DirectoryTeam, error)
	UnitScope(context.Context, uint, string, string) (DirectoryUnitScope, error)
	PositionsOf(context.Context, uint, string, string) ([]DirectoryPosition, error)
	PeopleIn(context.Context, uint, DirectoryScope, string) ([]DirectoryPerson, error)
	TeamMembers(context.Context, uint, string, string) ([]DirectoryPerson, error)
	PositionHolders(context.Context, uint, DirectoryScope, string, string, bool) ([]DirectoryPerson, error)
}

// DirectoryAudienceIdentity contains only trusted routing identities, never fields.
type DirectoryAudienceIdentity struct {
	PersonID  string
	AccountID uint
}

// DirectoryAudienceResolver is a trusted tenant-service capability, NOT a viewer
// projection or viewer=0 bypass. Callers must authorize their own operations and
// validate choices through StaffingDirectory before persisting them. Background
// jobs may resolve only those stored choices with a trusted kernel scope context.
// It returns at most 10,000 deduplicated people or an error; never partial results.
type DirectoryAudienceResolver interface {
	AudienceMembers(context.Context, DirectoryScope, string) ([]DirectoryAudienceIdentity, error)
	AudiencePositionHolders(context.Context, DirectoryScope, string, string, bool) ([]DirectoryAudienceIdentity, error)
}

// DirectoryScopeChoice is a viewer-authorized membership audience for a picker.
type DirectoryScopeChoice struct {
	Scope DirectoryScope
	Name  string
}

// DirectoryScopeChoices composes the optional viewer projections. A forbidden
// projection contributes no choices; validating a submitted choice against this
// list therefore fails closed, including for members-only teams.
func DirectoryScopeChoices(ctx context.Context, p PeopleDirectory, viewer uint, date string) []DirectoryScopeChoice {
	d, ok := p.(StaffingDirectory)
	if !ok {
		return nil
	}
	out := []DirectoryScopeChoice{}
	if rows, err := d.Organisations(ctx, viewer); err == nil {
		for _, r := range rows {
			out = append(out, DirectoryScopeChoice{Scope: DirectoryScope{Kind: DirectoryOrganisationScope, ID: r.ID}, Name: r.Name})
		}
	}
	if rows, err := d.Sites(ctx, viewer); err == nil {
		for _, r := range rows {
			out = append(out, DirectoryScopeChoice{Scope: DirectoryScope{Kind: DirectorySiteScope, ID: r.ID}, Name: r.Name})
		}
	}
	if rows, err := d.Teams(ctx, viewer, date); err == nil {
		for _, r := range rows {
			out = append(out, DirectoryScopeChoice{Scope: DirectoryScope{Kind: DirectoryTeamScope, ID: r.ID}, Name: r.Name})
		}
	}
	return out
}

// DirectorySelfIdentity is an optional PeopleDirectory capability. It resolves
// only the current authenticated subject in the trusted tenant request, without
// granting directory browsing. Missing/ambiguous links fail closed. Implementors
// must resolve CurrentIdentity internally; callers cannot nominate an account.
//
// When the signed-in account simply has no person linked to it, Self returns
// an error for which errors.Is(err, ErrDirectoryNoLinkedPerson) holds. Any
// other error means the lookup itself failed or was refused.
type DirectorySelfIdentity interface {
	Self(context.Context) (DirectoryAudienceIdentity, error)
}

// ErrDirectoryNoLinkedPerson: the account has no Directory person linked to
// it. It is an ordinary answer ("no person of their own"), not a failure.
var ErrDirectoryNoLinkedPerson = errors.New("directory: no person is linked to this account")

// DirectoryPersonLookup is an optional trusted capability at
// PeopleDirectoryBinding, like DirectoryAudienceResolver: it takes no viewer
// and checks no permission, and needs a trusted kernel scope in the context.
// PersonExists reports whether the ID names a person of that tenant. It is
// true for every person of the tenant, including one a given user may not
// view: Directory hides people by permission, not by person, so existence
// inside the tenant is not a per-viewer secret, and a job without a viewer
// (actor 0) must be able to validate a stored ID. A malformed ID, another
// tenant's person and a deleted person are all false with a nil error.
// Callers authorize their own operation and must not relay the answer to a
// user who may not view the directory (it would become an ID oracle).
type DirectoryPersonLookup interface {
	PersonExists(ctx context.Context, personID string) (bool, error)
}

// OrganisationExists is an optional trusted capability on PeopleDirectoryBinding.
// It answers only in the current tenant scope, without requiring a viewer grant.
// Consumers must authorize their own writes before using this validation.
type OrganisationExists interface {
	OrganisationExists(ctx context.Context, organisationID string) (bool, error)
}

// DirectoryPersonMatch is a search result with what tells two people of the
// same name apart. Units is filled when the viewer may view units. Number is
// Directory's short printed reference of the person (the "person number" of
// its documents). AccountEmail is the linked sign-in address, only for a
// viewer who may see it (directory.people.update, or the person). Summary is
// a ready second line built from the job title, units, an email the viewer
// may see and the number, in that order; it holds nothing the other fields
// do not.
type DirectoryPersonMatch struct {
	DirectoryPerson
	Number       string
	AccountEmail string
	Summary      string
}

// DirectoryPersonSearch is an optional viewer capability at
// PeopleDirectoryBinding: PeopleDirectory.Search with the same permission
// (directory.people.view), field visibility, matching and limit (20 when
// out of 1..50), returning DirectoryPersonMatch. Search itself is unchanged.
type DirectoryPersonSearch interface {
	SearchDetailed(ctx context.Context, viewer uint, query string, limit int) ([]DirectoryPersonMatch, error)
}

// DirectoryPersonPageSearch is an optional bounded continuation of the
// permission-trimmed detailed search. more indicates another page exists.
type DirectoryPersonPageSearch interface {
	SearchDetailedPage(ctx context.Context, viewer uint, query string, page, limit int) (rows []DirectoryPersonMatch, more bool, err error)
}

// DirectoryTeamRoster is an optional capability at PeopleDirectoryBinding
// that completes StaffingDirectory (Teams, TeamMembers) and
// DirectoryAudienceResolver (AudienceMembers) with a team's owners: the
// people who hold the team. TeamOwners is the viewer projection: it applies
// directory.units.view, directory.people.view, members-only team visibility
// and field visibility. AudienceTeamOwners is the trusted form (routing
// identities only, kernel scope required, no viewer), for "my groups" rules
// and jobs; callers authorize their own operation.
type DirectoryTeamRoster interface {
	TeamOwners(ctx context.Context, viewer uint, teamID string) ([]DirectoryPerson, error)
	AudienceTeamOwners(ctx context.Context, teamID string) ([]DirectoryAudienceIdentity, error)
}

// DirectoryExternalOrganisations is an optional viewer capability at
// PeopleDirectoryBinding: reads of the external organisations (suppliers,
// payers, partners) that DirectoryWrites keeps with the kind
// DirectoryKindExternalOrganisation, outside the tenant's own structure.
// The rule is OrganisationDirectory's: the viewer needs directory.units.view
// in the tenant of ctx (an error otherwise, never a partial
// answer). An external organisation fills ID, Name, RegistrationID, TaxID,
// CountryCode and RegisteredAddress (its address); it has no parent,
// currency or active dates.
//
// ExternalOrganisations returns the named ones in the order asked, once
// each; unknown, malformed or other tenants' IDs are left out. At most
// DirectoryExternalOrganisationsMax IDs (an error above, not truncation).
// SearchExternalOrganisations matches the name, registration ID or tax ID
// (case-insensitive substring; an empty query lists all; at most 100
// characters), ordered by name, limit 20 when out of 1..50.
type DirectoryExternalOrganisations interface {
	ExternalOrganisations(ctx context.Context, viewer uint, ids []string) ([]DirectoryOrganisation, error)
	SearchExternalOrganisations(ctx context.Context, viewer uint, query string, limit int) ([]DirectoryOrganisation, error)
}

// DirectoryExternalOrganisationsMax bounds one ExternalOrganisations call.
const DirectoryExternalOrganisationsMax = 500

// DirectoryWriteRef is the caller's reference for a write: its module key and
// its own record reference ("participants", "import:2026-09:row-12"). It is
// the idempotency key of DirectoryWrites: Directory remembers which person or
// organisation each reference created, per tenant.
type DirectoryWriteRef struct {
	Module string
	Ref    string
}

// Contact point keys: Directory's built-in person fields. An organisation
// has only an address (its registered address).
const (
	DirectoryContactEmail   = "email"
	DirectoryContactPhone   = "phone"
	DirectoryContactMobile  = "mobile"
	DirectoryContactAddress = "address"
)

// Kinds of record a write reference can name. An organisation is part of
// the tenant's own structure (entities, with sites and units); an external
// organisation is a party it deals with (a supplier, a corporate fee payer,
// a partner), outside that structure.
const (
	DirectoryKindPerson               = "person"
	DirectoryKindOrganisation         = "organisation"
	DirectoryKindExternalOrganisation = "external_organisation"
	// DirectoryKindTeam is a team written through DirectoryTeamWrites.
	DirectoryKindTeam = "team"
)

var (
	// ErrDirectoryRefConflict: the reference already names another record
	// (another kind, or another ID than the one given).
	ErrDirectoryRefConflict = errors.New("directory: the write reference names another record")
	// ErrDirectoryContactUnsupported: the contact point does not exist for
	// that kind of record.
	ErrDirectoryContactUnsupported = errors.New("directory: unsupported contact point")
	// ErrDirectoryMembershipOverlap: AddTeamMember refused, changing
	// nothing, because the interval overlaps two or more existing
	// memberships of that person in the team (end or correct them first).
	ErrDirectoryMembershipOverlap = errors.New("directory: the interval overlaps several memberships")
	// ErrDirectoryPersonShared: ErasePerson refused because the person is not
	// the caller's alone (see DirectoryPersonErasure).
	ErrDirectoryPersonShared = errors.New("directory: the person is referenced elsewhere")
)

// DirectoryPersonWrite creates or updates a person. With PersonID empty, the
// reference decides: a known reference updates its person, a new one
// creates a person. With PersonID set, that person is updated and the
// reference is recorded for it. Name fields and Title are written as given
// (send the full name); Contacts holds only the points to change, and an
// empty value clears one.
type DirectoryPersonWrite struct {
	Ref        DirectoryWriteRef
	PersonID   string
	FirstName  string
	MiddleName string
	LastName   string
	Title      string
	Contacts   map[string]string
	// Actor is the account recorded as the author (0 for a system job).
	Actor uint
}

// DirectoryOrganisationWrite creates or updates an organisation, with the
// same reference rules as DirectoryPersonWrite. Kind is
// DirectoryKindOrganisation (the tenant's own structure) or
// DirectoryKindExternalOrganisation (suppliers, payers, partners; no
// structure, contact points email, phone and address). CountryCode and
// CurrencyCode are ISO codes checked against Reference when it is installed.
type DirectoryOrganisationWrite struct {
	Ref               DirectoryWriteRef
	Kind              string
	OrganisationID    string
	Name              string
	RegistrationID    string
	TaxID             string
	CountryCode       string
	CurrencyCode      string
	RegisteredAddress string
	// Contacts are an external organisation's contact points (email, phone,
	// address); an empty value clears one.
	Contacts map[string]string
	Actor    uint
}

// DirectoryContactWrite sets contact points of an existing record. Ref names
// the caller (its module and own reference) for the audit trail.
type DirectoryContactWrite struct {
	Ref      DirectoryWriteRef
	Kind     string
	ID       string
	Contacts map[string]string
	Actor    uint
}

// DirectoryWriteResult is the record a write created or updated.
type DirectoryWriteResult struct {
	ID      string
	Created bool
}

// DirectoryWrites is a trusted tenant-service capability at
// DirectoryWritesBinding, like DirectoryAudienceResolver: it checks no
// viewer permission. Callers authorize their own operation (an import, a
// conversion confirmed by an officer) before writing. Every write is audited
// with the calling module and reference. Values are validated
// as Directory's own forms validate them. A write and its reference commit
// together, so a repeated or concurrent write with the same reference never
// creates a second record.
type DirectoryWrites interface {
	WritePerson(context.Context, DirectoryPersonWrite) (DirectoryWriteResult, error)
	WriteOrganisation(context.Context, DirectoryOrganisationWrite) (DirectoryWriteResult, error)
	SetContactPoints(context.Context, DirectoryContactWrite) error
	// LookupRef returns the record a reference names, if any.
	LookupRef(ctx context.Context, ref DirectoryWriteRef) (kind, id string, found bool, err error)
}

// DirectoryPersonHold names an existing person a module keeps a record
// about (a participant, a worker, a payer) without writing the person.
type DirectoryPersonHold struct {
	Ref      DirectoryWriteRef
	PersonID string
	Actor    uint
}

// DirectoryPersonErase asks to erase the person Ref created.
type DirectoryPersonErase struct {
	Ref   DirectoryWriteRef
	Actor uint
}

// DirectoryPersonErasure is an optional trusted capability on the value
// bound at DirectoryWritesBinding (assert it on DirectoryWrites). Like
// DirectoryWrites it checks no viewer permission; every call is audited
// with the calling module and reference.
//
// The write references are the register of who relies on a person:
//   - WritePerson records the caller's reference, and remembers whether
//     that write created the person;
//   - HoldPerson records a reference to an existing person without changing
//     the person (idempotent; ErrDirectoryRefConflict when the reference
//     already names another record). A module that keys its own records by
//     a person it did not create calls it, so nobody erases that person
//     under it;
//   - ReleaseRef forgets the caller's reference (idempotent) when its own
//     record is gone.
//
// ErasePerson removes the person the reference created, with their values,
// memberships, positions, team ownership and photo, and forgets the
// reference. It returns erased=false with a nil error when the reference
// names no record any more (already erased: a repeat is safe). It refuses
// with ErrDirectoryPersonShared, changing nothing, when
//   - the reference did not create the person (it was attached to an
//     existing one, by WritePerson with PersonID or by HoldPerson), or
//   - any other reference, of any module, names the person, or
//   - the person is linked to a sign-in account.
//
// A reference to another kind of record is ErrDirectoryRefConflict.
//
// ErasePerson knows only the write references: Directory cannot see a
// person ID that a module keeps in its own tables. Every module that stores
// a Directory person ID must therefore record it, with WritePerson (when it
// writes the person) or HoldPerson (when it only keeps the ID), and release
// it when its record goes; otherwise the person can be erased under it. As
// of this version no consumer calls HoldPerson yet: Fees, Participants,
// People, Pipelines, Receivables and Payables record references only for
// the people they write through DirectoryWrites.
type DirectoryPersonErasure interface {
	HoldPerson(context.Context, DirectoryPersonHold) error
	ReleaseRef(ctx context.Context, ref DirectoryWriteRef, actor uint) error
	ErasePerson(context.Context, DirectoryPersonErase) (erased bool, err error)
}

// DirectoryTeamWrite registers a team under the caller's reference:
//   - a new reference with TeamID empty creates a team with these fields
//     (Name required; Visibility "everyone" when empty, or "members");
//   - a new reference with TeamID set adopts that existing team: only the
//     reference is recorded, no field is written;
//   - a known reference updates the fields only when its own write created
//     the team; an empty Name, Description or Visibility keeps the current
//     value. A reference that adopted its team writes no field.
//
// TeamID set on a known reference must name the same team
// (ErrDirectoryRefConflict otherwise).
type DirectoryTeamWrite struct {
	Ref         DirectoryWriteRef
	TeamID      string
	Name        string
	Description string
	Visibility  string
	Actor       uint
}

// DirectoryTeamMemberWrite makes a person a member of the team Team names
// (the reference given to WriteTeam) from From to To: inclusive civil
// YYYY-MM-DD dates; an empty From is today in the organisation's time zone
// (OrganisationProfiles; UTC without one) and an empty To is open.
// Role is the descriptive team role (at most 80 characters), never a
// permission.
type DirectoryTeamMemberWrite struct {
	Team     DirectoryWriteRef
	PersonID string
	Role     string
	From, To string
	Actor    uint
}

// DirectoryTeamMemberEnd ends a person's membership of the team Team names:
// On is the last day of membership (inclusive; empty is today in the
// organisation's time zone, UTC without one).
type DirectoryTeamMemberEnd struct {
	Team     DirectoryWriteRef
	PersonID string
	On       string
	Actor    uint
}

// DirectoryTeamWrites is an optional trusted capability on the value bound
// at DirectoryWritesBinding (assert it on DirectoryWrites), for a module
// that keeps its groups as Directory teams. It checks no viewer permission:
// the caller authorizes its own operation. Reading stays Directory's:
// StaffingDirectory.Teams/TeamMembers and DirectoryTeamRoster.TeamOwners
// apply the viewer's Directory permissions and members-only visibility, and
// owners are still chosen in Directory (directory.teams.manage).
//
// A module writes members only of teams its own reference names (created
// or adopted), so it cannot change a team it did not register; it changes
// a team's fields only when it created the team. Every write is audited.
//   - WriteTeam is idempotent on the reference and commits with it.
//   - AddTeamMember: the same From, To and Role as an existing membership
//     is a no-op. When exactly one membership of that person in that team
//     overlaps From..To, it is kept, takes the given role and the earlier
//     start, and takes To only when To is set: an ended membership is never
//     reopened by an empty To (a retried add changes nothing). With no
//     overlap one is created. An interval overlapping two or more
//     memberships is ErrDirectoryMembershipOverlap, changing nothing.
//   - EndTeamMember ends the memberships in effect on On, removes those
//     that start after it, and does nothing (nil) when there is none.
//
// An unknown team reference or person is an error; values are validated as
// Directory's own forms validate them.
type DirectoryTeamWrites interface {
	WriteTeam(context.Context, DirectoryTeamWrite) (DirectoryWriteResult, error)
	AddTeamMember(context.Context, DirectoryTeamMemberWrite) error
	EndTeamMember(context.Context, DirectoryTeamMemberEnd) error
}

// DirectoryRegisterExportColumns names the portable register projection.
// A source includes only keys its current viewer can read.
func DirectoryRegisterExportColumns() []ExportColumn {
	return []ExportColumn{
		{Key: "first_name", Labels: map[string]string{"en": "Given name", "fr": "Prénom"}, Type: "text"},
		{Key: "middle_name", Labels: map[string]string{"en": "Middle names", "fr": "Autres prénoms"}, Type: "text"},
		{Key: "last_name", Labels: map[string]string{"en": "Family name", "fr": "Nom de famille"}, Type: "text"},
		{Key: "person_number", Labels: map[string]string{"en": "Person number", "fr": "Numéro de personne"}, Type: "text"},
		{Key: "birth_date", Labels: map[string]string{"en": "Date of birth", "fr": "Date de naissance"}, Type: "date"},
		{Key: "birth_place", Labels: map[string]string{"en": "Place of birth", "fr": "Lieu de naissance"}, Type: "text"},
		{Key: "gender", Labels: map[string]string{"en": "Gender", "fr": "Genre"}, Type: "text"},
		{Key: "units", Labels: map[string]string{"en": "Units", "fr": "Unités"}, Type: "text"},
	}
}
