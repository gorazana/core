# Upgrading a package to core v0.8.0

The initial step 5 staging cutover removes fourteen public import paths and 86
exported identifiers from the root `contracts` package. Their source and tests are
preserved as documentation in the 13 owner folders linked below. The
[release rule table](../../internal/upgradepkg/rules/v0.8.0.json) and
[Breaking changelog](../../CHANGELOG.md) list every exact removal.

The comparison reference for this unreleased cohort is the immutable Core
`v0.7.2` tag (`c3fd50a3`), not an intermediate Step-5 draft. The API snapshot
and release rule table must agree with that reference. Changes to APIs first
introduced within Step 5 do not create a published v0.7.2 removal.

This guide covers the staging removals, historical manifest conversion and
typed capability-version change, and provider integrations. The runtime, bootstrap and companion changes
belong to the same coordinated step 5 release and must be completed before
that release is published.

## Package placement

The manifest no longer contains `defaultGroup`. A first installation is published
at `modules/<key>` unless the operator explicitly supplies `gorazana add <package>
--group <group>`. One group flag applies to every newly installed package named in
that command. An installed package keeps its recorded group; use `module:move
<key> --group <group>` to move it.

`gorazana new-package` takes no group flag. Call `scaffold.RenderPackage(name,
importPath)` or `scaffold.RenderPackageStorage(name, importPath, storage)` without
the old group argument, and remove `scaffold.Data.DefaultGroup` references.
Application module rendering still takes an explicit placement group.

Historical schema-1 conversion drops `defaultGroup` and reports this placement
change for manual review. It does not move an application directory or rewrite
an existing installation's recorded group.

## Step-5 catalogue and diagnostic relocation

The catalogue consumer remains at `console/moduletools/catalogue` during Step 5,
with the approved L2 peers. Generated diagnostics construct the default store
inspector using `database/inspection.Default()`. Its connection profile reads
continue through `database.ConnectionProfile`, under the shared runtime
connection lock (R31.4, amendment #166); there is no second configuration reader.
Retained database values are assembled by the console caller, not the catalogue.
Catalogue wire representations and existing diagnostic checks are unchanged.
The module-description command receives its application explicitly.

The reviewed API snapshots describe the final cohort, not the temporary
intermediate locations. Intermediate Step-5 exports removed before publication
are not new published-v0.7.2 breaking changes.


<a id="purge-application-ownership"></a>
## Purge application ownership (R32.1)

Pass the owning application to both permission-prune helpers:

```go
authz.PrunablePermissions(ctx, app, module)
authz.PrunePermissions(ctx, app, module)
```

Construct the console command as `&console.ModulePurge{App: app}`. Its
`PurgeDependencies`, `PurgeTarget` and `LeftoverTarget` helpers take app as their
first argument. Close over that same application when supplying callbacks
to `purge.Permissions`; its callback types are unchanged. Planning, capability
resolution, ORM, schema and permission pruning must all use the same app.
A nil app is refused; owner validation remains first. Never substitute the
process-wide facade. Existing counts, transaction and grant ownership stay
unchanged. SeedPermissions and LandlordPermissionNames retain their existing
signatures until step 14.

<a id="workspace-key-ownership"></a>
## Workspace key ownership (R32.2)

Review every `contracts.WorkspaceApp` registration against its package manifest.
The app key must be exactly the installed module key or begin with that key
followed by a hyphen. For example, tenancy's `tenant-profile` becomes
`tenancy-profile`; the route, component, permission, translations, tenant_profiles
table and tenant_profile namespace do not change. Do not rename a valid key.

If a deployed module used an invalid key, add one installation migration and
one scoped migration, with the actual selected store's prefix. Skip a missing
table; propagate inspection failures. In each store, in a transaction, apply
these operations to the four preference tables (workspace_pins and
workspace_visits, member_workspace_pins and member_workspace_visits):

1. Delete old-key rows only when the same user (and tenant for member tables)
   already has a row with the new key. Keep the existing new-key row.
2. UPDATE the remaining rows SET app_key = newKey WHERE app_key = oldKey,
   using exact bound values and preserving position and visit time.
3. For workspace_settings and member_workspace_settings, replace only the
   exact quoted JSON token in settings, including order and hidden_apps lists.
   For tenancy the statement is:

```sql
UPDATE workspace_settings
SET settings = REPLACE(settings, '"tenant-profile"', '"tenancy-profile"')
WHERE settings LIKE '%"tenant-profile"%';
```

Use the equivalent member_workspace_settings statement in the scoped store.
These migrations must be idempotent, preserve existing new-key values and
unrelated apps (including tenant-profile-x), and make no schema change.
Do not introduce an alias, a former-key field or a Core rename API. Tenancy
ships its own migrations; other packages must choose their actual keys and
review their own stored preferences. The diagnostic is a manual advisory,
not an automatic rewrite of Go literals or database values.

## Applying the manual migrations

Use the CLI from the coordinated release on a clean package branch:

```sh
gorazana upgrade-package --to v0.8.0
```

Every staging removal produces a manual diagnostic with its release, rule ID,
file, line, column and guide anchor. A removed-package diagnostic points to the
import path, including blank, dot and renamed imports and imports with no
selector use. The CLI leaves these imports and their source bytes in place so
the owner can review any initialization behavior. The 86 root-package records
identify individual removed symbols; review each use of the remaining
`contracts` import before removing that import.

For each diagnostic, follow the owner section below, inspect the preserved
design, and choose the owning package's actual supported API. Adapt the caller
and its tests to that contract. Where a consumer needs another package, declare
its small interface locally, resolve the provider by its actual binding name,
and check the result. Imports and bindings require a published owner contract;
the staging folder does not establish either one.

The staged `.go.txt` files preserve design work and are not compilable packages.
Do not replace an import with a `docs/contracts-staging` path, assume an owner
repository exists, or add an old-name alias or forwarding package. Removing an
unused feature is also a manual application decision, especially when an old
blank import supplied initialization behavior.

After adapting the reported uses, rerun the same upgrade command and complete
its build, vet and test gates. Test every platform and build-tag configuration
your package supports. Earlier packages still apply the immutable
[v0.7.0 migration](upgrade-v0.7.0.md) before this release.

<a id="integrations"></a>
## Provider integrations

ADR-21 replaces `module.OptionalProvider` with `module.Integration` and its
`EnabledWithBindings() []string` method with `Integrates() []string`.
The listed capability names retain their meaning: the whole provider runs only
when every name is supplied by a provider that survives selection.

Before:

```go
var _ module.OptionalProvider = (*DocumentsProvider)(nil)

func (*DocumentsProvider) EnabledWithBindings() []string {
	return []string{"documents.reader"}
}
```

After:

```go
var _ module.Integration = (*DocumentsProvider)(nil)

func (*DocumentsProvider) Integrates() []string {
	return []string{"documents.reader"}
}
```

The upgrader renames exact imported type references and concrete local provider
methods whose Goravel `Register(foundation.Application)` and
`Boot(foundation.Application)` signatures are proved. It follows method object
identity for calls, method values and method expressions. Import aliases and
local type aliases are supported; unrelated names, comments and strings are
left unchanged. The planner does not execute providers or load dependencies.

An unresolved receiver, ambiguous declaration, unproved embedded owner,
type-dependent generic signature or conflicting `Integrates` member produces
a located blocking diagnostic. An embedded `OptionalProvider` field also
needs a manual migration of its field keys and references. An extended
interface that retains an explicit old method needs its complete contract
migrated together. These cases leave the integration renames for the supplied
package sources unchanged.
Resolve the reported owner or conflict manually, then retry. Other prepared
stage edits retain the command's existing failure-and-retry behavior. Verify
every supported platform and build-tag combination; the planner does not infer
which of competing source declarations should win.

**Every name returned by `Integrates` must also appear in that module's
manifest `requires` with `optional: true`.** Take its version range from the
actual interface authority described below. The rename does not manufacture
requirements, change capability versions or derive them from package releases.
Review existing requirements and add or correct them explicitly. For example,
if the published interface major is 2, the corresponding entry is:

```json
{"capability":"documents.reader","range":"^2","optional":true}
```

The CLI prints this requirement as advisory guidance at the resulting
`Integration` reference or `Integrates` declaration, including on retries.
Advisory guidance does not block a caller whose build, vet and tests pass.
The registry enforces the optional requirement at boot; test the provider with
the dependency both present and absent and include an integration chain.

`module.EnabledProviders`, `module.ValidateProviders` and
`module.ValidateRuntimeRequirements` have no independent replacements.
Their references remain blocking manual migrations to
`Registry.Providers(cfg)`. Create the registry from the Modules, bind it
before any provider registers, obtain its selected providers after root
configuration is available, and fail boot when `Finalize` reports errors.
Do not retain an old filter, call both selection paths, or add an old-name
adapter. `Registry.Providers` performs capability selection, the integration
fixpoint and configuration of surviving providers as one operation.

## Manifest

Schema 2 is the runtime and installation format for this release. Historical
schema-1 decoding belongs only to `gorazana upgrade-package`. Do not pass a
schema-1 document to the runtime decoder or retain a second runtime manifest
format.

The CLI plans each release stage before changing the package. A migration from
v0.6 first completes the v0.7 source changes and keeps schema 1 at that stage.
At v0.8 it validates the original manifest and selected Go module identity,
resolves the capability versions below, and validates the complete schema-2
result before writing the manifest, source edits, historical-table baseline and
Core requirement. The new required `package` value is the package's independently
selected Go module identity. An existing different identity is an error.
Schema-2 input keeps its existing capability versions and changes only the Core
compatibility range.

An unknown schema or unresolved capability stops that stage with a diagnostic
containing the file, line, column, rule ID and guide link. The failed planning
stage does not change the source, manifest, `go.mod` or `go.sum`, does not run
verification, and is not recorded as complete. Successfully completed earlier
stages remain. Correct the reported declaration or install the authoritative
provider, then rerun the same command. After valid changes are written, a
build, vet or test failure leaves the prepared stage in place for inspection
and retry, as in the v0.7 upgrader.

Conversion preserves the package key, package version, title, summary, kind
and licences. Historical storage table lists become `storage.installation`
and `storage.scoped`. Environment defaults retain their exact scalar values,
including absence, explicit null, false, zero and an empty string. UI page
declarations become `ui.special`. Runtime registrations, hooks and provider
construction must use the final Module and extension contracts in the same
cohort; converting metadata does not implement those Go changes for a package.

Three declarations require an explicit owner migration before automatic
conversion can continue:

- A module-key conflict needs a capability conflict declaration. Identify the
  actual conflicting contract instead of treating a package name as a capability.
- A native target must retain its four file fields and explicitly declare its
  modes under `target`. Follow ADR-20 R4 and the target owner's supported modes;
  the upgrader cannot infer a mode from file names.
- Native proof entity declarations move to native-owned `sync.json` beside the
  fixture's schema-2 `module.json`, with the same key, ID field, revision field
  and conflict policy. Core retains only `sync.events`; do not discard an entity
  declaration to make decoding pass.

### Historical table baselines

Published tables keep their physical names. Schema-1 conversion records each
unprefixed historical table as a P-3 finding in
`testing/archtest/baseline/P-3.json`, alongside the manifest and source edits.
It preserves unrelated existing baseline records and stops before writing if
an existing table record is malformed, repeated, stale or conflicting. A package
created with `new-package` starts with an empty P-3 baseline.

If your `archtest.Package` call sets `Options.BaselineDir`, select that same
directory **before the first schema-1 conversion**:

```sh
gorazana upgrade-package --to v0.8.0 --baseline-dir architecture/baseline
```

The directory is relative to the package root or an absolute path; the CLI
appends `P-3.json`. See the
[baseline record format](../../testing/archtest/README.md#existing-debt-and-new-violations).
Schema-2 input does not create historical exceptions. If conversion already
wrote records to the default directory, merge those generated table records
into the configured baseline without duplicating or replacing existing records;
changing the flag on a schema-2 retry does not recreate them.

A new unprefixed table still fails P-3. Removing or renaming a recorded table,
changing its storage scope, or repeating its record fails as a stale baseline.
Packages may retain valid historical table records indefinitely. Host checks
continue to enforce one owning module per physical table.

## Capabilities

Schema 1 has no interface versions. The conversion uses the ADR-20 R6 sources
in this order:

| Historical binding | Authoritative schema-2 result |
| --- | --- |
| A contract provided under the package's own key | Provided interface version `1.0`, the declared first schema-2 version of that own contract. |
| A live reserved Core contract | The current name and required major from the target Core release's [`module/manifest/capabilities.json`](../../module/manifest/capabilities.json), including any recorded previous name. |
| A removed contract recorded in that table | A located manual diagnostic linked to the owning migration section. No replacement name is invented. |
| A contract from another installed package | The required major from that provider's strict schema-2 manifest, with the selected module identity checked independently against its source `go.mod`. |
| Anything without one of these authorities | A located manual diagnostic and no changes for the stage. |

A package release such as `9.7.6` never supplies the interface version. For
example, an installed provider at that package release can declare interface
`2.4`; the generated requirement is `^2`. A historical provider manifest cannot
supply the missing version. Ensure the schema-2 provider is installed in the
module cache, or make the declaration manually from its published contract.
Ambiguous providers and malformed or mismatched authority documents fail closed.

The CLI obtains the Core table from the exact target release's verified module
source. Go metadata resolution uses private copies of `go.mod` and `go.sum` so
lookup cannot modify the package while its manifest is still being planned.
The table, provider manifests and source module identities must be regular
metadata files; symlinked metadata paths are refused.

`requires.modules`, `enhances`, `runtimeRequires` and `provides.corePorts` are
removed with informational notes because capability declarations now determine
dependencies. The published v0.7 migration rule bytes remain unchanged.

<a id="capability-api-version"></a>
## Capability interface versions in Go

The schema-2 `manifest.Capability.Version` field is a `manifest.APIVersion`.
This field first appeared during v0.8 development. The following examples
apply to early schema-2 adopters.
The Go value contains integer `Major` and `Minor` fields. Preserve the existing
interface version when replacing a string literal. Before:

```go
capability := manifest.Capability{
    Capability: "inventory.items",
    Version:    "1.0",
}
```

After:

```go
capability := manifest.Capability{
    Capability: "inventory.items",
    Version:    manifest.APIVersion{Major: 1, Minor: 0},
}
```

Update consumers that used string operations on the field as well. Core's
historical upgrader forms a requirement from an installed provider's strictly
decoded capability. Before, it extracted the major component from a string:

```go
major, _, _ := strings.Cut(provider.Version, ".")
requirement := manifest.Requirement{
    Capability: provider.Capability,
    Range:      "^" + major,
}
```

After, read the typed major directly:

```go
requirement := manifest.Requirement{
    Capability: provider.Capability,
    Range:      fmt.Sprintf("^%d", provider.Version.Major),
}
```

This is the same consumer change used by the historical upgrader. A provider's
interface version `5.6` still produces `^5`, regardless of its package release.
Callers that need the minor revision read `provider.Version.Minor` directly;
there is no need to format the value and split it again.

The JSON wire representation stays a major.minor string: `"version": "1.0"`.
Continue reading a complete manifest with `manifest.Decode`. For an isolated
JSON version, decode into the typed value and handle validation errors:

```go
var version manifest.APIVersion
if err := json.Unmarshal(rawJSON, &version); err != nil {
    return err
}
```

Here `rawJSON` contains a JSON string such as `"1.0"`, including its quotes.
`APIVersion` validates the components when decoding and marshaling. The actual
API has no exported `ParseAPIVersion` function or `String` method. Read `Major`
and `Minor` for Go logic, and use `encoding/json` when exchanging the JSON string.

These changes preserve the interface-version authorities described above. Core's
target-release capability table and each installed provider's schema-2 manifest
still supply their versions. The first schema-2 version of a package's own
historical contract remains `1.0` under ADR-20 R6; do not reset an existing
schema-2 version or derive an interface version from a package release.

Published v0.7 packages had no Go capability-version field to migrate.

<a id="store-inspection"></a>
## Store inspection before application boot

The diagnostic bootstrap discovers `module.StoreInspection` on each installed
Module value. Its `StoreInspector()` method constructs a passive
`module.StoreInspector`; construction must not read runtime configuration, open
stores, resolve container services or register providers. Configuration and
read-only store access happen inside `InspectTables(ctx, request)`.

Only one installed Module may own inspection. Multiple owners fail before any
factory is invoked. A failing or nil factory is an error. Without an owner, the
Core default inspects the default connection. Requested installation tables
produce an `InstallationStore` observation with placement `installation`.
Requested scoped tables or scoped migration signatures produce a `ScopedStore`
observation with placement `shared` for that same connection. Scoped signatures
come from its configured migration-history table; an absent history table has
no recorded signatures. The default must not create databases or directories
or modify schema or rows. An uninspectable store produces an error, not an
empty successful observation.

Direct users of `catalogue.ReadDatabaseDoctorRequest` and
`catalogue.WriteDatabaseDoctorResponse` must use the new module types:

| Previous field | New field or value |
|---|---|
| Request `Landlord` | `module.TableRequest.Installation` |
| Request `Tenant` | `module.TableRequest.Scoped` |
| Request `TenantMigrations` | `module.TableRequest.ScopedMigrations` |
| Result `Scope: "landlord"` | `module.InstallationStore` |
| Result `Scope: "tenant"` | `module.ScopedStore` |
| Result `TenantID uint` | `Tenant scope.TenantID` |
| Result `Placement: "landlord"` | `Placement: "installation"` |
| Result `Err error` | A sanitized `*errs.Error` |

`Present`, `Missing`, `Recorded`, `Connection`, `TenantStatus`, and the scoped
placements `shared`, `current`, `pending`, and `cleanup` retain their meanings.
A per-store error requires all three result lists to be empty. A method error
means incomplete enumeration, cancellation or an invalid request; keep any
partial observations and report the error. Include archived tenants and every
non-empty transfer placement. The observations are a point-in-time view.

The internal child protocol uses `installation`, `scoped` and
`scopedMigrations` request fields and `installation`/`scoped` observation scopes.
Unknown, duplicated, incorrectly cased or removed fields fail strict decoding.
The response serializes safe typed messages and fixed cancellation messages;
unclassified driver/factory error text and private causes are not forwarded.
The generated main dispatches this child before ordinary application boot.

The two release rules identify the changed catalogue function signatures at
exact imports. They give advisory migration guidance; actual build, vet and test
success is still required for the package upgrade to complete.

## Removed import paths

All paths in the first column are relative to `github.com/gorazana/core/`.

| Removed path | Preserved owner design |
|---|---|
| `blocks/payaccount` | [People](#people) |
| `contracts/facts` | [Custom fields and rule facts](#customfields) |
| `contracts/finance` | [Finance](#finance) |
| `contracts/finance/financetest` | [Finance provider tests](#finance) |
| `contracts/hr` | [People and Payroll](#payroll) |
| `contracts/hr/hrtest` | [People and Payroll provider tests](#payroll) |
| `contracts/pipelines` | [Pipelines](#pipelines) |
| `contracts/pipelines/pipelinestest` | [Pipelines provider tests](#pipelines) |
| `contracts/services` | [Services](#services) |
| `contracts/services/servicestest` | [Services provider tests](#services) |
| `contracts/teaching` | [Teaching](#teaching) |
| `contracts/teaching/teachingtest` | [Teaching provider tests](#teaching) |
| `fieldstore` | [Custom fields](#customfields) |
| `support/xlsx` | [XLSX data codec](#data-xlsx) |

The root-package removals come from `contracts/calendar.go` (10 identifiers),
`cms.go` (13), `comments.go` (4), `reports.go` (16), and `workflow.go` (43).

<a id="calendar"></a>
## Calendar

[Calendar staging](../contracts-staging/calendar/README.md) preserves
[`calendar.go`](../contracts-staging/calendar/calendar.go.txt). Manually migrate
agenda sources, queries, pages, items, overlays and their binding declarations
to the calendar owner's contract. Preserve the caller's access and filtering
behavior when adapting agenda and overlay reads.

<a id="cms"></a>
## CMS

[CMS staging](../contracts-staging/cms/README.md) preserves
[`cms.go`](../contracts-staging/cms/cms.go.txt). Manually migrate content block
definitions, content links, public sites and their bindings to their owner's
contract. Review rendering and public-link behavior at their consumers.

<a id="comments"></a>
## Comments

[Comments staging](../contracts-staging/comments/README.md) preserves
[`comments.go`](../contracts-staging/comments/comments.go.txt) and its tests.
Manually migrate `DiscussionSubject`, `Discussions`, `DiscussionsBinding` and
`ErrDiscussionSubject`, including subject validation, access checks and error
matching. The preserved error name does not establish a new package sentinel.

<a id="customfields"></a>
## Custom fields

[Custom-fields staging](../contracts-staging/customfields/README.md) preserves
the removed `fieldstore` package's store, migration and tests, plus the
`contracts/facts` provider contract and the former rule-fact/custom-field
registration implementation. Manually assign custom-field persistence, schema
lifecycle and fact-provider registration to the owning package; review existing
stored values and migrations before replacing the storage calls.

For `contracts/facts`, review the preserved
[`RuleFacts` design](../contracts-staging/customfields/contracts/facts/rule_facts.go.txt).
Adapt provider implementations and consumers together, preserving tenant scope,
requested-key filtering, and the distinction between an absent fact and an
unknown value. The neutral `blocks/rules` and `blocks/fields` packages remain in
core; their presence does not supply the removed provider or registry contract.

<a id="data-xlsx"></a>
## XLSX data codec

[XLSX codec staging](../contracts-staging/data-xlsx/README.md) preserves the
removed `support/xlsx` reader, writer and tests. Manually select the owner's
codec contract and adapt spreadsheet reading and writing to it, retaining the
application's validation and export protections.

<a id="finance"></a>
## Finance

[Finance staging](../contracts-staging/finance/README.md) preserves posting,
payment and receivables contracts from `contracts/finance`. The
`finance/financetest/` subfolder preserves the removed provider-test package.
Manually adapt both production calls and provider tests to the finance owner's
contract, retaining posting and receivables invariants.

<a id="people"></a>
## People

[People staging](../contracts-staging/people/README.md) preserves the removed
`blocks/payaccount` values, validation and tests, and the workforce and worker
declaration contracts from `contracts/hr/people.go`. Manually move those uses to
the people owner's supported API and verify the validation and workforce reads
relied on by existing callers. The removed HR import also contained payroll
contracts; follow the [People and Payroll split](#payroll) for production and
test imports that used both owners.

<a id="payroll"></a>
## People and Payroll contracts and tests

The removed `contracts/hr` import spans two owners.
[People staging](../contracts-staging/people/README.md) preserves workforce
reads, employment-contract facts and worker pay declarations in `people.go`.
[Payroll staging](../contracts-staging/payroll/README.md) preserves payroll
rules, packs, voucher events and the shared HR package documentation. Split each
caller's uses by responsibility and confirm each owner's supported contract
before selecting imports or bindings. Review historical workforce-date queries,
pay calculations and voucher/event consumers when adapting their callers.

The removed `contracts/hr/hrtest` package combined workforce fakes and contract
tests with payroll-rule fakes. Its original files are preserved under
[`payroll/contracts/hr/hrtest/`](../contracts-staging/payroll/contracts/hr/hrtest/doc.go.txt).
Adapt the workforce tests to the People contract and the payroll tests to the
Payroll contract; retain each provider's existing behavioral checks. The shared
archive location does not assign workforce ownership to Payroll.

<a id="pipelines"></a>
## Pipelines

[Pipelines staging](../contracts-staging/pipelines/README.md) preserves the
removed `contracts/pipelines` conversion-target contracts, the
`contracts/pipelines/pipelinestest` fakes and contract tests, and the former
combined payroll/conversion registry implementation. Manually adapt conversion
target registration, lookup, conversion results and error handling to the
Pipelines owner's supported contract. Review the payroll portion of the shared
registry with the [Payroll owner](#payroll).

Migrate production and provider-test imports together. Preserve the original
tests for tenant-scoped idempotency, including repeated conversion requests and
lookup after a lost reply. The staged registry implementation is design history;
it does not establish a replacement core registry or a published owner import.

<a id="reports"></a>
## Reports

[Reports staging](../contracts-staging/reports/README.md) preserves
[`reports.go`](../contracts-staging/reports/reports.go.txt). Manually migrate
report sources, queries, rows, field and filter types, registry bindings and
`ErrReportAccessDenied`. Preserve access checks and filter semantics when
adapting the application's report consumers.

<a id="services"></a>
## Services

[Services staging](../contracts-staging/services/README.md) preserves fees and
participant contracts from `contracts/services`. The `services/servicestest/`
subfolder preserves its provider tests. Manually adapt implementations and
tests to the services owner's contract, including participant and fee rules.

<a id="teaching"></a>
## Teaching

[Teaching staging](../contracts-staging/teaching/README.md) preserves cohort,
curriculum, marks and result contracts from `contracts/teaching`. The
`teaching/teachingtest/` subfolder preserves the provider tests. Manually adapt
the production and test imports together and retain the academic rules each
provider previously exercised.

<a id="workflow"></a>
## Workflow

[Workflow staging](../contracts-staging/workflow/README.md) preserves
[`workflow.go`](../contracts-staging/workflow/workflow.go.txt). Manually migrate
the 43 removed workflow and action-adapter declarations, including assignment
kinds, transitions, completion events, registry bindings and error values.
Review persisted workflow state and action execution with the owning package
before changing those callers.

<a id="catalogue-schema-two"></a>
## Catalogue declarations and source maps

Use `module/manifest.Manifest`, `manifest.Decode` and `manifest.Validate`
directly. The former catalogue `Manifest`, its schema-1 component types,
`SchemaVersion`, `DecodeManifest` and `BuildManifests` are removed, with no alias
or forwarding decoder. `CheckManifests`, `InventoryEntry.Manifest`,
`DecodeDescriptions`, `DescribeLive`, `RenderModulesDoc` and the static selection
boundary take the final declaration type. Removed observed fields do not become
empty declarations: permissions, migrations, settings, routes and other runtime
facts require their actual observed evidence.

Use the final manifest's `target` files and explicit modes. Validate the whole
declaration with `manifest.Validate`; the catalogue `Target`, `TargetFile`,
`Sync`, `SyncEntity`, `ValidateTarget` and `ValidateTargetDestination` carriers
and validators are removed. Core `sync` declares events only; native entity
policies belong to the native-owned `sync.json` migration described above.

`ManifestCheckOptions` accepts npm package names and optional local-catalogue
declarations in `Available`. Available declarations provide diagnostic hints
only: they do not join the selected composition, satisfy a requirement, or
authorize installation. The removed `StarterVersion`, environment-presence
map and bool `CoreBindings` map remain removed. Read the actual selected Core
descriptor with `catalogue.ReadCoreManifest(coreSource)`
and include it in the `[]manifest.Manifest` input. Its source `go.mod` and
`providers/module.json` must independently name Core, including replacements.
Package versions are not interface versions. The reader does not infer source
identity from the host application's root module or from lock origin labels.

The read-only command interfaces remain unchanged:

```go
console.ModuleCatalogueCommands()
catalogue.Run(ctx, root, args, writer)
```

Source-only checks read metadata after parsing the target root, including
`--root` selecting another product. They do not import or execute bootstrap or
installed providers. The runtime's `PackageSources` maps describe resources;
catalogue checks neither consume them nor require a generated map before
reading source metadata. The standalone entry point remains available when
broken application code prevents compiling the application's main package.

Declared command checks and `BuildIndex` resolve Core separately using fixed
Go module-list arguments in the target root and validate the effective source
with `ReadCoreManifest`, including local or versioned replacements. They never
borrow the caller's module, a copied resource root or a guessed cache path.
The lookup disables workspace selection and toolchain downloads, checks and
pins effective Go flags against `-modfile`/`-overlay` redirects, and has a shared
30-second subprocess deadline. Cancellation remains distinguishable. It uses
`-mod=readonly` without compiling or booting application code; ordinary Go
metadata network/cache activity remains possible under the caller's Go
configuration. Application and selected-source metadata bytes are preserved.

`module:describe --json` returns declared schema-2 metadata. Equality with the
source manifest establishes declared parity only. Use `module:describe
--observed` to obtain the finalized registry's actual contributions.
`catalogue.ObserveLive` runs that observation in an isolated application under
its configured provider selection; lifecycle tooling captures the resulting
names and migration signatures in the lock. Declaration output must not
substitute for those observed facts.

Static capability checks call `module.CheckManifests` with the selected Core
descriptor and no runtime capability selection. The shared `module.Range`
implementation validates Core/package ranges and capability API ranges.
`core.capability.ambiguous` is advice that lists the providers and the required
`config/core.go` choice; missing or incompatible required capabilities block
package publication. Tooling never selects or omits a runtime provider.

`gorazana add` installs only the packages named by the operator. Local-catalogue
providers may appear as hints and still require an explicit install request.
A first installation uses `modules/<key>` unless the operator supplies
`--group`; installed modules keep their recorded placement. Runtime names and
migration signatures come from observed registrations, as described under
Retained storage below.

The removed `vocabulary` manifest field has no replacement. The `industry.*`
vocabulary rules apply only to Core's catalogues and Help files; the
developer-tenant and configured-label rules continue to apply to Core and
installed packages.

## Application registry

Construct each module from its embedded schema-2 descriptor and its concrete
service providers. Pass the complete composition, including Core, to
`module.NewRegistry`. In tests that create two Goravel applications, create and
bind a separate registry for each. A consumer that receives an application can
obtain its registry with `module.Of(app)` and propagate the returned error.

In bootstrap, bind the registry before provider selection. Pass the application
configuration to `registry.Providers(cfg)` and return the selected providers to
Goravel. In the final callback, call `registry.Finalize()`, then
`uihttp.Finalize(app)`. Report either error. Move writes previously made through
a facade guard into `Configure(cfg config.Config) error` on the owning provider.
Declare sensitive context key samples on that provider through
`SensitiveContextKeys() []any` so their types are known before the first
contextual log entry.

Write authentication configuration as individual named entries:
`auth.guards.<name>`, `auth.providers.<name>` and `auth.defaults.<name>`.
The first module to write an entry owns it, and values already configured by
the application remain application-owned. Set a default such as
`auth.defaults.guard` only when `cfg.Get("auth.defaults.guard") == nil`.
Writing the entire `auth`, `auth.guards`, `auth.providers` or `auth.defaults`
map from a package provider is refused. Use the supplied `Configure` parameter
for these writes; do not restore the removed facade guard.

## Application points

Register a typed contribution while Goravel registers the provider. Supply the
actual application and the declaring module’s manifest key to `module.For`.
For example, a module that provides a Goravel console command can use
`console.Commands.Add(module.For(app, "billing"), command)`. A reader can list
the installed commands with `console.Commands.All(registry)`. Keyed points also
offer `Get(registry, key)`, and `ByOwner(registry, owner)` selects one owner.

| Contribution | Point or declaration |
| --- | --- |
| Routes, middleware, body limits, static/signed/probe paths | `pipeline.Routes`, `pipeline.Middleware`, `pipeline.BodyLimits`, `pipeline.Paths` |
| API route authorization | `pipeline.RouteRules` with method, path, public, permission and any-actor fields |
| Translations, pages, semantic route keys, help articles | `i18n.Catalogues`, `ui.Pages`, `ui.RouteKeys`, `ui.Help` |
| Settings, permissions, features | `settings.Definitions`, `security.Declarations`, `entitlement.Features` |
| Audit types, notification types, search providers | `audit.Types`, `notify.Types`, `search.Providers` |
| Work queues, schedules, event listeners | `jobs.Jobs`, `jobs.Schedule`, `events.Listeners` |
| Installation and tenant-scoped schema changes | `database.Migrations`, `database.ScopedMigrations` |
| Ordinary and demonstration data | `database.Seeders`, `database.DemoSeeders` |

For removed business registries, consult the owner’s preserved source under
`docs/contracts-staging/`. Move the specific policy or lookup to its owner,
adapt calls and tests to the owner’s supported contract, and declare only the
interface the caller consumes. A module that reads role presets from Defender
uses Defender’s `access.RolePresets`. The Core registry supplies no role
preset collection.

<a id="typed-jobs"></a>
## Typed job handlers and schedules

Replace `contracts.JobDefinition` and `contracts.ScheduledTask` declarations
with `jobs.Definition` on `jobs.Jobs` and `jobs.Task` on `jobs.Schedule`, using
`module.For(app, owner)` during provider registration. A definition's `Handle`
is `jobs.Handler(func(ctx context.Context, payload P) error { ... })`, with the
job's actual payload type `P`. The current
[Core declaration](../../jobs/points.go) validates this two-argument, one-error
function shape and retains its payload type; registering it does not run it.

Apply [ADR-22 R27.7 and R28.2](../architecture/adr/22-step5-rulings.md) to each
old handler and its runner together:

| Old handler behavior | Required migration |
| --- | --- |
| `JobRun.Payload` decoding | The runner decodes the dispatched value into the handler's `P`; session pruning uses `struct{}` |
| `JobRun.Cancelled` polling | The runner cancels the handler context; the handler returns `ctx.Err()` and the runner records cancellation |
| `JobRun.Stage` progress | Write any required progress through the owner's own records and propagate write errors; Core supplies no progress sink |
| `JobRun.RequestedBy` | Read `scope.From(ctx).Actor`, restored by the trusted runner from the authenticated dispatch record |
| Retry backoff | Preserve the duration in `Definition.Backoff`; zero means immediate retry |
| `Concurrency: type` | Use `Definition.Unique: true` and verify the ruled constant dispatch key and serialization in the owning runner |
| Existing execution and schedule limits | Preserve `Queue`, `Timeout`, `MaxAttempts` and the actual `Task.Cron`; use `Task.Job` to name the declared job and choose `Installation` or `EachTenant` from the old schedule scope |

The runner behavior in this table is a coordinated implementation requirement.
Core's step-5 points alone do not establish cancellation, retries, dispatch
locking or execution. Until step 9 replaces it, the existing runner must consume
`jobs.Jobs` and the [retained dispatcher contract](../../contracts/jobs.go)
is `contracts.JobDispatcher.Dispatch(ctx, contracts.JobRequest)`. Core v0.8
does not export `jobs.Dispatch` or `jobs.Options`. R27.7's constant
`Options.Key` requirement therefore needs evidence from the owning runner's
actual dispatch/locking path; do not infer that `Unique` alone proves it or
mechanically equate that key with `JobRequest.IdempotencyKey`, whose documented
purpose is to return an existing execution. R27.7 requires the runner to pass
the decoded payload, never a `JobRun`; the shape validator alone does not
enforce that requirement.

If a job previously had an `Ability`, build its handler with the
`contracts.PermissionChecker` resolved by the provider at
`contracts.PermissionCheckerBinding` (`security.permission_checker`). At the
start of each attempt, read the restored actor. A runner-created `scope.System`
actor skips this recheck; every other actor with ID zero is refused. For other
actors, call `checker.Allows(ctx, uint(actor.ID), ability)` with the original
permission. Refusal returns an `errs.Forbidden` error and is not retried;
return checker errors unchanged so the job's retry policy can handle a store
failure. Keep the owner's error code and the original permission.

This handler recheck does not authenticate a request. Only the runner supplies
the trusted execution context, after dispatch passed the real Gate; request
handlers keep their existing Gate checks. Do not create a session, substitute
an identity from scope, or call the application Gate with a bare restored
actor. The new handler is invoked by the runner, not exposed as a route.

Verify the companion runner's actual cancellation, permission revocation,
checker-error retry, type-wide serialization and schedule behavior before
claiming the migration complete. Defender's checked-in declaration preserves
its 30-minute timeout, three attempts, five-minute backoff and installation
schedule; that declaration by itself is not a runner execution receipt.

## Schema-2 selection

Pass each confirmed package explicitly. Check the selected Core descriptor and
the kept modules’ capability declarations together before changing the product.
A provider suggested from the local catalogue still needs an explicit install
request. If several installed modules supply a capability, show the operator
the configuration line identifying that capability in `config/core.go`.

Setup hosts return `(problems, advice []string)` from `CheckModules(plan)`.
Block publication on the first list and display the second list. Read
protection from each installed descriptor’s `protected` field. A new module
uses `modules/<key>` until the operator assigns a group. Use
`manifest.CheckKey` to validate package keys and `manifest.CheckGroup` for an
explicit group. Read the selected `providers/module.json` when validating a
different product’s Core version.

<a id="retained-storage"></a>
## Retained storage

Declare installation and scoped tables in the manifest’s `storage` section,
preserving physical names and parent-before-child order. After finalization,
`registry.Observe()` returns contributed keys by point and owner. Lifecycle
tooling captures the names and migration signatures in the installed module’s
lock record before retiring it. Read `retired` and `purged` from the product
lock and pass generated `bootstrap.Retained()` records into Core’s module.
Runtime readers obtain the contributions through `database.RetainedData`.

Three public Go fields now use installation terminology. Update keyed literals,
selectors and your own source declarations using the exact field owner:

| Previous Go field | Current Go field |
|---|---|
| `catalogue.ScopedNames.Landlord` | `catalogue.ScopedNames.Installation` |
| `purge.Target.LandlordTables` | `purge.Target.InstallationTables` |
| `purge.Target.LandlordMigrations` | `purge.Target.InstallationMigrations` |

The tenant fields keep their names. Preserve every table name, migration
signature and list order when updating these references. The upgrade command
reports each removed field for manual source migration; it does not choose new
stored names or rewrite your application code automatically.

`ScopedNames.Installation` still serializes as `"landlord"`; `Tenant` still
serializes as `"tenant"`. Existing observed, retired and purged lock records keep
their JSON keys and `LockSchemaVersion`. Do not edit lock JSON or historical
migration histories to match the new Go names. The guarded v0.7.2 upgrader also
continues to compare the original generated source bytes, including its old
field spellings, before replacing that source with `database.Retained` values.

A module that owns records about another module implements `module.Purger` on
its module value. Carry the supplied `module.PurgeRequest` through table
helpers, including its explicit names, tenant scope, `Apply` and `Files`.
Return any counts together with a classified error when work is incomplete.
The store owner supplies `contracts/tenancy.StorePurges` for store enumeration,
tenant scope and locking. Preserve its per-tenant and per-store results during
inspection, retries and error reporting.

## Permission availability

Build `security.Permission{Name, Label, Available}` declarations. Use
`security.TenantOnly`, `security.InstallationOnly` or `security.Everywhere`
to preserve where the previous package allowed the permission to be granted.
The zero value is tenant-only. Pass the owning module to registration and to
landlord seeding. Update implementations of the permission catalogue and
installer ports to use `[]security.Permission`. Verify each grant location
with an allowed and a denied case.

<a id="defender-application-ownership"></a>
## Defender application ownership

The coordinated Defender update changes three public declarations that existed
in [Defender v0.4.0](https://github.com/gorazana/defender/tree/ee7fd4801c8220f0bc3a3950e38c9cf1e29f0e8b).
The [Defender PR's C3 handoff](https://github.com/gorazana/defender/pull/2)
assigns these caller migrations to this release's rule set. The source mapping
below was verified against Defender
[`5dec932`](https://github.com/gorazana/defender/tree/5dec932780757b9b69afd22cd7c174d7c42bfc00).
Defender owns its implementation and companion release; these rules help
third-party callers move with Core v0.8.0.

| Exact Defender import | Published call or field | Required caller shape |
| --- | --- | --- |
| `github.com/gorazana/defender/providers` | `AccountPersonalData()` | `AccountPersonalData(app)` |
| `github.com/gorazana/defender/documents` | `MemberPermissions.Registered` callback | `MemberPermissions{App: app}` |
| `github.com/gorazana/defender/database/repositories` | `InstallRegisteredPermissions(ctx, definitions, grantOwner)` | `InstallRegisteredPermissions(ctx, app, definitions, grantOwner)` |

Choose the `foundation.Application` that owns the provider or service, normally
passed to its `Register`, `Boot` or singleton factory. Carry that same application
into deferred callbacks. `AccountPersonalData(app)` uses it when resolving the
account-person unlink operation after account erasure. Preserve the existing
registration and error handling; the upgrader cannot choose an application from
a variable name or substitute a global facade.

`MemberPermissions` no longer accepts an arbitrary `Registered` function. Its
`InstallRegistered` method reads the owning application's finalized, healthy
module registry and includes `security.Declarations` whose `Available` is not
`security.InstallationOnly`. A zero-value installer or an unavailable,
unfinalized or rejected-late registry fails before installation. Review any
custom callback logic before removing it: contribute the intended declarations
through the owning module during registration, and preserve their actual
availability and caller authorization. An old callback is not evidence that
another application's catalogue may be used.

Where an installer call supplies definitions, use `[]security.Permission`
from `github.com/gorazana/core/contracts/security` in place of
`[]contracts.PermissionDefinition`. Convert each definition using its actual
name, label and previous grant location, as described under Permission
availability above. For the direct repository call, keep `ctx` first, insert
`app` second and retain the existing `grantOwner` value. Defender uses that
application to validate tenancy-owned declarations against its trusted tenant
catalogue. Preserve the caller's transaction, error and authorization behavior;
this migration supplies no new permission names, grants or data policy.

The two changed-function rules produce advisories at their exact import paths,
including aliased, dot, blank and currently unused imports. The removed-field
rule reports actual `MemberPermissions.Registered` references for manual repair.
These diagnostics leave source bytes unchanged. After adapting the calls, the
function advisories can remain; the build, vet and test gates verify the final
caller. The removed field must no longer be referenced. Neither an unrelated
`Registered` member nor a similar import path authorizes a rewrite.

<a id="defender-search"></a>
## Defender search

Defender's published `providers.UsersSearchKind` constant is removed. For the
search **provider name**, use `providers.UsersSearchName`; its value remains
`"access.users"`. This is the key for `search.Providers.Get(registry, name)`.
The same value does not identify an account subject in the final API.

Account subject references have separate ID spaces:

| Account realm | Declared subject kind |
| --- | --- |
| Tenant account | `providers.TenantAccountKind` (`"access.tenant_account"`) |
| Installation account | `providers.InstallationAccountKind` (`"access.installation_account"`) |

Select the kind from the account's actual realm and preserve its tenant and ID.
Defender's provider declares both kinds through `subject.Types` and resolves
its references through the owning application. The upgrader cannot decide
whether an old `UsersSearchKind` use meant a provider lookup, a result identity
or persisted application data. Review that use explicitly; no string or stored
identifier is rewritten.

The [R27.5 mapping](../architecture/adr/22-step5-rulings.md)
from the old search result shape is:

| Old result data | Final `search.Hit` data |
| --- | --- |
| Account identity | `Subject`: a `subject.Ref` with the correct registered kind, tenant and record ID |
| Title | `Label` |
| Labelled field values | `Detail`: keep their old order, skip empty values and join with `" · "` |
| Provider rank, if any | `Score`; otherwise zero |
| Direct result URL | Resolve the link through the subject type's summary |
| Query facets | Removed; the final query does not filter by facets |

Defender preserves its email, status and role values in that order and uses
zero score. Preserve the provider permission and subject authorization checks,
including realm separation and the owning application's Gate behavior. A
provider name is not an authorization decision, and replacing a result URL
with a subject must keep the subject's actual visibility checks.

The removed-constant diagnostic is located at the bound symbol reference and
leaves its source unchanged. An aliased or dot import is still the same public
API; an unrelated local constant or a similar import path is not.

### Removed Defender binding forwarders

The same companion handoff removes three old service aliases. When a string
is used as an application binding or manifest capability, migrate it manually
to the existing Core contract constant:

| Old binding | Contract constant and its value |
| --- | --- |
| `access.landlord_accounts` | `contracts.LandlordAccountsBinding` (`security.landlord_accounts`) |
| `access.tenant_accounts` | `contracts.TenantAccountsBinding` (`security.tenant_accounts`) |
| `access.member_permissions` | `contracts.TenantPermissionsBinding` (`security.tenant_permissions`) |

Here `contracts` is `github.com/gorazana/core/contracts`. Inspect the context
before changing a string. Defender's document `SourceID`, `TargetID` and
`ExportID` still equal `"access.tenant_accounts"`; their data schemas and source
identities remain in use. The removed forwarder constants were private, so
there is no public Go symbol rule for them and no blanket text replacement.

<a id="testbench-stand-ins"></a>
## Testbench stand-ins

The disposable bench now writes its stand-in inputs directly into
`bootstrap/modules.go`. `standins.Module` takes a `standins.Config` value;
`ConfigName` and `.gorazana-testbench-standins.json` are removed. No constructor
reads that file or infers inputs from the current directory.

Recreate an existing marked disposable bench with the v0.8 CLI, then add the
complete selection of real package checkouts. `testbench reset` removes the
marked application and keeps the package checkouts:

```sh
gorazana testbench reset
gorazana testbench init --version v0.8.0
gorazana testbench add ../invoices ../notes
```

Use the same `--dir` on each command when the bench is outside the default
`.testbench/app`. To adapt a maintained composition manually, replace the old
argumentless call with the three explicit, sorted string-slice literals and
remove the obsolete JSON file and code that reads or writes it. For example,
when the two real packages need identity, and only `invoices` needs the tenant
database, the generated entry can be:

```go
standins.Module(standins.Config{
    Capabilities: []string{
        "security.current_identity",
        "security.permission_checker",
        "tenancy.database",
    },
    Packages:       []string{"invoices", "notes"},
    TenantPackages: []string{"invoices"},
}),
```

Compute these inputs from the complete real selection's schema-2 manifests:

| New field | Source and behavior |
| --- | --- |
| `Capabilities` | Every nonoptional `requires` capability that no real package `provides` and `standins.Supports` accepts. The stand-in provides each at interface version `1.0`. This replaces `Bindings`. |
| `Packages` | The keys of all real packages under test, excluding `core` and the stand-in. This replaces the copied `Permissions` list with the owners whose actual declarations will be read at runtime. |
| `TenantPackages` | The subset of `Packages` whose `requires` name `tenancy.database` or `tenancy.operations` supplied by the stand-in. This replaces `TenantRoutes` prefixes with actual registration owners. |

A real provider removes its capability from `Capabilities`. When that list is
empty, omit the stand-in descriptor. Keep all three fields as explicit literals;
the composition editor does not accept computed factories or configuration
variables for this entry.

After the application's registry has finalized successfully, the single test
user's grants are read once from `security.Declarations.ByOwner(registry, key)`
for `Packages`. Core, the stand-in, and modules outside that list receive no
automatic grants. Permission installation and seeding still add no grants,
and pruning remains effective after later permission checks. Keep the permission
availability settings described above; catalogue filtering is unchanged.

Tenant scope uses `registry.RouteOwner` with the request method and matched route
pattern. A route receives the fixed scope only when its registered owner is in
`TenantPackages`; a shared path prefix does not establish ownership. An unknown
owner remains unscoped, Core's fail-closed route checks remain in place, and an
existing nonzero tenant scope is preserved. Do not derive package keys from
permission-name prefixes or route paths when replacing the old fields.

`Module(Config)` only constructs values. `Provider.Configure` validates the
supported, unrepeated capabilities, package keys, tenant-package subset, marker,
`GORAZANA_TESTBENCH=1`, and `app.env` (`local` or `testing`) before registration.
Handle configuration failure through the normal registry boot path rather than
expecting constructor I/O or a constructor panic. Production refusal and the
fixed-store migration ownership check remain in effect.

## Application HTTP

Pass the owning application into HTTP middleware, workspace controllers, and
the UI transport. Pass the actual router and source-directory map to web route
registration. Use `registry.RouteOwner(method, matchedPattern)` for ownership.
Resolve a named route through `registry.NamedRoute(name)`; propagate an error
before building a URL with the resulting route’s `Build(params, query)`.

Route generation accepts the generated `bootstrap.PublicationDirectories()`
map, while source asset lookups use the source-directory map. Keep the linked
publication leaf in output paths so generation can verify its recorded
ownership. Check the application’s declared `core.home.view` permission where
the old checks used `access.dashboard.view`.

## Target composition

Use `manifest.CheckTargetDestination(path)` when validating a destination from a
persisted target ownership map. `manifest.Validate` applies the same pure check
to `target.files[].destination`. Keep the separate file ownership and overlap
checks; a path-only caller does not need to construct a manifest.

Move target files and supported modes from process-global registrations into
the target module’s schema-2 descriptor. Set `Options.Mode` to the mode name,
then call `Options.Validate(registry)` before application setup. The setup
builder supplies the registry to `ApplyPaths` and the owning application to
`ApplyConfiguration`. Consumers use `target.Current(app)` to obtain the
selected definition and mode, or `target.Has(app, capability)` to check one
behavior. Exercise each supported mode against the actual target descriptor.

## Installation and demo data

Migrate ordinary installation and tenant schema operations through
`database.Migrations` and `database.ScopedMigrations`. Preserve the actual
migration signatures and dependencies. Register Goravel seeders in
`database.Seeders`. For synthetic tenant data, register a
`database.DemoSeeder{Name, Seed}` in `database.DemoSeeders`; its function takes
the scoped context and a requested row count. Setup preserves the operator’s
choice in `ModulePlan.DemoRequested` and runs
`artisan demo:seed --organisation=<domain> --size=small` on the resulting app.

## Help content

Contribute each article with `ui.Help.Add(module.For(app, owner), item)` during
provider registration. Set `ui.HelpItem.Body` to the filesystem containing
the original `en.md` and `fr.md` at its root. Both files must be nonempty and
at most 64 KiB each. A nil body represents an item without an article.
The established renderer uses French for a locale beginning with `fr` and
English otherwise. It renders the selected Markdown and builds the table of
contents from that same body.

| Article client contract | Value |
| --- | --- |
| Semantic route key | `core.help.article` |
| Named route | `core.workspace.help.article` |
| Request | `GET /api/help/articles/{key}`, with the registered article key in the `key` path parameter |
| JSON response | `HelpArticleView` with `key`, `title`, `html` and `toc`. Each heading has `id`, `text` and `level`. An article without headings returns `toc: []`. |
| Cache policy | `Cache-Control: no-store` |

Use `item.Route` for the semantic route the article describes. A routed item
inherits that route’s `pipeline.RouteRule`. Permission checks use the owning
application’s Gate, including its `Before` callbacks, for each request.
Search visibility or an earlier successful fetch grants no access to a later
request. An unknown or denied article returns 404. A route-free item is
visible to authenticated actors while its owner is enabled. Use `auth.account`
for articles about the actor’s own account.

Search results contain the key, title and destination. Move feedback, guides
and progress checks onto the owning module’s page and retain its authorization
and state-transition tests.

## Setting values

Use the owner’s `settings.Definition.Validate` on writes. Readers return the
canonical representation used by their owner. For brand settings, use
`brand.TokenDefinition().Validate` to validate a proposed document and
`brand.DocumentValue(tokens, palette)` to read the effective value. Preserve
the existing stored text. Test validation and effective reads separately.


<a id="setting-declarations"></a>
## Retired setting declarations

Step 5 also removes `contracts.SettingDefinition`, `SettingOption`, the ten old
`Setting…` type constants, `AutoAccountSettings` and `LabelSetting`. The
[pre-removal source and helper tests](../contracts-staging/settings/README.md)
retain the exact original declarations. Every use produces a located blocking
manual diagnostic; the upgrader leaves the caller's source intact.

Register each `settings.Definition` from `core/contracts/settings` with
`settings.Definitions.Add(module.For(app, owner), definition)`. Preserve the
setting key and explicitly review its default value, allowed levels, validator
and edit permission. The new definition's default is a typed value, not an
automatically converted copy of the former canonical-text default.

| Retired type constant | Final declaration choice |
| --- | --- |
| `contracts.SettingString` | `settings.TypeString` |
| `contracts.SettingInt` | `settings.TypeInt` |
| `contracts.SettingBool` | `settings.TypeBool` |
| `contracts.SettingEnum` | `settings.TypeEnum`, with the owner's static options |
| `contracts.SettingDuration` | `settings.TypeDuration`, using a Go duration string |
| `SettingColour`, `SettingLocale`, `SettingTimeZone`, `SettingFile`, `SettingSecret` | No corresponding specialized type; choose the owner's supported value shape and validation manually |

Do not infer new credential storage, a `Secret` flag or a file-reference format
from the retired type's name. `SettingOption`, `OptionsFunc` and
`NormaliseContext` have no direct replacement in the final declaration. Keep
dynamic choices, contextual validation and their authorization in the owner's
supported implementation; `Definition.Options` is a static string list.

For an old `Normalise` function, keep the canonicalization logic private to the
owner: `Definition.Validate` calls it and returns only the error, and the owner's
reader calls it on stored text. Preserve stored bytes. Move canonical-result
assertions to that function and reader. For strings without their own normalizer,
use `settings.Length(min, max)`: the old zero maximum means 500, surrounding
whitespace is trimmed before counting Unicode code points, and the owner's
reader trims the stored text. Core's two tenant labels use `Length(1, 40)`;
`access.security.mfa_roles` uses `Length(0, 500)` (ADR-22 R27.8).

`AutoAccountSettings` has no replacement Core helper. The declaring owner keeps
the existing two keys, `false` opt-in default, empty role default, role-name
normalization and `MemberAccountsPermission`. The key helper, role-name helpers
and `InviteAutomatically` remain available until their scheduled ports step.

`LabelSetting` has no replacement Core helper. Its owner declares each noun's
setting and preserves label-form normalization in validation and effective reads.
`blocks/labels.Normalise` remains a pure function. For editing, `Definition.Edit`
must name an authority-backed permission with `security.InstallationOnly`
availability, or `security.Everywhere` when the product explicitly allows tenant
editing. Removing the helper does not choose that permission, add a grant or
change who may edit a label.

This cutover does not change `contracts.SettingsReader`, `SettingsBatchReader`,
`SettingValue`, their source strings or scope constants, `SecretProvider` or
organisation-profile ports. Their implementation and behavior remain until the
scheduled settings-reader step 17.

## Applied module versions

R34.2 introduces the Core-owned installation table `core_module_versions` and the
booted Artisan command `modules:apply`. Use `ModuleOpsCommands(app)` when registering
the existing source commands. When calling `moduleops.Remove` directly, supply
`ForgetApplied` to delete the removed keys' completed lifecycle rows only after
verification. Application upgrades run the lifecycle command after migrations;
newly installed modules are identified by `--installed`. On failure retry the
same lifecycle command with the same installed keys; the database, not the source
lock, is the applied-version authority.

### Installation catalogues and removal (R35)

The booted `modules:apply` command now removes records of uninstalled modules
and materializes the installation-only and everywhere permission declarations
of every installed owner before running lifecycle hooks. A bare application
without the exact permission checker binding skips the catalogue stage.
It writes no role or account grants. Existing per-owner permission seeders
must be deleted; their declarations remain under the original owners.
New-install workflows run `migrate`, then `modules:apply`, then
`db:seed` where the operator initializes roles/accounts. Ordinary updates
and upgrades do not run `db:seed`. If a package removal completes source
retirement but its final lifecycle command fails, rerun
`go run . artisan modules:apply` without reinstalling the removed package.

The source manifest version determines whether an unreleased Core candidate
supports the lifecycle stage; the Go module pseudo-version can precede the
planned v0.8.0 tag.
