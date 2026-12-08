# Architecture tests

The rules to enforce automatically, so the structure holds without reviewers remembering it. Today the repository has ownership and naming checks but no layering, import or API-surface test; comments refer to a `tests/architecture` directory that does not exist (`current-state.md`, G-078, G-172).

## 1. Where the tests live and how they run

| Item | Choice |
|---|---|
| Package | `testing/archtest` in core |
| Entry points | `archtest.Core(t)` (core's own test) and `archtest.Package(t, archtest.Options{…})` (any package calls it from one test file) |
| Loader | `golang.org/x/tools/go/packages` for imports and types; `go/ast` for word and shape rules |
| CI | A separate job `architecture` in `ci.yml` running `go test ./testing/archtest/...`; and a line in the generated package workflow |
| Roll-out | Step 1 of the migration plan: report-only, with a committed baseline of known violations per rule. A rule fails only on violations not in its baseline. Each migration step shrinks baselines; a step that deletes old code deletes its baseline records in the same PR. At the end state (step 24) baselines must be empty |
| Allow-list | `testing/archtest/allow.yaml`: one entry per exception with rule id, path, reason, owner, removal step. An entry without a reason fails |

## 2. Rules for core

### A. Layers and imports

| Id | Rule | Check |
|---|---|---|
| A-1 | Layer direction: L0 `kernel/*`, `blocks/*` → L1 `contracts/*` → L2 `module/*` → L3 mechanisms → L4 `http/*`, `ui/transport`, `console` → L5 `providers`, `facades`. A package imports only lower layers and the same-layer peers listed in `layers.yaml`. Approved peers (ADR-19): `kernel/scope → kernel/errs`; `kernel/subject → kernel/errs, kernel/scope, kernel/extension`; `blocks/fields → blocks/rules`. Nothing else without a reviewed entry. Further approved peers (ADR-22 R31): `module → module/manifest`; `console/moduletools/catalogue → module, module/manifest` (the catalogue is L2); `database/inspection → database`; `console → console/moduletools/purge, http/pipeline`; `uihttp → http/pipeline`; and, until step 20, `providers → workspace/providers`, `workspace/database/migrations/tenant → database`, `workspace/http/controllers → http, http/pipeline`. Step 15 (ADR-23 R45, R60.3, R60.5): L1 `contracts/tenancy → contracts/security`, `contracts/units → contracts/security`; L3 `database → requestcontext, requestmemo` (`requestcontext` imports only the standard library and Goravel `contracts/http`, `requestmemo` only the standard library and `kernel/*`) | Import graph against `layers.yaml` |
| A-2 | L0 imports only the Go standard library and `golang.org/x/text` | Import list |
| A-3 | L1 imports only L0 and the standard library, plus two permanent L1 peers listed in `layers.yaml`: `contracts/tenancy → contracts/security` and `contracts/units → contracts/security` (ADR-23 R45, R60.3); an imported L1 peer imports only L0; no other L1 peer exists. No Goravel type in a port signature. One expiring `allow.yaml` exception: `contracts/api.go` (step 21) imports `contracts/security` for `security.Permission` (ADR-22 R31.2) | Import list; exported signatures; the L1 entries of `layers.yaml` peers equal the two pairs |
| A-4 | `module/manifest` imports only the standard library | Import list |
| A-5 | No import cycle between top-level packages, including through test packages. Findings are keyed by top-level pair (`from → to`): a new import along a pair already in the baseline is not new; a new pair that closes a cycle fails (ADR-19). A pair on a cycle is a finding only when one of its import occurrences is not directional: directional means to a lower layer or an approved peer, from tooling to L0–L2, from test support to anything, or of test support from a test file. Production imports that are not directional are reported by A-1 and A-6; A-5 adds test files and packages without a layer (ADR-22 R31.5) | Graph |
| A-6 | `internal/*` and `cmd/*` never import L3–L5; L0–L5 never import `internal/*` or `cmd/*`. Pure helpers that both sides need live in L0–L2 (`module/manifest`: key and group grammar; `module`: ranges, `CoreVersion`, `CheckManifests`); file-system helpers stay in `internal/*` and reach L4 only as explicit inputs (ADR-22 R13) | Import list |
| A-7 | Non-test code never imports `testing/*`, `*/fake`, `*/contracttest`, or the standard `testing` package. `featuretest` counts as a testing path element: `http/featuretest` is test support, layer −3 (ADR-22 R31.3) | Import list |
| A-8 | `ui` and `ui/std` import only L0 | Import list |

Current violations these would report: `contracts → workspace/domain`, `module → contracts/hr`, `module → workspace/...`, `authz → http`, `http ↔ workspace`, `http/featuretest` importing `testing` in a non-test package.

### B. No module specifics in core

| Id | Rule | Check |
|---|---|---|
| B-1 | Forbidden words in Go identifiers, string literals and file names outside `docs/` and the upgrade rule table: `landlord`, `defender`, `starter`, `payroll`, `finance`, `teaching`, `cohort`, `invoice`, `hr` (as a path element) | AST and path scan, case-insensitive, word boundaries |
| B-2 | No string literal equal to another module's permission, binding, route or component: patterns `access.*`, `"/login"`, `"/logout"`, `"/account"`, `"/admin/…"`, `"<x>/auth/Login"` | String literal scan |
| B-3 | Every binding-name constant in core starts with a reserved owner (`core.`, `security.`, `tenancy.`, `settings.`, `entitlement.`, `audit.`, `notify.`, `search.`, `files.`, `backup.`, `target.`, `ui.`, `units.`) | Constant scan for `Binding` suffix |
| B-4 | Core migrations create only tables named `core_*` or `sessions` | Parse migration files |
| B-5 | No hard-coded module key lists (maps or slices of module keys) | AST: composite literals of string keys matching installed companion keys |
| B-6 | `contracts/` has only the ten approved port folders (`audit`, `backup`, `entitlement`, `files`, `notify`, `search`, `security`, `settings`, `tenancy`, `units`) and, at the end state, no Go file at its root; until then only the root files of ADR-24 R86's shrinking list for the release | Directory listing |
| B-7 | No unit kind (`organisation`, `department`, `team`, `campus`, `branch`) appears as an identifier or literal in core; core says unit | AST and literal scan |

### C. Consumer-owned interfaces and capability shape

| Id | Rule | Check |
|---|---|---|
| C-1 | An interface in `contracts/*` has at most 5 methods | Type info |
| C-2 | Every method of a port takes `context.Context` first, except (a) a pure accessor: no parameter, one result of a value type, in any port; (b) a keyed accessor `M(name string) string` (one `string` parameter, one `string` result) in a view interface, one whose every method is (a) or (b), takes no context and returns no error, such as `security.Request` (ADR-23 R59.1) | Signatures; a keyed accessor is checked against the whole method set of its interface |
| C-3 | No `any`, `interface{}` or `map[string]any` in exported port signatures or exported struct fields of L0–L1, except `events.Event.Payload`, `jobs` payloads, `settings.Definition.Default`, `settings.Definition.Validate func(value any) error`, the method `(settings.Value).Decode(into any) error` (ADR-20 R8), the function `settings.Length(min, max int) func(value any) error` (ADR-22 R27.8) and the exact ADR-19 extension boundary below | Type info with allow-list |
| C-4 | Every port package has a `fake` and (for provider-implemented ports) a `contracttest` sub-package, and the fake passes the contract test; the mechanisms `jobs`, `observe`, `data`, `events` have the `fake`/`contracttest` folders ADR-24 R61 lists | Directory check plus running the suite |
| C-5 | No type assertion from one port interface to another exported interface (optional behaviour must be a capability) | AST: `x.(pkg.Iface)` where both are in `contracts/*` |
| C-6 | Core never implements a port for a specific provider and never issues SQL against a table it does not migrate. A single `SELECT` statement reading an engine catalogue (`sqlite_schema`, or a name qualified with `pg_catalog` or `information_schema`) is not such a table; writes to them and unqualified catalogue names are still reported (ADR-22 R22) | Scan for table names in string literals and `TableName()` methods against B-4's list |
| C-7 | Identifiers for actors and tenants use `scope.ActorID` and `scope.TenantID`, never bare `uint`/`uint64` in exported signatures named `userID`, `tenantID`, `actorID`; units are subject reference strings | Signature scan |

ADR-19 decision 1 requires an erased storage boundary in `kernel/extension`.
C-3 allows only the exact fields `Descriptor.Key func(any) string`,
`Descriptor.Validate func(string, any) error`, `Contribution.Item any`, and
the method `(*Point[T]).Descriptor() Descriptor` on the approved `Point[T any]`,
returning the same package's `Descriptor` struct, and the method
`(Descriptor).SameDefinition(Descriptor) bool` (identity of the `Define` call,
backed by one unexported pointer field; ADR-19 decision 1).
These exceptions do not allow extra untyped fields or methods, or other L0–L1
signatures and fields containing `Descriptor` or `Contribution`. Typed
`Options[T]` and type parameter constraints remain subject to the existing checks;
the scope of the port-interface checks is unchanged.

### D. One mechanism each

| Id | Rule | Check |
|---|---|---|
| D-1 | No exported package-level mutable variable except extension point definitions, binding-name constants and `embed.FS` | AST |
| D-2 | No package-level registry: `var x = New…()` holding registrations is forbidden; registrations go through `extension.Point` | AST with allow-list for `sync.Pool` and compiled regexps |
| D-3 | No `func init()` with side effects in non-test code | AST |
| D-4 | Errors returned across a package boundary in L3–L5 are `*errs.Error` or wrapped by it; `errors.New` at an exported return site is reported | SSA-light: return statements in exported functions |
| D-5 | `os.Exit` only in `cmd/*`; `panic` only in `Must…` helpers called during boot (boot ends when `(*module.Registry).Finalize` returns). `module.Of`, `module.For`, `extension.Define`, `(*Registry).Contribute` and the `subjects` package contain no panic (ADR-19) | AST |
| D-6 | Context values: only `kernel/scope`, `requestmemo` and `authz/permissionset` may call `context.WithValue` | AST |
| D-7 | Cache keys for scoped data are built with `scope.CacheKey` | Calls to Goravel cache `Put/Get/Remember…` whose key argument is not a `scope.CacheKey(…)` call are reported |
| D-8 | Every write of an integration event goes through `events.Publisher.Publish` with a transaction; no direct insert into `core_events` outside `events` | String and call scan |
| D-10 | Only `jobs` and `database` write `core_jobs`, `core_failed_jobs` and `core_idempotency` (ADR-24 R89) | String and call scan |
| D-9 | No legacy shapes (owner decision "No legacy"): no `// Deprecated:` comment, no type alias or forwarding package pointing at another core package, no exported function whose whole body calls another exported core function with the same parameters | AST |
| D-11 | Only `internal/system` constructs the System actor in core non-test code: a `scope.Actor` literal with `Kind: scope.System`, or `scope.System` used other than as an `==`/`!=` operand or `case` label, is reported; `kernel/scope`, `testing/**`, `contracts/*/contracttest`, `contracts/*/fake` exempt (ADR-23 R59.10) | AST |

### E. No Goravel duplication

| Id | Rule | Check |
|---|---|---|
| E-1 | `facades` exports only functions on the approved list (`Modules`, `Subjects`, `Events`, `Data`, `Permissions`, `Settings`, `Audit`, `Must`, `Optional`) | Exported names |
| E-2 | No interface in core whose method set equals or is a subset-by-name of a Goravel contract for queue, schedule, mail, cache, translation, validation, filesystem, hash or crypt | Compare method names against the Goravel contracts loaded from the module cache; allow-list for intentional shims |
| E-3 | Jobs, schedule, mail, cache, validation and rate limiting are reached through Goravel facades; core packages named `queue`, `mailer`, `cache`, `validator` are forbidden | Directory names; import use |
| E-4 | Every Artisan command implements Goravel `console.Command` and is registered through `console.Commands` | Type info |
| E-5 | Every shim over a Goravel defect is listed in `allow.yaml` with the upstream issue link | Allow-list completeness |

### F. Folder rules

| Id | Rule | Check |
|---|---|---|
| F-1 | No Go file at the repository root except `core.go` | Listing |
| F-2 | A package directory has at most 15 non-test Go files; a Go file has at most 600 lines | Counts with allow-list |
| F-3 | No directory named `util`, `utils`, `common`, `helpers`, `misc`, `support`, `shared`, `lib` | Listing |
| F-4 | No `go.mod` and no `.go` file below `docs/` (staged contracts are `.go.txt`) | Listing |
| F-5 | Every package has a `doc.go` whose first sentence starts with "Package <name>" and states its layer (`// Layer: L3`) | Parse |
| F-6 | Top-level directories are exactly the approved list in `proposed-structure.md` | Listing |
| F-7 | No committed binary, screenshot or evidence file outside `docs/guide/assets` | Extensions and size |
| F-8 | Test fixtures live under `testing/fixtures` or a package's own `testdata/` | Listing |

### G. Public API surface

| Id | Rule | Check |
|---|---|---|
| G-1 | The exported API of every non-`internal` package equals the committed snapshot `testing/archtest/api/<package>.txt` (format of `go doc -all` reduced to declarations) | Generate and diff |
| G-2 | A change to a snapshot that removes or changes a declaration requires, in the same commit, the matching rule in the release's `upgrade-package` rule set and a line in `CHANGELOG.md` under "Breaking". "New" is measured against the latest published release tag, not the pull-request base: a rule and line added by an earlier pull request of the same unreleased release count; a rule id or meaning from a published table does not. A change to a declaration that does not exist at that tag needs no rule (ADR-22 R26) | Diff inspection in CI |
| G-3 | After the end state (step 24) and from the first v1.x tag: removals and signature changes fail unless the module path major changed | `golang.org/x/exp/apidiff` against the last tag |
| G-4 | Binding names, extension point names, event names, error codes, core table names and the manifest and UI schemas each have a snapshot of their own | Generated lists and diff |
| G-5 | Total exported identifiers per layer stay under a budget (set from the end-state baseline plus 10 %) | Count |

### H. Scale and safety

| Id | Rule | Check |
|---|---|---|
| H-1 | No unbounded read in L3–L5: ORM `Find`/`Get` without `Limit`, `Paginate`, `Chunk`, `Cursor` or the keyset helper is reported | Call-chain scan with allow-list |
| H-2 | No exported function in L1–L3 returns `[]byte` for file content or accepts a slice of rows for import; streams (`io.Reader`, `iter.Seq2`) only | Signatures |
| H-3 | No `sync.Mutex`/`RWMutex` guarding state that must be shared across nodes (anything not listed as process-local in `allow.yaml`) | Listing of package-level and long-lived mutexes |
| H-4 | No SQL built by string concatenation with non-constant input | `go vet`-style analyzer |
| H-5 | Secrets: an exported field of an L1 type whose type is `string`, `[]byte` or a named string type and whose name is, or ends with, `Password`, `Passphrase`, `Secret`, `Token`, `Credential(s)`, `APIKey`, `AccessKey`, `SecretKey` or `PrivateKey` is forbidden; the bare identifier `Key` and boolean flags such as `Secret bool` are not secret-shaped (ADR-20 R9); settings marked `Secret` never appear in a `ui` payload | Type scan; a test on the transport |
| H-6 | Every `time.Now()` in L0–L3 outside `observe` is reported (use the injected clock) | AST. **Could**; start in report-only |
| O-1 | No call of `.Request(`, `.Response(`, `.User(` or `.WithContext(` on a Goravel log value in core; logging goes through `observe.Logger` (ADR-24 R72) | AST |
| O-2 | Request and correlation ids are generated only by `observe.NewID` (ADR-24 R75) | AST |

## 3. Rules a package runs (`archtest.Package`)

| Id | Rule |
|---|---|
| P-1 | A package imports no other module package except through that package's `contracts` or `facades` sub-package, and never its `internal`, `database`, `usecases` or `http` |
| P-2 | Layering inside a package: `domain` imports nothing of the package; `usecases` imports `domain` and `contracts`; `database` and `http` import `usecases`, `domain`, `contracts`; `providers` may import all |
| P-3 | Every name the package registers (permissions, events, jobs, sources, settings, tables, routes, error codes) starts with its module key. For tables, names published before v0.8.0 without the prefix are baseline records of the package (`Options.BaselineDir`); the host checks ownership (one declaring module per table), not spelling (ADR-22 R29.2) |
| P-4 | The manifest equals what the package registers: provided and required capabilities match provider `Relationship()`; each provided capability is bound by exactly one provider of the package; a capability one provider depends on and another provider of the package binds is in `requires`; each `module.Integration.Integrates()` name is an optional `requires` (ADR-21); scoped tables match scoped migrations. A relationship name is classified without other packages: `goravel.*` is framework; a `<key>.` binding not in `provides` is private; every other name is a capability (ADR-22 R27.10) |
| P-5 | Scoped models embed `database.Owned`; no query on a scoped table bypasses `database.Scoped` |
| P-6 | Every integration event published is in the package's catalogue with a payload type; every listener names catalogued events or patterns |
| P-7 | No import of `core/internal/*` or `core/testing/*` in non-test code |
| P-8 | `domain` and `usecases` import no Goravel package except contracts' value types |
| P-9 | The package does not rely on open mode: if it declares a permission it requires `security.permissions` |
| P-10 | The package calls `Add` on a Goravel `config.Config` only inside a `Configure(cfg config.Config) error` method and only on that parameter (ADR-22 R19) |
| P-11 | The package never constructs the System actor outside its `testing/` folder (the D-11 AST rule) and never calls `console.Artisan`; core puts System into every command's context (ADR-23 R59.10) |

The scaffold adds one file to every new package:

```go
package invoices_test

import (
	"testing"

	"github.com/gorazana/core/testing/archtest"
)

func TestArchitecture(t *testing.T) { archtest.Package(t, archtest.Options{Key: "invoices"}) }
```

## 4. Contract tests packages can run

| Suite | Proves |
|---|---|
| `contracts/security/contracttest` | `Identity` returns `Unauthenticated` for no credentials; `Permissions` is deny-by-default, honours tenant scope, `AllowsEach` agrees with `Allows`; `Catalogue.Sync` is idempotent |
| `contracts/tenancy/contracttest` | `Stores` isolates two tenants; `Locate` answers outside `Enter` (suspended: its store; moving: `Unavailable`); `After` pages without gaps or repeats; `Single(ctx)` is stable (ADR-23 R60.1, R60.8) |
| `contracts/files/contracttest` | Attach, list, open round-trip as streams; access follows the subject; purge on delete |
| `events/contracttest` | A listener is idempotent under double delivery; a source of events only publishes catalogued names with decodable payloads |
| `data/contracttest` | A source streams in stable key order, resumes from a cursor, honours filters and projection, refuses without permission; a target is idempotent per `(RunID, firstLine)`, reports row errors, writes nothing on dry run; a codec round-trips every type, null vs empty and the formula prefix (ADR-24 R79–R81) |
| `contracts/backup/contracttest` | `Take` with the same operation returns the same archive; installation scope is `Invalid` (ADR-24 R86) |
| `ui/conformance` | A kit renders every `std.*` type from the neutral fixtures |

## 5. First baselines to expect (from the audit)

| Rule | Known violations today |
|---|---|
| A-1 | 6 import directions (table in `current-state.md`, section 2) |
| B-1 | landlord and realm words (`landlord`, `member_*` realm, `platform`) across `contracts`, `console`, `http`, `module`, `workspace`, `database` |
| B-2 | about 20 literals (`/login`, `access.dashboard.view`, `access/auth/Login`, reserved prefixes) |
| B-3 | about 65 of 81 binding constants |
| C-1 | at least 7 interfaces over 5 methods |
| D-1 – D-3 | `module.current`, `target.available`, `uihttp` configuration, native's `init()` |
| E-1 | 24 facade re-exports |
| F-2 | `http` (34 files), `contracts` (36), `module` (31), `catalogue` (30+); 3 files over 1,200 lines |
| F-4 | 3 Go modules under `docs/ui/phase0/proof` |
| H-2 | `FileStore.Open`, `FileUpload.Data`, `ImportTarget.Plan/Apply`, `ReportSource.Rows` |
