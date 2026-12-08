# Core: target architecture

This is the shape the core should have at v1.0.0. Every piece lists why it exists. Gap ids (G-nnn) refer to `current-state.md`; decisions (ADR-nn) are in `adr/`. The folder tree and the file-by-file mapping are in `proposed-structure.md`.

All Go below is a proposed shape for the implementation lane. None of it exists yet.

## 1. Rules

1. **Core owns mechanisms, not subjects.** Core may know what a module, capability, event, record reference, data source, job or page *is*. It may not know what an invoice, a learner, a payroll pack or a tenant tier is.
2. **One way to do each thing.** One registry mechanism, one event path, one data path, one error type, one scope value.
3. **Goravel first.** A core package wraps a Goravel facility only to add scope, ownership, idempotency or safety. It never re-declares it.
4. **Consumer owns the interface.** A port is declared by the package that calls it. Core declares the ports that many modules call (security, scope, audit …) and keeps each to the methods core or two real consumers use.
5. **Optional means optional.** Core boots and passes its own tests with zero packages. Identity, tenancy, settings store, audit store, files, search and notifications each have a built-in default or a clean "not available" answer.
6. **Stable surface at the end state.** Everything exported from a non-`internal` package is public API, snapshotted and diffed in CI. During 0.x every step builds the final shape directly and deletes the old one; each breaking `v0.MINOR.0` ships one `gorazana upgrade-package` rule set for third-party packages (owner decision "No legacy"). After the end state, breaking changes need a new major.

## 2. Layers

Imports go down only. An architecture test enforces the table (`architecture-tests.md`, rule A-1).

| Layer | Packages | May import |
|---|---|---|
| L0 kernel | `kernel/errs`, `kernel/scope`, `kernel/extension`, `kernel/subject`, `blocks/*` | Go standard library, `golang.org/x/text`; inside L0 only the approved peers below |
| L1 ports | `contracts/security`, `contracts/tenancy`, `contracts/settings`, `contracts/entitlement`, `contracts/audit`, `contracts/notify`, `contracts/search`, `contracts/files` | L0 |
| L2 module kernel | `module`, `module/manifest` | L0, L1, Goravel `contracts/*` |
| L3 mechanisms | `subjects`, `database`, `events`, `jobs`, `data`, `storage`, `authz`, `i18n`, `observe`, `target`, `ui`, `requestcontext`, `requestmemo` | L0–L2, Goravel |
| L4 delivery | `http/*`, `ui/transport`, `console` | L0–L3, Goravel |
| L5 composition | `providers`, `facades` | everything above |
| Tooling | `cmd/gorazana`, `internal/*` | L0, `module/manifest`; never L3–L5 at runtime |
| Testing | `testing/*` | anything |

`ui` (the page contract) imports only L0. It sits in L3 because `module` must not depend on it.

Same-layer imports (ADR-19): inside L0, `kernel/errs` → `kernel/scope` → `kernel/extension` → `kernel/subject`, each importing only earlier ones; `blocks/fields` → `blocks/rules`. No other same-layer edge is allowed without a new `peers` entry in `layers.yaml`.

## 3. Kernel (L0)

### 3.1 `kernel/errs` — one error model (G-130 … G-133, ADR-09)

Why: HTTP, jobs, events and the CLI need the same answer to "what kind of failure is this, is it safe to retry, what do I tell the caller".

```go
package errs

type Kind uint8

const (
	Internal Kind = iota // bug or unknown; never shown in detail
	Invalid              // input failed validation; carries Fields
	Unauthenticated
	Forbidden
	NotFound
	Conflict    // state conflict, duplicate, record in use, stale revision
	RateLimited
	Unavailable // dependency down or overloaded; retry later
	Timeout
	Unsupported // capability or version not available
)

type Field struct {
	Path    string // "lines[2].amount"
	Code    string // "required", "max", "<module>.<rule>"
	Message string // translation key
}

type Error struct {
	Kind    Kind
	Code    string            // stable, "<module>.<reason>", e.g. "invoices.already_posted"
	Message string            // translation key; safe to show
	Params  map[string]string // values for the message
	Fields  []Field
	After   time.Duration // retry hint for RateLimited and Unavailable
	cause   error
}

func New(kind Kind, code, message string) *Error
func Wrap(err error, kind Kind, code string) *Error // keeps err as cause; never exposes it
func (e *Error) With(fields ...Field) *Error
func (e *Error) Error() string
func (e *Error) Unwrap() error

func From(err error) *Error  // any error -> *Error; unknown -> Internal; context errors -> Timeout
func KindOf(err error) Kind
func CodeOf(err error) string
func Is(err error, code string) bool

func (k Kind) HTTPStatus() int // 500 422 401 403 404 409 429 503 504 501
func (k Kind) Retryable() bool // Unavailable, Timeout, RateLimited
func (k Kind) ExitCode() int   // 1 2 3 3 4 5 6 7 7 8
```

Where it is rendered (one place each):

| Channel | Renderer | Output |
|---|---|---|
| HTTP JSON | `http/respond.Error(ctx, err)` | `{"code","message","fields":[…],"reference"}` with `Kind.HTTPStatus()`; `Retry-After` from `After` |
| HTTP page | same function | Inertia status page or form errors |
| Described page | `ui/transport` | `ui.FieldError` built from `Fields` |
| Job | `jobs.Handler` | `Retryable()` → Goravel `ShouldRetry` with backoff; otherwise fail permanently |
| Event listener | `events` relay | same rule; exhausted → dead |
| Artisan and CLI | `console.Fail(err)` | message on stderr, `Kind.ExitCode()` |

Module view:

```go
if invoice.Posted {
	return errs.New(errs.Conflict, "invoices.already_posted", "invoices.errors.already_posted")
}
if err := repo.Save(ctx, invoice); err != nil {
	return errs.Wrap(err, errs.Unavailable, "invoices.store_unavailable")
}
```

Deleted by this: `contracts.APIErrorResponse`, `contracts.ErrUnavailable`, `uihttp.Err*`, the three `Problem` types' HTTP mapping, `JobPermanent`.

### 3.2 `kernel/scope` — who, where, why (G-074, G-075, G-133, ADR-05)

Why: every mechanism needs the same answer to "which tenant, which actor, which request". Today that is a tenant struct, a raw `uint`, six actor structs and a private correlation key.

```go
package scope

type TenantID uint64 // the isolation boundary; 0 = installation-wide
type ActorID uint64  // 0 = nobody

type ActorKind uint8

const (
	Anonymous ActorKind = iota
	User
	Service // API token, integration
	System  // scheduler, migration, relay
	Support // operator acting for a user; carries OnBehalfOf
)

type Actor struct {
	ID         ActorID
	Kind       ActorKind
	OnBehalfOf ActorID
}

type Scope struct {
	Tenant       TenantID
	Unit         string // current working unit inside the tenant, as a canonical subject.Ref string ("directory.organisation:12@7"); "" = the whole tenant (ADR-18)
	Actor        Actor
	Correlation  string // one per inbound request or root job
	Causation    string // id of the event or job that caused this work
	Locale       string // BCP 47
	TimeZone     string // IANA
}

func With(ctx context.Context, s Scope) context.Context
func From(ctx context.Context) Scope // zero value when absent
func WithTenant(ctx context.Context, id TenantID) context.Context
func WithActor(ctx context.Context, a Actor) context.Context
func Tenant(ctx context.Context) (TenantID, error) // errs.Forbidden "core.scope.tenant_required" when 0
func CacheKey(ctx context.Context, parts ...string) string // "t<tenant>:" + parts; the only way to build a cache key for scoped data
```

Rules:

- `Scope` is the only value core puts in a context for identity, tenant, unit, correlation and locale.
- **Tenant** is the only isolation wall: data of one tenant is never read in another tenant's scope. **Unit** is not a wall; it says which organisation, department or team the actor is working in, and access to it is decided by permissions (ADR-18).
- A scope is set by exactly three things: the HTTP pipeline, `jobs.Handler`, the event relay. Modules read it; they do not build it (tests use `testing/fakes`).
- Numeric ids stay. An external identity provider keeps its own subject-to-account mapping (ADR-05).

### 3.3 `kernel/subject` — reference to any record (G-060 … G-062, ADR-07)

Why: files, comments, tags, audit, notifications, timelines, search and events all need to point at "a record of some module" without importing that module.

```go
package subject

type Ref struct {
	Module       string // module key, e.g. "invoices"
	Type         string // record type within the module, e.g. "invoice"
	ID           string // the owner's stable id, as text
	Tenant scope.TenantID
}

func New(ctx context.Context, module, typ, id string) Ref // takes Tenant from scope
func (r Ref) Kind() string                                // "invoices.invoice"
func (r Ref) String() string                              // "invoices.invoice:42@7"
func Parse(s string) (Ref, error)
func (r Ref) IsZero() bool

// Type is what a module registers for each record type it lets others link to.
type Type struct {
	Kind    string // "invoices.invoice"
	Label   string // translation key for the type name
	Resolve func(ctx context.Context, ids []string) ([]Summary, error)
	CanView func(ctx context.Context, ref Ref) (bool, error) // actor from scope
	UnitOf  func(ctx context.Context, ids []string) (map[string]string, error) // optional: owning unit of each record, for unit-scoped permissions
}

type Summary struct {
	Ref    Ref
	Label  string // display text of the record
	URL    string // optional link inside the app
	Exists bool
}

// Reference lets a module say "I hold links to records of these kinds".
type Reference struct {
	Name  string   // "files.attachments"
	Kinds []string // kinds it may reference; "*" for any
	Count func(ctx context.Context, ref Ref) (int, error)
	Purge func(ctx context.Context, ref Ref) error // called from the deleted event
}

type Usage struct {
	Reference string
	Count     int
}
```

Extension points, defined here in L0 with `kernel/extension` (ADR-19):

```go
var (
	Types      = extension.Define[Type]("core.subjects", extension.Options[Type]{Key: func(t Type) string { return t.Kind }})
	References = extension.Define[Reference]("core.references", extension.Options[Reference]{Key: func(r Reference) string { return r.Name }})
)
```

Service interface (declared here; implemented by the L3 package `subjects`, bound as `core.subjects`, facade `facades.Subjects()`; fake in `testing/fakes`):

```go
type Registry interface {
	Type(kind string) (Type, bool)
	Describe(ctx context.Context, refs ...Ref) ([]Summary, error) // batches per kind; hides what CanView denies
	Usages(ctx context.Context, ref Ref) ([]Usage, error)
	Guard(ctx context.Context, ref Ref) error // errs.Conflict "core.subject.in_use" when any Usage.Count > 0
	UnitOf(ctx context.Context, ref Ref) (string, error) // through Type.UnitOf; "" = tenant-wide
}
```

`Ref.String()` is `module.type:id@tenant`, the one text form. `Parse` accepts only it (module keys of 2–32 characters); `Scope.Unit` and unit columns store it too.

Module view — own a type, guard a delete, announce it:

```go
// provider Register
subject.Types.Add(r, subject.Type{
	Kind: "invoices.invoice", Label: "invoices.labels.invoice",
	Resolve: repo.Summaries, CanView: policy.CanView,
})

// use case
ref := subject.New(ctx, "invoices", "invoice", id)
if err := facades.Subjects().Guard(ctx, ref); err != nil {
	return err // 409 with the list of holders
}
return db.Transaction(ctx, func(tx database.Tx) error {
	if err := repo.Delete(ctx, tx, id); err != nil {
		return err
	}
	return facades.Events().Publish(ctx, tx, events.Deleted(ref)) // "invoices.invoice.deleted" v1
})
```

Module view — hold links to others (a files package):

```go
subject.References.Add(r, subject.Reference{
	Name: "files.attachments", Kinds: []string{"*"},
	Count: store.CountFor, Purge: store.PurgeFor,
})
events.Listeners.Add(r, events.Listener{
	Name: "files.cleanup", Events: []string{"*.*.deleted"},
	Handle: func(ctx context.Context, e events.Envelope) error { return store.PurgeFor(ctx, e.Subject) },
})
```

### 3.4 `blocks/*`

Kept: `money`, `labels`, `rules`, `fields`. Added: `regional` (G-142).

```go
package regional

type Regional struct {
	Locale, TimeZone string
	DateFormat       string // "short" | "medium" | "long"
	WeekStart        time.Weekday
	Currency         string // ISO 4217 default
}

func From(ctx context.Context) Regional // from scope; falls back to app config
func (r Regional) Number(v float64, fraction int) string
func (r Regional) Date(t time.Time) string     // in r.TimeZone
func (r Regional) DateTime(t time.Time) string
func (r Regional) Money(m money.Money) string
func (r Regional) Location() *time.Location
```

Why: exports, notifications and jobs format on the server, where there is no browser `Intl`. Removed: `blocks/payaccount` (HR-specific, unused).

## 4. Ports (L1)

Every port package has the same four things: the interface, the binding name, a fake (`<pkg>/fake`), a contract test (`<pkg>/contracttest`). Section 12 shows the test side.

### 4.1 `contracts/security` (G-070 … G-077, ADR-06)

Why: every module needs "who is this" and "may they"; no module should know defender.

```go
package security

const (
	IdentityBinding    = "security.identity"    // required when any module declares a permission
	PermissionsBinding = "security.permissions" // required with it
	CatalogueBinding   = "security.catalogue"   // optional; default keeps the catalogue in memory
	AccountsBinding    = "security.accounts"    // optional
)

// Identity answers who is calling. The HTTP pipeline calls it once and stores the result in scope.
type Identity interface {
	Authenticate(ctx context.Context, req Request) (scope.Actor, error) // errs.Unauthenticated when nobody
}

// Request is the transport-neutral view an identity provider reads (cookie, header, token).
type Request interface {
	Host() string // request authority; X-Forwarded-Host only from trusted proxies (ADR-20 R10)
	Header(name string) string
	Cookie(name string) string
	Session(key string) any
}

type Permissions interface {
	// Allows answers for the actor and tenant in ctx. subject is optional (record-level rules).
	Allows(ctx context.Context, permission string, subject ...subject.Ref) (bool, error)
	AllowsEach(ctx context.Context, permissions []string) (map[string]bool, error)
	// Where answers "in which units may the actor do this?" so a list can filter in one query.
	// all = true means the whole tenant.
	Where(ctx context.Context, permission string) (units []string, all bool, err error)
}

type Permission struct {
	Name        string // "<module>.<resource>.<action>"
	Label       string // translation key
	Available   Availability // TenantOnly (default), InstallationOnly, Everywhere (ADR-22 R24)
}

// Catalogue stores the declared permissions so roles can grant them.
type Catalogue interface {
	Sync(ctx context.Context, module string, declared []Permission) (added, removed int, err error)
}

type Account struct {
	ID    scope.ActorID
	Name  string
	Email string
	Active bool
}

// Accounts is what other modules need from the people who can sign in. No passwords cross this port.
type Accounts interface {
	Find(ctx context.Context, ids ...scope.ActorID) (map[scope.ActorID]Account, error)
	ByEmail(ctx context.Context, email string) (Account, bool, error)
	Invite(ctx context.Context, name, email string, grant ...string) (scope.ActorID, error) // provider decides how the person proves identity
}
```

Extension point: `security.Declarations` (`core.permissions`, item `Permission`; ADR-20 R1).

Sign-in pages are found by route key, never by path: `ui.RouteKey("auth.login")`, `"auth.logout"`, `"auth.account"` (the key mechanism exists today in `module/ui_routes.go`).

Open mode: when no installed module requires `security.permissions`, core runs every request as `scope.Actor{Kind: System}` and allows everything, with a boot warning; in production it must be switched on explicitly (`core.security.open`). This is what lets a one-package app run on core alone (ADR-06, decision D-6).

Replaces: `security.current_identity` → `security.identity`; `security.permission_checker` → `security.permissions`; `security.tenant_permissions` → `security.catalogue`; `security.landlord_accounts` and `security.tenant_accounts` → `security.accounts` (the realm is the tenant in scope). Moved to defender: SSO, sign-in options, member accounts, auto-accounts, API permission catalogue, person links.

Module view:

```go
// provide (defender, or an OIDC package)
app.Singleton(security.IdentityBinding, func(app foundation.Application) (any, error) { return oidc.NewIdentity(cfg), nil })

// consume
ok, err := facades.Permissions().Allows(ctx, "invoices.items.edit", ref)
// or, in a route:  router.Middleware(authz.Require("invoices.items.view"))
```

### 4.2 `contracts/tenancy` — the optional scope (G-075 … G-079, ADR-05)

Why: scoped data must work with zero, one or ten thousand tenants, in one database or many.

```go
package tenancy

const (
	StoresBinding        = "tenancy.stores"        // optional; default: one store, the default connection
	TenantsBinding = "tenancy.tenants" // optional; default: one tenant, id from config
)

type Store struct {
	Connection string // Goravel connection name
	Prefix     string // optional table prefix
}

type Stores interface {
	Locate(ctx context.Context, id scope.TenantID) (Store, error) // ADR-23 R60.2
	After(ctx context.Context, after scope.TenantID, limit int) ([]scope.TenantID, error) // every tenant, archived included (ADR-23 R61.5)
}

type Tenant struct {
	ID     scope.TenantID
	Name   string
	Active bool
}

type Tenants interface {
	Single(ctx context.Context) (id scope.TenantID, single bool, err error) // ADR-23 R60.1
	Find(ctx context.Context, ids ...scope.TenantID) (map[scope.TenantID]Tenant, error)
	After(ctx context.Context, after scope.TenantID, limit int) ([]scope.TenantID, error) // paged work walk, archived excluded (ADR-23 R61.5)
	EnterHost(ctx context.Context, req security.Request) (scoped context.Context, release func(), err error) // host checked under the lock (ADR-23 R61.1)
	Enter(ctx context.Context, id scope.TenantID) (scoped context.Context, release func(), err error)
}
```

Core's default (`database.SingleStore`, bound when nothing else is): `Single(ctx)` returns `(config "core.tenant.id", default 1, true, nil)`; `Locate` returns the default connection. A package written against scoped data therefore runs unchanged in a single-user SQLite app and in a multi-database group.

Moved to tenancy: licensing tiers, platform site, snapshots, restores, URLs, module purges, retained-table inspection.

### 4.2a `contracts/units` — organisations, departments, teams inside a tenant (ADR-18)

Why: a tenant (the XYZ group) holds several organisations (XYZ1, XYZ2); departments belong to one organisation; teams can cut across organisations (the senior leadership of every school, all maths teachers, the central office). Many modules must respect that structure for permissions, settings and data, yet the structure itself is business data. Core therefore knows only **units** and never their kinds.

```go
package units // binding "units.directory"; optional. Default: the tenant is the only unit

type Unit struct {
	Ref    string // subject.Ref string, e.g. "directory.organisation:12@7", "directory.team:3@7"
	Kind   string // defined by the provider: "organisation", "department", "team", "campus" …
	Label  string
	Parent string // "" for a top-level unit; a team that spans organisations has no parent
}

type Directory interface {
	Find(ctx context.Context, refs ...string) (map[string]Unit, error)
	MemberOf(ctx context.Context, actor scope.ActorID) ([]string, error) // direct and inherited, teams included
	Within(ctx context.Context, unit, inner string) (bool, error)        // inner equals unit, sits below it, or is covered by it
	Covered(ctx context.Context, unit string) ([]string, error)          // every inner with Within(unit, inner); Where returns their union (ADR-20 R10)
	Resolve(ctx context.Context, req security.Request) (string, error)   // the working unit chosen in the session ("" = whole tenant)
}
```

How the structure reaches every mechanism without core naming a kind:

| Mechanism | Use of units |
|---|---|
| Scope | The HTTP pipeline sets `Scope.Unit` from `Directory.Resolve`; jobs and events carry it |
| Permissions | The identity provider may grant a role on a unit ("SLT on team 3", "accountant on organisation 12"). `Allows(ctx, p, ref)` finds the record's unit through `subject.Type.UnitOf` and checks `Within`. `Where(ctx, p)` returns the units for list filters |
| Data inside a tenant | A module whose records belong to one unit adds a `unit` column (`database.InUnit` mixin) and filters with `database.UnitFilter(ctx, query, permission)`, which uses `Permissions.Where`. Modules whose records are tenant-wide (people, shared directory) do not |
| Settings | The provider inserts levels through `settings.Levels` (for example organisation and department between tenant and user) |
| Shell | The provider contributes a unit switcher as a `ui.ShellItem`; tenancy contributes the tenant switcher |
| Reports | A group report runs in the tenant scope with `Unit = ""` and needs the permission on the whole tenant; a company report runs with that company's unit |

The provider is normally the directory package (today's staged `contracts/directory.go` already models organisations, teams and positions).

### 4.3 Small cross-cutting ports

Each exists because at least two shipped packages call it today, and each has a core default so a bare app works.

```go
package settings // bindings "settings.reader", "settings.writer", "settings.store"; core provides all three (ADR-15)

// Level is one step of the chain installation -> tenant -> user.
// The units provider inserts its own levels between tenant and user
// (for example "organisation" and "department"; ADR-18).
type Level struct {
	Name    string                                      // "installation", "tenant", "user"; providers add others
	Rank    int                                         // lower is broader; the narrowest value set wins
	Current func(ctx context.Context) (id string, ok bool) // which instance applies to the caller
}

var Levels = extension.Define("settings.levels", extension.Options[Level]{Key: func(l Level) string { return l.Name }, Keys: extension.SharedKeys})

type Definition struct {
	Key      string   // "<module>.<name>"
	Type     Type     // String, Int, Bool, Duration, Enum, JSON
	Default  any
	Options  []string
	Levels   []string // where a value may be set, e.g. {"tenant", "user"}
	Personal bool     // the user may set their own value without Edit
	Secret   bool     // stored encrypted with Goravel Crypt, never sent to the client, never logged
	Edit     string   // permission needed to set it at tenant or installation level
	Validate func(value any) error
}

var Definitions = extension.Define("core.settings", extension.Options[Definition]{Key: func(d Definition) string { return d.Key }})

type Reader interface {
	Get(ctx context.Context, key string) (Value, error) // narrowest level with a value, else the default
	GetMany(ctx context.Context, keys ...string) (map[string]Value, error)
}

type Writer interface {
	Set(ctx context.Context, level, key string, value any) error // checks Levels, Personal, Edit, Validate
	Reset(ctx context.Context, level, key string) error
}

// Store is the persistence port. Core's default is the table core_settings
// (level, level_id, key, value json, updated_at, updated_by), cached through Goravel cache.
// A settings package may replace it (history, external secret back end).
type Store interface {
	Load(ctx context.Context, level, id string, keys ...string) (map[string]Value, error)
	Save(ctx context.Context, level, id, key string, value Value) error
	Delete(ctx context.Context, level, id, key string) error
}

func String(ctx context.Context, key string) string // typed helpers; return the default on error
func Int(ctx context.Context, key string) int
func Bool(ctx context.Context, key string) bool
func JSON[T any](ctx context.Context, key string) T
```

Workspace preferences, pins, dashboard layouts and named desktops are setting definitions, not tables (ADR-15):

```go
settings.Definitions.Add(r,
	settings.Definition{Key: "ui.theme", Type: settings.Enum, Options: []string{"system", "light", "dark"}, Default: "system", Levels: []string{"tenant", "user"}, Personal: true},
	settings.Definition{Key: "ui.pins", Type: settings.JSON, Default: []string{}, Levels: []string{"user"}, Personal: true},
	settings.Definition{Key: "ui.home.layout", Type: settings.JSON, Levels: []string{"tenant", "user"}, Personal: true, Edit: "core.home.arrange"},
)
pins := settings.JSON[[]string](ctx, "ui.pins")
```

```go
package entitlement // binding "entitlement.checker"; default: everything enabled

type Checker interface {
	ModuleEnabled(ctx context.Context, module string) (bool, error)
	FeatureEnabled(ctx context.Context, feature string) (bool, error)
}
type Feature struct{ Key, Label string; Default bool } // point "core.features"
```

```go
package audit // binding "audit.recorder"; default: one structured log line per entry

type Entry struct {
	Type    string      // "<module>.<subject>.<happened>", declared in point "core.audit"
	Version int
	Subject subject.Ref
	Outcome Outcome     // Succeeded, Denied, Failed
	Changes []Change    // {Field, Before, After string}; secrets never
}
type Recorder interface{ Record(ctx context.Context, e Entry) error } // actor, tenant, correlation come from scope
```

```go
package notify // binding "notify.notifier"; default: errs.Unsupported (callers treat as optional)

type Notice struct {
	Type    string // declared in point "core.notifications"
	To      []scope.ActorID
	Subject subject.Ref
	Data    map[string]string
	Key     string // idempotency key
}
type Notifier interface{ Notify(ctx context.Context, n Notice) error }
```

Mail is not a core port: modules call Goravel `facades.Mail()`.

```go
package search // point "core.search"; binding "search.searcher" optional

type Provider struct {
	Name       string // "<module>.<name>"
	Kinds      []string
	Permission string
	Search     func(ctx context.Context, q Query) ([]Hit, error)
}
type Query struct{ Text string; Limit int }
type Hit struct{ Subject subject.Ref; Label, Detail string; Score float64 }
type Searcher interface{ Search(ctx context.Context, q Query) ([]Hit, error) } // default: fan out to providers
```

```go
package files // binding "files.attachments"; default: errs.Unsupported

type Upload struct {
	Name, MediaType string
	Size            int64
	Body            io.Reader
	Slot            string // "logo", "attachment" …; the owner decides which slots exist
}
type File struct {
	ID, Name, MediaType string
	Size                int64
	Subject             subject.Ref
	Slot                string
	CreatedAt           time.Time
	CreatedBy           scope.ActorID
}
type Attachments interface {
	Attach(ctx context.Context, to subject.Ref, u Upload) (File, error)
	List(ctx context.Context, of subject.Ref, slot string) ([]File, error)
	Open(ctx context.Context, id string) (io.ReadCloser, File, error)
	Remove(ctx context.Context, id string) error
}
```

Access to an attached file is the access to its subject: the implementation calls `facades.Subjects().Describe` (which applies `CanView`). Bytes live on a Goravel disk.

Not core ports (moved out): calendar, CMS, comments, directory, documentation, messages, numbering, privacy, reference, reports, workflow, backup, support, API credentials, device (moves to `target`), and all business sub-packages.

## 5. Module kernel (L2)

### 5.1 Descriptor and manifest (G-001 … G-014, ADR-04, ADR-19)

Why: tooling must read a package without compiling it; the app must boot it without parsing anything twice.

Final shapes, built directly in step 5 (ADR-19 revision 2; no old names are kept):

```go
package module

// Module is what a package hands to the application: its manifest and its providers.
type Module interface {
	Manifest() manifest.Manifest
	Providers() []foundation.ServiceProvider
}

// New builds the usual descriptor. A package's module.go is this one call.
// An invalid manifest never panics; boot reports it.
func New(manifestJSON []byte, providers ...foundation.ServiceProvider) Module

// Configurer is implemented by a provider that adjusts framework configuration before any Register runs.
type Configurer interface{ Configure(cfg config.Config) error }

// Optional lifecycle. A module implements only what it needs. All must be idempotent.
type Installer interface{ Install(ctx context.Context) error }                   // after first migration
type Upgrader  interface{ Upgrade(ctx context.Context, from, to Version) error } // after migrations of a new version
type Remover   interface{ Remove(ctx context.Context) error }                    // before unregistering; data stays
type Activator interface {
	Enable(ctx context.Context, tenant scope.TenantID, unit string) error // unit "" = whole tenant
	Disable(ctx context.Context, tenant scope.TenantID, unit string) error
}
type Purger interface{ Purge(ctx context.Context, tenant scope.TenantID, apply bool) (PurgeReport, error) }

// StoreInspection (optional, on the Module value), Version, Purger, PurgeRequest and PurgeReport: ADR-20 R2 and R3.
// Range, ParseRange, CoreVersion, CheckManifests, Observation and (*Registry).Observe, SensitiveContext: ADR-22 R12, R14, R18, R20.
// Key and group grammar: manifest.CheckKey, CheckGroup, NameRules (ADR-22 R13).
```

Manifest v2 (`module/manifest`, stdlib only, importable by tooling and by native):

```json
{
  "schema": 2,
  "key": "invoices",
  "package": "github.com/myorg/invoices",
  "version": "1.3.0",
  "core": "^1.0",
  "title": "invoices.title",
  "summary": "invoices.summary",
  "kind": "module",
  "protected": false,
  "provides": [{ "capability": "invoices.posting", "version": "1.2" }],
  "requires": [
    { "capability": "security.permissions", "range": "^1" },
    { "capability": "numbering.sequences", "range": "^1", "optional": true }
  ],
  "conflicts": [{ "capability": "billing.posting" }],
  "storage": { "scoped": ["invoices_items"], "installation": [] },
  "env": [{ "name": "INVOICES_PDF_ENGINE", "default": "builtin", "secret": false }],
  "ui": { "pages": true, "special": {} },
  "sync": { "events": ["invoices.invoice.*"] },
  "licences": ["LICENSE"]
}
```

What changed and why:

| v1 | v2 | Reason |
|---|---|---|
| `requires.modules`, `requires.bindings`, `enhances`, `runtimeRequires`, `provides.bindings`, `provides.corePorts` | `provides[]`, `requires[]` with `capability`, `range`, `optional` | One list. Versions on contracts, not modules (G-002) |
| `conflicts: [module keys]` | `conflicts: [{capability}]` | Two providers of a singular capability conflict by definition |
| `tables.landlord/tenant`, `migrations.landlord/tenant` | `storage.installation/scoped` | Neutral words (G-075) |
| `permissions`, `settings`, `routes`, `registries`, `launcher`, `icons`, `seeders`, `migrations` | removed from the file | They are registrations. The lock file records the observed list at install (`Registry.Observe`, lock field `observed`; ADR-22 R18); `gorazana doctor` compares in non-production (G-001) |
| `starter`, `area`, `defaultGroup`, `vocabulary`, `autoWith`, `facades`, `catalogue`, `configRoot`, `legacyNames`, `data.retainable` | removed | Starter-era or derivable (G-013). A first install is published at `modules/<key>` unless `gorazana add --group` is given; nothing is acquired automatically (ADR-22 R15–R17) |
| — | `protected` | Replaces the hard-coded kernel list (G-009) |
| `target.files`, `sync.entities` | `kind: "target"` plus an extension point read by `target`; `sync.events` | Owned by the mechanism that reads them (G-027) |

### 5.2 Capabilities (G-020 … G-026, ADR-02)

A **capability** is a named, versioned contract bound in the Goravel container.

- Name: `<owner>.<name>`, lower snake case. `<owner>` is the package that *declares the interface* (the consumer, or core for cross-cutting ports). Reserved owners: `core`, `security`, `tenancy`, `settings`, `entitlement`, `audit`, `notify`, `search`, `files`, `target`, `ui`, `goravel`.
- Version: `major.minor` of the interface. Adding a method to an interface is a major. Adding an optional companion capability is a minor.
- **Singular** capability: one provider at a time (identity, stores). Two providers selected → boot error `core.capability.ambiguous`, unless the app picks one in `config/core.go` (`"capabilities": {"security.identity": "oidc"}`). The unit of selection is the **provider** (ADR-21): the losing module's provider of that capability is omitted, and must bind nothing else (`core.capability.inseparable`). A module whose capabilities are replaceable one by one binds each in its own provider. `Registry.Providers(cfg)` applies the selection and the `module.Integration` fixpoint.
- **Plural** capability: use an extension point instead (search providers, data sources). Never a second binding.
- Optional behaviour is a separate capability (`security.permissions.batch`), never a type assertion.

```go
// provider side: an ordinary Goravel provider
func (p *Provider) Relationship() binding.Relationship {
	return binding.Relationship{
		Bindings:     []string{"invoices.posting"},
		Dependencies: []string{security.PermissionsBinding, binding.Orm},
	}
}
func (p *Provider) Register(app foundation.Application) {
	app.Singleton("invoices.posting", func(app foundation.Application) (any, error) { return NewPosting(app), nil })
}

// consumer side: the consumer declares the interface it needs
package ledger

type InvoicePosting interface { // ledger owns this; invoices satisfies it
	Posted(ctx context.Context, since time.Time) iter.Seq2[Entry, error]
}

posting, ok := facades.Optional[InvoicePosting]("invoices.posting") // optional
posting := facades.Must[InvoicePosting]("invoices.posting")         // required; missing fails at boot, not at call time
```

Boot order: `Registry.Providers(cfg)` chooses the providers that run (ADR-21 R11.3), then Goravel's relationship sorter orders them; `module` validates before any `Register` that every required capability has exactly one provider with a version in range, and reports **all** problems at once (`core.capability.*`, ADR-21 R11.4).

### 5.3 Extension points (G-020, G-021, ADR-03)

Why: launcher tiles, settings, permissions, help, search, widgets, events, jobs, data sources, health checks are all "a list of typed items, each owned by a module". One mechanism serves all of them and lets any package add its own.

```go
// Layer L0 (kernel/extension), standard library only (ADR-19).
package extension

type KeyRule uint8

const (
	OwnerKeys KeyRule = iota // default: key unique and starting with "<owner>."
	SharedKeys               // key unique; any module may use any key
	Unkeyed                  // no key; Options.Key must be nil
)

type Options[T any] struct {
	Key      func(T) string                  // required unless Keys == Unkeyed
	Keys     KeyRule                         // zero value OwnerKeys
	Validate func(owner string, item T) error
}

type Descriptor struct {
	Name     string
	Keys     KeyRule
	Key      func(item any) string
	Validate func(owner string, item any) error
	Err      error // set when Define got an invalid name or options; reported at boot
	id       *definition // unexported identity, allocated once per Define call
}

// SameDefinition reports whether both descriptors come from the same Define call.
// A Descriptor built by hand (nil identity) is never the same as anything, itself included.
func (d Descriptor) SameDefinition(other Descriptor) bool

type Registrar interface {
	Owner() string
	Contribute(point Descriptor, items []any) // never panics; errors go to the registry
}

type Contribution struct {
	Owner string
	Item  any
}

type Source interface {
	Contributions(point string) []Contribution // dependency order, then registration order
}

type Point[T any] struct{ d Descriptor }

// Under OwnerKeys the owner "core" may use any reserved owner prefix
// (core, security, tenancy, units, settings, entitlement, audit, notify, search, files, target, ui).
func Define[T any](name string, opt Options[T]) *Point[T] // never panics
func (p *Point[T]) Name() string
func (p *Point[T]) Descriptor() Descriptor
func (p *Point[T]) Add(r Registrar, items ...T)
func (p *Point[T]) All(s Source) []T
func (p *Point[T]) Get(s Source, key string) (T, bool)
func (p *Point[T]) ByOwner(s Source, owner string) []T
```

The registry is a concrete type, bound per application as `core.modules` (facade `facades.Modules()`):

```go
package module

type Registry struct{ /* unexported */ }

func NewRegistry(modules ...Module) *Registry // core is always the first owner

// Providers returns the providers that run: selection and integrations applied (ADR-21).
func (r *Registry) Providers(cfg config.Config) []foundation.ServiceProvider

// Integration: a provider that runs only when every listed (optional) capability is bound.
type Integration interface{ Integrates() []string }

func (r *Registry) Modules() []Module                                  // dependency order
func (r *Registry) Module(key string) (Module, bool)
func (r *Registry) Registrar(owner string) extension.Registrar
func (r *Registry) Contributions(point string) []extension.Contribution // implements extension.Source
func (r *Registry) Enabled(ctx context.Context, key string) bool        // entitlement for the tenant and unit in scope
func (r *Registry) Err() error                                          // every boot problem, joined
func (r *Registry) Finalize() error                                     // ends boot

func Bind(app foundation.Application, r *Registry)
func Of(app foundation.Application) (*Registry, error)                   // *errs.Error "core.modules.unavailable"; never panics
func For(app foundation.Application, owner string) extension.Registrar   // in a provider's Register
```

Boot (generated `bootstrap/app.go`):

```go
registry := module.NewRegistry(Modules()...)
module.Bind(app, registry)
// providers: registry.Providers(cfg) (selection, log exclusions, Configure), Register (contributing through module.For), Boot
// complete generated file: ADR-22 R21
if err := registry.Finalize(); err != nil {
	return err // the application refuses to start and prints every problem
}
```

Boot ends when `Finalize` returns. Before that, errors are collected and the application refuses to start; only `Must…` helpers called from bootstrap or `Boot` may panic. After that, nothing in `module`, `kernel/extension` or `subjects` panics; runtime readers use `Of(app)` and fail closed (route ownership unknown → 503; module enablement unknown → disabled).

There is no package-level registry: each application instance has its own, so tests run in parallel (G-022). Step 5 creates every point in the table below with its final item type, even where the mechanism that reads it comes later (ADR-19, decision 7).

Points defined by core:

| Point variable | Name | Item | Read by |
|---|---|---|---|
| `database.Migrations` | `core.migrations` | Goravel `schema.Migration` | Goravel migrator, in dependency order |
| `database.ScopedMigrations` | `core.migrations.scoped` | `schema.Migration` | run on each tenant store |
| `database.Seeders` | `core.seeders` | Goravel `seeder.Seeder` | `db:seed` |
| `database.DemoSeeders` | `core.seeders.demo` | `database.DemoSeeder{Name, Seed}` | `demo:seed`, inside the tenant scope (ADR-22 R27.9) |
| `database.RetainedData` | `core.retained` | `database.Retained` (unkeyed; core only) | the store owner; purge (ADR-22 R18) |
| `console.Commands` | `core.commands` | Goravel `console.Command` | Artisan |
| `pipeline.Routes` | `core.routes` | `func(route.Router)` | routing |
| `pipeline.Middleware` | `core.middleware` | `pipeline.Stage{When, Handler, Order}` | pipeline |
| `pipeline.BodyLimits` | `core.body_limits` | `pipeline.BodyLimit{Route, Bytes}` | pipeline |
| `pipeline.Paths` | `core.paths` | `pipeline.Path{Pattern, Kind}` (static, signed, probe) | pipeline |
| (none: `module.SensitiveContext` on a provider, ADR-22 R20) | — | sample context keys | `Registry.Providers` sets the log exclusions before any `Register` |
| `ui.RouteKeys` | `core.ui.route_keys` | `ui.RouteKey{Key, Route}` | sign-in redirects, client routes |
| `security.Declarations` | `core.permissions` | `security.Permission` | Gate, catalogue sync |
| `settings.Definitions` | `core.settings` | `settings.Definition` | reader, settings UI |
| `entitlement.Features` | `core.features` | `entitlement.Feature` | checker |
| `events.Catalogue` | `core.events` | `events.Definition` | publisher, docs, sync |
| `events.Listeners` | `core.listeners` | `events.Listener` | relay |
| `jobs.Jobs` | `core.jobs` | `jobs.Definition` | Goravel queue |
| `jobs.Schedule` | `core.schedule` | `jobs.Task` | Goravel schedule |
| `data.Sources` | `core.data.sources` | `data.Source` | data registry |
| `data.Targets` | `core.data.targets` | `data.Target` | data registry |
| `data.Codecs` | `core.data.codecs` | `data.Codec` | import/export |
| `subject.Types` | `core.subjects` | `subject.Type` | subject registry |
| `subject.References` | `core.references` | `subject.Reference` | guard, purge |
| `audit.Types` | `core.audit` | `audit.Type{Name, Version}` | recorder validation |
| `notify.Types` | `core.notifications` | `notify.Type{Name, Label}` | notifier |
| `search.Providers` | `core.search` | `search.Provider` | searcher |
| `observe.Checks` | `core.health` | `observe.Check` | `/healthz`, `/readyz` |
| `i18n.Catalogues` | `core.lang` | `i18n.Catalogue{Namespace, Files fs.FS}` | Goravel Lang loader |
| `ui.Pages` | `core.ui.pages` | `ui.Module` | UI compiler |
| `ui.Navigation` | `core.ui.navigation` | `ui.NavItem{Key, Label, Icon, Route, Permission, Group}` | any shell |
| `ui.Widgets` | `core.ui.widgets` | `ui.WidgetSource{Key, Type, Permission, Load}` | dashboards |
| `ui.Help` | `core.ui.help` | `ui.HelpItem{Key, Title, Body fs.FS, Route}` | any shell |
| `ui.Areas` | `ui.areas` | `ui.AreaDefault` | area resolution |
| `ui.ShellItems` | `ui.shell_items` | `ui.ShellItem` | every shell renderer |
| `settings.Levels` | `settings.levels` | `settings.Level` | settings reader |
| (none: target data is in the manifest, ADR-20 R4) | — | `target.Definition` from manifest `target.modes` | target selection |

"Launcher", "settings page", "navigation", "help", "search" and "widgets" in the brief map to `ui.Navigation`, `settings.Definitions`, `ui.Navigation`, `ui.Help`, `search.Providers`, `ui.Widgets`.

Adding a new extension point without touching other modules:

```go
// in package payroll (the owner)
package payroll

type Pack struct {
	Country string
	Rules   Rules
}

var Packs = extension.Define("payroll.packs", extension.Options[Pack]{
	Key: func(p Pack) string { return p.Country }, Keys: extension.SharedKeys,
})

// in package payroll-cm (a contributor)
payroll.Packs.Add(module.For(app, "payroll_cm"), payroll.Pack{Country: "CM", Rules: rules})

// payroll reads
pack, ok := payroll.Packs.Get(facades.Modules(), "CM")
```

Core is not edited. This replaces `module/area_registries.go`, `role_presets.go`, `rules_fields.go`, `accounts.go` and the 38 registry fields.

## 6. Mechanisms (L3)

### 6.1 `database` — scoped persistence (G-008, G-075, G-150, ADR-05)

Keeps today's resilience layer. Changes: neutral names, a built-in single store, a keyset helper, and the safe ORM bound into the container so `goravel facades.Orm()` returns it.

```go
package database

type Tx interface { // what mechanisms need from a transaction
	Query() orm.Query
}

type DB interface {
	Tenant() scope.TenantID
	Query() orm.Query                                    // already filtered to the tenant
	Table(name string) orm.Query
	Transaction(ctx context.Context, fn func(tx Tx) error) error
}

func Scoped(ctx context.Context) (DB, error)       // tenant from scope; store from tenancy.Stores or the single store
func Installation(ctx context.Context) DB          // installation-wide tables

// Model mixin for scoped tables (replaces TenantColumn).
type Owned struct {
	TenantID scope.TenantID `gorm:"column:tenant_id;primaryKey;autoIncrement:false"`
}

// Keyset pagination for large reads.
type Page struct{ After string; Limit int }
func Keyset[T any](q orm.Query, order []string, p Page, scan func(*T) string) iter.Seq2[T, error]
```

The physical column stays `tenant_id` (`database.TenantKey`): it already means the isolation boundary, so no column is renamed (decision D-3, revised). Records that belong to one organisation, department or team inside the tenant add a unit column with the optional mixin:

```go
type InUnit struct {
	Unit string `gorm:"column:unit;index"` // subject.Ref string of the owning unit
}

func UnitFilter(ctx context.Context, q orm.Query, permission string) (orm.Query, error) // Where(unit IN …) from Permissions.Where; no filter when all
```

Module view:

```go
db, err := database.Scoped(ctx)
if err != nil { return err }
var rows []entities.Invoice
err = db.Query().Where("status", "open").Find(&rows)
```

### 6.2 `events` — integration events with an outbox and an inbox (G-050 … G-059, ADR-08)

Two kinds, two paths:

| Kind | For | Path | Contract |
|---|---|---|---|
| **Domain event** | inside one module, same transaction | Goravel `facades.Event()` directly, or a plain function call | private to the module; may change freely |
| **Integration event** | other modules, other processes, other devices | `facades.Events().Publish` → outbox table in the same transaction → relay → listeners | declared in the catalogue; versioned; public API of the module |

```go
package events

type Definition struct { // catalogue entry
	Name        string // "<module>.<type>.<happened>", past tense: "invoices.invoice.posted"
	Version     int    // starts at 1; a breaking payload change is a new version, old one kept one major
	Payload     any    // zero value of the payload struct; drives the JSON schema in the catalogue
	Description string
	Sync        bool   // may leave the device or server in synced mode
}

type Event struct { // what a module publishes
	Name    string
	Version int
	Subject subject.Ref // the aggregate; ordering is per subject
	Payload any
	Key     string // optional idempotency key; default is a new id
}

type Envelope struct { // what a listener receives; also the wire and storage form
	ID          string // ULID
	Name        string
	Version     int
	Subject     subject.Ref
	Sequence    uint64 // increases per tenant
	OccurredAt  time.Time
	Scope       scope.Scope // tenant, actor, correlation; Causation = publishing request or event
	Payload     json.RawMessage
}
func Decode[P any](e Envelope) (P, error)

type Publisher interface { // binding "core.events", facade facades.Events()
	Publish(ctx context.Context, tx database.Tx, events ...Event) error // tx is required: no transaction, no event
}

type Mode uint8
const ( Async Mode = iota; AfterCommit ) // Async: queue, retried, ordered. AfterCommit: same process, best effort, for caches

type Listener struct {
	Name        string   // "<module>.<listener>"; the idempotency identity
	Events      []string // exact names or patterns: "invoices.invoice.*", "*.*.deleted"
	Mode        Mode
	MaxAttempts int           // default 8
	Backoff     func(attempt int) time.Duration // default exponential with jitter, cap 1h
	OnDead      DeadPolicy    // BlockSubject (default) or Skip
	Handle      func(ctx context.Context, e Envelope) error
}

func Deleted(ref subject.Ref) Event // the standard "<module>.<type>.deleted" v1 with an empty payload
```

Storage (core migrations; SQLite and PostgreSQL):

| Table | Columns | Purpose |
|---|---|---|
| `core_events` | `id`, `tenant_id`, `sequence`, `name`, `version`, `subject_kind`, `subject_id`, `scope` (json), `payload` (json), `occurred_at`, `idempotency_key` unique per tenant | Outbox and log. Written in the business transaction. Kept for `core.events.retention` days (default 30) |
| `core_event_deliveries` | `event_id`, `listener`, `status` (pending, done, dead), `attempts`, `next_at`, `last_error`, `locked_until`; primary key (`listener`, `event_id`) | Inbox per listener. Gives at-least-once delivery, idempotent handling, retries, dead letters |

How it runs:

1. `Publish` inserts into `core_events` using the caller's transaction. Rollback removes the event.
2. The relay (a Goravel runner started by `CoreProvider`, plus an `OnOneServer` schedule tick as a safety net) fans new events out to `core_event_deliveries` for each matching listener.
3. Each delivery is a Goravel queue job (`core.events.deliver`). A worker claims the oldest pending delivery **for a listener and subject** (`FOR UPDATE SKIP LOCKED` on PostgreSQL; single writer on SQLite), so events of one aggregate reach one listener in order, while different aggregates run in parallel on many workers.
4. The handler runs with the envelope's scope restored and `Causation` set to the event id. Success → `done`. `errs` retryable → `attempts+1`, `next_at` by backoff. Not retryable, or attempts exhausted → `dead`.
5. A dead delivery blocks later events of the same subject for that listener (default) so order holds; other subjects continue.

Artisan (Goravel console commands in core): `events:list` (catalogue), `events:status`, `events:dead`, `events:retry <listener> [--subject]`, `events:replay <listener> --from <time>`, `events:prune`.

Long processes: a process manager is a listener that keeps its own state row keyed by correlation id, and publishes the next event or dispatches a delayed job for timeouts. Core adds no saga framework until two packages need the same helper (YAGNI; recorded in ADR-08).

Across targets: the event log is the change feed. A sync package registers one listener for events whose definition has `Sync: true` and ships envelopes to the other side, which inserts them through the same `Publish` path with the original id as idempotency key. `core/outbox` (SQLite device log) is removed from core.

Module view:

```go
// declare
events.Catalogue.Add(r, events.Definition{
	Name: "invoices.invoice.posted", Version: 1, Payload: InvoicePosted{},
	Description: "An invoice was posted to the ledger.", Sync: true,
})

// publish, in the business transaction
err := db.Transaction(ctx, func(tx database.Tx) error {
	if err := repo.MarkPosted(ctx, tx, id); err != nil { return err }
	return facades.Events().Publish(ctx, tx, events.Event{
		Name: "invoices.invoice.posted", Version: 1,
		Subject: subject.New(ctx, "invoices", "invoice", id),
		Payload: InvoicePosted{Number: n, Total: total},
	})
})

// subscribe, in another module
events.Listeners.Add(r, events.Listener{
	Name: "ledger.post_invoice", Events: []string{"invoices.invoice.posted"},
	Handle: func(ctx context.Context, e events.Envelope) error {
		p, err := events.Decode[InvoicePosted](e) // ledger declares its own InvoicePosted struct
		if err != nil { return err }
		return ledger.Post(ctx, e.ID, p) // e.ID makes the write idempotent
	},
})
```

### 6.3 `jobs` — Goravel queue and schedule with scope (G-093, G-094, G-152, G-153, ADR-10)

Why a wrapper at all: Goravel jobs take positional `[]Arg` and know nothing about tenant, actor, correlation or idempotency.

```go
package jobs

type Definition struct {
	Name        string        // "<module>.<job>" = Goravel job signature
	Handle      any           // func(ctx context.Context, payload P) error, P JSON-encodable
	Queue       string        // default "default"
	MaxAttempts int
	Backoff     time.Duration // wait before each retry (ADR-22 R27.7)
	Timeout     time.Duration
	Unique      bool          // at most one pending or running per (tenant, Key)
}

type Options struct {
	Key   string        // idempotency key
	Delay time.Duration
	Queue string
}

func Dispatch(ctx context.Context, name string, payload any, opt ...Options) error // carries scope; uses facades.Queue()
func Handler[P any](fn func(ctx context.Context, payload P) error) any             // typed adapter

type Task struct { // schedule
	Name string // "<module>.<task>"
	Cron string
	Per  Per    // Installation or EachTenant
	Job  string // job name to dispatch
}
```

- Registration feeds `facades.Queue().Register` and `facades.Schedule()`; every task gets `OnOneServer()`.
- The adapter restores the scope, sets `Causation`, maps `errs` to Goravel `ShouldRetry`, and records the idempotency key in `core_idempotency` (one small table shared with the API package).
- `EachTenant` walks `tenancy.Tenants.After` in pages and dispatches one job per tenant.
- Failed jobs use Goravel's failed-jobs table and `queue:retry`.

Module view:

```go
jobs.Jobs.Add(r, jobs.Definition{Name: "invoices.remind", Handle: jobs.Handler(remind), Unique: true})
jobs.Schedule.Add(r, jobs.Task{Name: "invoices.remind_daily", Cron: "0 7 * * *", Per: jobs.EachTenant, Job: "invoices.remind"})

err := jobs.Dispatch(ctx, "invoices.remind", Remind{InvoiceID: id}, jobs.Options{Key: "remind:" + id})
```

Deleted: `contracts/jobs.go`, `contracts/job_runner.go`, `target/jobs.go`'s optional runner (targets run the Goravel worker as a runner).

### 6.4 `data` — data out and data in (G-040 … G-046, ADR-11)

Why: reports, exports, document merge, API reads, sync and imports all need "rows with a schema, under a permission, at any volume".

```go
package data

type Field struct {
	Name     string // "customer.name"
	Type     Type   // String, Int, Decimal, Money, Bool, Date, DateTime, Ref, JSON
	Label    string // translation key
	Nullable bool
	Key      bool   // part of the natural key (imports match on it)
	Ref      string // subject kind when Type == Ref
}
type Schema struct{ Version int; Fields []Field }

type Op uint8 // Eq, Ne, Lt, Lte, Gt, Gte, In, Contains, Between
type Filter struct{ Field string; Op Op; Value []string }

type Query struct {
	Fields  []string
	Filters []Filter
	Sort    []string // declared sorts only; default = key order
	After   string   // opaque cursor
	Limit   int      // 0 = stream to the end
}

type Record struct {
	Key    string
	Values []Value // aligned with Query.Fields (or Schema.Fields)
}
func (r Record) Cursor() string

type SourceInfo struct {
	Name       string // "<module>.<source>"
	Label      string
	Schema     Schema
	Permission string
	Filterable []string
	Sortable   []string
	Subject    string // subject kind of a row, when rows are records
}

type Source interface {
	Info() SourceInfo
	Read(ctx context.Context, q Query) iter.Seq2[Record, error] // pulled by the consumer: bounded memory, natural back-pressure
}

type Mode uint8 // Insert, Upsert, Update
type TargetInfo struct {
	Name       string // "<module>.<target>"
	Label      string
	Schema     Schema
	Permission string
	Modes      []Mode
	BatchSize  int // rows per Write and per transaction; default 500
}

type RowError struct{ Line int64; Field, Code, Message string }
type Summary struct{ Read, Created, Updated, Skipped, Failed int64 }

type Options struct {
	Mode   Mode
	DryRun bool
	RunID  string // idempotency and resume
	OnError ErrorPolicy // Stop or Skip
}

type Target interface {
	Info() TargetInfo
	// Write validates and applies one batch in one transaction. With DryRun it validates only.
	// It must be idempotent for the same (RunID, first line of batch).
	Write(ctx context.Context, opt Options, firstLine int64, batch []Record) (Summary, []RowError, error)
}

type Codec interface {
	Name() string // "csv", "ndjson", "xlsx"
	MediaTypes() []string
	Reader(r io.Reader, s Schema) (iter.Seq2[Record, error], error)
	Writer(w io.Writer, s Schema) (RecordWriter, error)
}
type RecordWriter interface{ Write(Record) error; Close() error }

type Registry interface { // binding "core.data", facade facades.Data()
	Source(name string) (Source, bool)
	Target(name string) (Target, bool)
	// Read checks the permission, then streams.
	Read(ctx context.Context, name string, q Query) (iter.Seq2[Record, error], error)
	Export(ctx context.Context, name string, q Query, codec string, w io.Writer) (int64, error)
	Import(ctx context.Context, name string, codec string, r io.Reader, opt Options) (Run, error)
}

type Run struct {
	ID       string
	Summary  Summary
	Done     bool
	NextLine int64  // resume point
	Errors   string // storage path of the NDJSON error file
}
```

How large volumes work:

- **Out:** `Read` returns a pull iterator. The source uses `database.Keyset`; one page is in memory at a time; the HTTP writer or codec pulls the next row only when the previous one is flushed.
- **In:** `Import` reads the codec stream, cuts batches of `BatchSize`, calls `Write` once per batch, writes a checkpoint (`core_data_runs`: run id, next line, summary) after each batch and appends row errors to a file on a Goravel disk. Memory is one batch. A crash resumes from `NextLine`; replays are safe because `Write` is idempotent per `(RunID, firstLine)`.
- Big imports run as a job (`core.data.import`) so workers, not web requests, carry them.

Formats: core ships `csv` and `ndjson` (standard library only). `xlsx` comes from a data-formats package through `data.Codecs`. A REST or webhook surface over sources and targets belongs to the API package (section 9), not core.

Module view:

```go
// data out
data.Sources.Add(r, invoiceSource{})

func (invoiceSource) Read(ctx context.Context, q data.Query) iter.Seq2[data.Record, error] {
	return func(yield func(data.Record, error) bool) {
		db, err := database.Scoped(ctx)
		if err != nil { yield(data.Record{}, err); return }
		for row, err := range database.Keyset[entities.Invoice](db.Query(), []string{"id"}, data.PageOf(q), cursorOf) {
			if !yield(toRecord(row, q.Fields), err) { return }
		}
	}
}

// data in
data.Targets.Add(r, invoiceTarget{})

// consume (a reports package; knows no invoice type)
rows, err := facades.Data().Read(ctx, "invoices.invoices", data.Query{Fields: []string{"number", "total"}})
for rec, err := range rows { /* … */ }
```

Replaces `contracts/data.go`, `read_sources.go`, `data_schema.go`, `reports.go`, `readsource/`.

### 6.5 `storage`, `authz`, `i18n`, `observe`, `target`

**`storage`** (today `filesystem/`): the same locking and S3 fixes. Rule: a disk is a Goravel disk. A native device registers a disk driver named `device` in `config/filesystems.go`; nothing else in core changes (G-097).

**`authz`**: Gate glue only.

```go
package authz

func Register(app foundation.Application)                 // defines one Gate ability per declared permission
func Require(permission string) http.Middleware           // 401/403 through errs
func Allows(ctx context.Context, permission string, s ...subject.Ref) (bool, error) // entitlement, then security.Permissions
```

No SQL. No import of `http` or `module` internals. Record-level rules use Goravel policies or the `subject` argument.

**`i18n`** (G-140 … G-143): module catalogues (`i18n.Catalogues`, each an `fs.FS` with its namespace) are merged into one filesystem given to Goravel through `app.lang_fs`; text is read with `facades.Lang(ctx)`. Core adds `i18n.Resolver` (optional binding `i18n.resolver`) for per-tenant and per-user locale, and CLDR plural categories in `blocks/labels`.

**`observe`** (G-010, G-133 … G-136, ADR-12):

```go
package observe

type CheckKind uint8 // Liveness, Readiness
type Check struct {
	Name string // "<module>.<check>"
	Kind CheckKind
	Run  func(ctx context.Context) error
}

func Logger(ctx context.Context) log.Log // Goravel log with tenant, actor, correlation, module from scope
func Span(ctx context.Context, name string) (context.Context, func(err error)) // Goravel telemetry tracer
func Counter(name string) Counter                                               // Goravel telemetry meter
```

Core registers: HTTP middleware (span, access log line, `http.server.duration`), job and event spans with trace context carried in the scope, database connection checks, `/healthz` (liveness) and `/readyz` (all readiness checks; 503 lists failing names).

**`target`** (G-120 … G-124, ADR-13):

```go
package target

type Capability string
const (
	LocalStore  Capability = "store.local"  // app database on this machine
	RemoteStore Capability = "store.remote" // app database elsewhere
	Embedded    Capability = "app.embedded" // application runs in this process
	Background  Capability = "background"   // queue worker and schedule run in this process
	Sync        Capability = "sync"         // event log is exchanged with a server
	Device      Capability = "device"       // device services available
)

type Mode struct {
	Name         string // "server", "local", "client", "remote-db", "synced"
	Capabilities []Capability
}
type Definition struct {
	Name  string // "native"
	Modes []Mode
}

func Current(app foundation.Application) (Definition, Mode)
func Has(app foundation.Application, c Capability) bool
```

The server is a target like any other (`server` mode: `Embedded` and `Background`; it has neither store capability, because where a server's database runs is not inferred: ADR-22 R27.2). Mechanisms ask `target.Has`, never compare mode names. Targets are declared in their manifest (`target.files`, `target.modes`; ADR-20 R4), not through `init()` or a provider. Inertia paths leave `target` (the kit installer sets them).

## 7. Delivery (L4)

### 7.1 `http/*`

Split of today's flat package (details in `proposed-structure.md`):

| Package | Holds |
|---|---|
| `http/respond` | `Error`, `JSON`, `Created`, `NoContent`, `Redirect`, content negotiation |
| `http/middleware` | scope (identity → tenant → locale), correlation, security headers, CSRF wrapper, body limit, access log |
| `http/pipeline` | fixed order; reads the `pipeline.Middleware`, `BodyLimits`, `Paths` and `Routes` points |
| `http/server` | timeouts, failure page |
| `http/session` | database, file and Redis session drivers |
| `http/form` | flash, old input, validation messages over Goravel validation |

Removed from core HTTP: workspace framing (now shells and areas in `ui`), brand stylesheet (now `ui.theme`), help reader (now a default page), support banner, Directory registers, calendar URL, bearer credentials, public forms, CSV response (now `data.Export`).

### 7.2 `ui` and `ui/transport` (G-110 … G-118, ADR-14)

The contract stays as it is (pages, models, actions, typed options, manifest, digest, codegen). Changes:

1. **Standard vocabulary.** `ui/std` defines the type ids every kit must render:

```go
package std

var (
	TextField    = ui.DefineType(ui.TypeSpec[TextOptions]{ID: "std.field.text", Version: 1, Family: ui.FieldFamily})
	ChoiceField  = …   // std.field.{text,textarea,number,money,date,datetime,choice,boolean,reference,file}
	TextColumn   = …   // std.column.{text,number,money,date,datetime,badge,reference,boolean}
	TextFilter   = …   // std.filter.{text,choice,date_range,number_range,boolean,reference}
	StatWidget   = …   // std.widget.{stat,list,chart,attachments}
	Button       = …   // std.action.{button,menu_item,bulk}
)
```

A module that uses only `std.*` runs on every kit. A kit may add its own namespaced types (`react.workspace.scheduling`); a module that uses them declares the kit in its manifest (`ui.special`).

2. **Conformance.** `ui/conformance` holds kit-neutral fixtures (one compiled application using every `std.*` type, with expected wire JSON) and a checklist a kit's CI runs.
3. **Kit selection** is application configuration (`config/ui.go`: `kit`, `build`), written by the kit's installer. Core tooling has no kit name.
4. **Transport.** `ui/transport` (today `uihttp`) stays the Inertia adapter; Inertia is shared by React and Vue kits. It passes the page owner's catalogue to the client (G-114) and renders errors through `errs`.
5. **Host capabilities.** `ui.Response` gains `host: {capabilities: []string, regional: {...}}` so pages learn about device features and formats without a kit-specific prop (G-123).
6. Schema v1 is frozen at core v1.0.0.
7. **Shells, areas and default pages** (ADR-15). A shell is a typed, kit-rendered frame, a `ui` family like fields and pages:

```go
package ui

const ShellFamily Family = "shell"

type Region string // "primary_nav", "top_bar", "user_menu", "dock", "banner", "footer"

// AreaDefault lets a module ask for an area it needs (a parent portal, a till).
// The application decides which shell renders it.
type AreaDefault struct {
	Name  string  // "workspace" (default), "admin", "portal", "public", "kiosk", "pos"
	Shell TypeRef // suggested shell, e.g. std.shell.public
	Home  PageID
}

// ShellItem fills a region of any shell that has it.
type ShellItem struct {
	Key        string  // "<module>.<name>"
	Area       string  // "" = every area
	Region     Region
	Type       TypeRef // std.action.menu_item, std.widget.badge, or a kit or product type
	Label      Message
	Route      RouteName
	Data       ModelID // live data, e.g. unread count
	Permission PermissionID
	Order      int
}

var (
	Areas      = extension.Define("ui.areas", extension.Options[AreaDefault]{Key: func(a AreaDefault) string { return a.Name }, Keys: extension.SharedKeys})
	ShellItems = extension.Define("ui.shell_items", extension.Options[ShellItem]{Key: func(i ShellItem) string { return i.Key }})
)
```

`ui/std` adds `std.shell.workspace` (sidebar, top bar, dock), `std.shell.public` (header and footer) and `std.shell.focus` (no chrome: wizards, kiosks, sign-in). A page declaration has an `Area` (default `workspace`), never a layout.

The application maps areas to shells; tenants and users adjust within the options the shell type allows:

```go
// config/ui.go (written by the kit installer, edited by the product)
"kit": "react",
"areas": map[string]any{
	"workspace": map[string]any{"shell": "std.shell.workspace", "home": "core.home",
		"options": map[string]any{"dock": true, "sidebar": "collapsible"}},
	"portal": map[string]any{"shell": "school.shell.parent_portal", "home": "school.portal.home"},
	"public": map[string]any{"shell": "std.shell.public", "home": "cms.home"},
},
```

Resolution per request: area config → tenant setting `ui.shell.<area>` → user settings for options marked personal (sidebar state, dock order, theme, pins, home layout).

A product with its own shell ships a product package: it defines the type, ships a renderer per supported kit, and sets the area in its default config. Core and modules are unchanged.

```go
// package school (a product package)
var ParentPortal = ui.DefineType(ui.TypeSpec[PortalOptions]{ID: "school.shell.parent_portal", Version: 1, Family: ui.ShellFamily})
```

Default pages contain no visual code: each is a Go description, a route and a handler (ADR-15, "What a default page is"). The description is compiled once at boot; per-user arrangement and figures travel as response data. They are described with `std.*` only, registered by core, and can be turned off (`ui.default_pages=false`): `core.home` (widgets from `ui.Widgets`, layout from setting `ui.home.layout`), `core.apps` (from `ui.Navigation`), `core.help` (from `ui.Help`), `core.search` (from `search.Providers`), `core.preferences` (user-level settings marked `Personal`).

Theme: brand values are tenant settings (`ui.brand.*`). The kit's Go package provides capability `ui.theme` (`func(ctx, brand map[string]settings.Value) ([]byte, error)`), and core serves `/theme.css` from it under the strict CSP. Token names belong to the kit.

Module view:

```go
ui.Pages.Add(r, ui.Module{ID: "invoices", Resources: []ui.Resource{{
	ID: "invoice", Models: models, Pages: []ui.PageDeclaration{
		ui.List("invoices.list", ui.ListPage{
			Columns: []ui.Column{
				ui.NewColumn(std.TextColumn, "number", ui.Msg("invoices.fields.number")),
				ui.NewColumn(std.MoneyColumn, "total", ui.Msg("invoices.fields.total")),
			},
		}),
	},
}}})
ui.Navigation.Add(r, ui.NavItem{Key: "invoices.list", Label: "invoices.title", Route: "invoices.index", Permission: "invoices.items.view"})
```

### 7.3 `console`

In-app Artisan commands only, all Goravel `console.Command`: `module:list`, `module:check`, `module:describe`, `module:purge`, `events:*`, `data:export`, `data:import`, `health:check`, and generators `make:event`, `make:listener`, `make:job`, `make:source`, `make:target`, `make:point`, `make:policy` (section 11). Out-of-app work (create, add, remove, upgrade, bench) stays in `cmd/gorazana` on one engine.

## 8. Composition (L5)

`providers.CoreProvider` binds: `core.modules`, `core.subjects`, `core.events`, `core.data`, `settings.reader`, `settings.writer`, `settings.store` (table `core_settings`), the defaults for `tenancy.stores`, `tenancy.tenants`, `entitlement.checker`, `audit.recorder`, `search.searcher`; registers core migrations, commands, health checks and routes (`/healthz`, `/readyz`, `/theme.css`, the UI schema route, the default pages, the static fallback).

`facades` keeps only core's own accessors, each one line over the container:

```go
func Modules() module.Registry
func Subjects() subject.Registry
func Events() events.Publisher
func Data() data.Registry
func Permissions() security.Permissions
func Settings() settings.Reader
func Audit() audit.Recorder
func Must[T any](capability string) T
func Optional[T any](capability string) (T, bool)
```

Goravel's facades (`Orm`, `Cache`, `Queue`, `Event`, `Storage`, `Lang`, `Gate`, `Log`, `Schedule`, `Validation`, `Telemetry` …) are imported from `github.com/goravel/framework/facades`. Core's safety wrappers (safe ORM, guarded config) are installed as container bindings so the Goravel facade returns the wrapped instance (G-177, ADR-10).

## 9. What leaves core, and where it goes

| Content | Destination | Reason |
|---|---|---|
| `contracts/{finance,services,teaching}` and tests; `calendar.go`, `cms.go`, `comments.go`, `reports.go`, `workflow.go` | `docs/contracts-staging/<package>/` in core until an owner package exists, then that package | Zero users anywhere. Keeping the text avoids losing design work |
| `contracts/hr`, `blocks/payaccount`, payroll registry | `docs/contracts-staging/people/`, `…/payroll/` | Business |
| `contracts/pipelines`, conversion registry | `docs/contracts-staging/pipelines/` | Business |
| `contracts/facts`, `module/rules_fields.go`, `fieldstore/` | `docs/contracts-staging/customfields/` (blocks `rules` and `fields` stay) | No consumer yet |
| `access.*` bindings, SSO, sign-in options, member and auto accounts, API permission catalogue, `support/qr`, permission seed SQL | **defender** | Identity specifics |
| `tenancy.*` licensing, platform site, snapshots, restores, URLs, retained tables, `DetachAccountForeignKeys`, `LandlordPool`, `TENANT_*` env, tenant e2e specs, `support/media` use | **tenancy** (media → files package) | Tenancy specifics |
| `outbox/`, `sync` manifest block semantics | **gorazana/sync** (new; until then native `internal/syncproof`) | Device sync |
| `contracts/device.go` | `core/target` | Read by the target mechanism |
| `workspace/*` preferences, pins, visits (6 tables) | **core settings** (`core_settings`, user and tenant levels); one-time data migration | They are setting values (ADR-15) |
| Launcher, home, help reader, search fallback | **core default pages** described with `std.*` (`ui/corepages`), switchable off | Read only core extension points |
| Shell layouts, `resources/js/pages`, `brand/` token vocabulary and stylesheet | **ui-react** (and every later kit); theme through capability `ui.theme` | Presentation |
| Tenant switcher, tenant switch route | **tenancy**, as a `ui.ShellItem` | Tenancy specifics |
| Product-specific shells, dashboards, navigation grouping | **product packages** | Per product (ADR-15) |
| `resources/js/{components,layouts,lib}`, `resources/styles`, tokens, icons, React/Vite stubs, `DefaultUIKit` | **ui-react** | Kit content |
| `http/bearer.go`, `contracts/api.go`, `module/api_operations.go` (OpenAPI) | **gorazana/api** (new) | External API is an extension, not core |
| `contracts/{directory,documentation,privacy,reference,numbering,messages,backup,support}.go` and their `http` helpers | `docs/contracts-staging/<package>/` or the owning package when it is public | Module-specific |
| `support/xlsx` | **gorazana/data-xlsx** (codec) or staging | Format plug-in |
| `profiles/education.json`, product scripts in `stubs/scripts` | product repository | Product choice |
| `console/moduletools/moduleops`, `console/moduletools/setup`, `starter:init` | deleted | Second engine and starter wizard |
| Evidence, screenshots, phase proofs under `docs/` | `gorazana/records` (or deleted) | Not part of a library |

`docs/contracts-staging/<package>/` holds the moved Go files unchanged (as `.go.txt` so they do not compile into core) plus a README naming the future owner. Lane B3's planned contracts inventory should point here.

## 10. What is deleted outright (YAGNI)

| Item | Evidence of no use |
|---|---|
| `contracts.Outbox`, `PendingOutbox`, `JobStatistics`, `AuditReader`, `SearchIndex`, `FileStore`, `FileScanner`, `FileSnapshots`, `FileRestores`, `ExchangeConnector`, `SecretProvider`, `BackupStatistics` | zero users |
| About 45 exported names in `module/` (G-031) | zero users |
| `fieldstore/`, `blocks/payaccount`, `support/xlsx` as core packages | zero importers |
| 24 facade re-exports | duplicate Goravel |
| `contracts.Mailer`, `contracts.Translator`, job contracts | duplicate Goravel |
| `kernelModules`, `baseModules`, reserved foreign route prefixes, `access`/`auth` special cases | replaced by manifest data |
| `starter` field and tooling | legacy |
| `module.Reset`, package-level registry | replaced by container binding |

## 11. Developer experience

- **Facades:** a package exposes its own facade in `facades/` exactly as today (`func Posting() contracts.Posting { return corefacades.Must[contracts.Posting]("invoices.posting") }`).
- **Generators** (Goravel console, write into the package the command is run from): `make:event`, `make:listener`, `make:job`, `make:source`, `make:target`, `make:point`, `make:policy`, `make:subject`. Each writes the type, the registration line, a fake-based test, and the translation keys.
- **Scaffold** (`new-package`) produces: `module.go` (3 lines), `module.json` v2, `providers/`, `domain/`, `usecases/`, `contracts/` (ports the package consumes), `database/`, `http/`, `ui/` (described pages with `std.*`), `resources/lang/`, `tests/` using `testing/fakes`.
- **Docs:** one page per mechanism in `docs/guide/`, each with the three snippets "declare, provide, consume", generated catalogue pages for events and data sources (`module:describe --docs`).

## 12. Testing

```go
// a package's unit test: no database, no HTTP, no other package
func TestPostPublishes(t *testing.T) {
	app := fakes.App(t,                      // in-memory registry, events, data, subjects
		fakes.Actor(7, "invoices.items.edit"), // security fake with these permissions
		fakes.Tenant(3),
	)
	uc := usecases.New(app)
	require.NoError(t, uc.Post(app.Context(), "42"))

	app.Events.AssertPublished(t, "invoices.invoice.posted", func(e events.Envelope) bool {
		return e.Subject.ID == "42" && e.Scope.Tenant == 3
	})
}

// a provider package proves it satisfies a core port
func TestIdentityContract(t *testing.T) {
	securitytest.Identity(t, func(t *testing.T) security.Identity { return oidc.NewIdentity(testConfig(t)) })
	securitytest.Permissions(t, newPermissions)
}
```

| Piece | Location | Content |
|---|---|---|
| Fakes | `testing/fakes` | one in-memory fake per port and mechanism; `fakes.App` wires them |
| Contract suites | `contracts/<port>/contracttest`, `events/contracttest`, `data/contracttest` | exported `func Xxx(t, factory)` any provider or source can run |
| Bench | `testing/bench` (today `testbench`) | disposable real app; uses the same fakes for unbound capabilities |
| Architecture rules | `testing/archtest` | importable by packages: `archtest.Package(t)` checks a package against the public rules |
| HTTP helpers | `testing/featuretest`, `testing/inertiatest` | neutral client; no sign-in or tenant flows |

## 13. Scale notes

| Concern | Answer in this design |
|---|---|
| SQLite single user | single store default; relay and workers run in-process; SQLite paths use the single-writer assumption |
| PostgreSQL, many workers | deliveries claimed with `SKIP LOCKED`; jobs on Goravel queue (Redis or database driver); schedule `OnOneServer` |
| Many tenants | no per-tenant goroutine or global list; walks are paged (`Tenants.After`); cache keys via `scope.CacheKey` |
| Read replicas | Goravel connection `read`/`write` config; `database.Scoped` leaves it intact; `data.Source` may ask for a read connection |
| Many nodes | no in-process state is authoritative: registry is rebuilt at boot from the same module list; sessions must use database or Redis (boot check refuses file sessions when `app.nodes > 1`) |
| No global locks | only per-delivery row locks and Goravel cache locks with expiry |
| Idempotency | events: listener + event id; jobs: key; imports: run id + line; HTTP writes (API package): `Idempotency-Key` header on the shared table |
