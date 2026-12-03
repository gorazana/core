# Upgrading a package to core v0.8.0

The step 5 staging cutover removes nine public import paths and 86 exported
identifiers from the root `contracts` package. Their source and tests are
preserved as documentation in the 11 owner folders linked below. The
[release rule table](../../internal/upgradepkg/rules/v0.8.0.json) and
[Breaking changelog](../../CHANGELOG.md) list every exact removal.

This guide covers the staging removals, historical manifest conversion and
typed capability-version change. The runtime, bootstrap and companion changes
belong to the same coordinated step 5 release and must be completed before
that release is published.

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

## Manifest

Schema 2 is the runtime and installation format for this release. Historical
schema-1 decoding belongs only to `gorazana upgrade-package`. Do not pass a
schema-1 document to the runtime decoder or retain a second runtime manifest
format.

The CLI plans each release stage before changing the package. A migration from
v0.6 first completes the v0.7 source changes and keeps schema 1 at that stage.
At v0.8 it validates the original manifest and selected Go module identity,
resolves the capability versions below, and validates the complete schema-2
result before writing the manifest, source edits and Core requirement. The
new required `package` value is the package's independently selected Go module
identity. An existing different identity is an error. Schema-2 input keeps its
existing capability versions and changes only the Core compatibility range.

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

`manifest.Capability.Version` changes from `string` to `manifest.APIVersion`.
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

The release's `manual` rule reports this exact field change at each import of
`github.com/gorazana/core/module/manifest`, including renamed, blank, dot and
unused imports. The located message is advisory and does not rewrite source.
Review the named field and its callers, then run the upgrade command. The CLI
prints the guidance and runs build, vet and test; all three must pass before it
reports completion. A corrected caller can finish even though it still imports
the manifest package. Removed-symbol diagnostics continue to block completion.

## Removed import paths

All paths in the first column are relative to `github.com/gorazana/core/`.

| Removed path | Preserved owner design |
|---|---|
| `blocks/payaccount` | [People](#people) |
| `contracts/finance` | [Finance](#finance) |
| `contracts/finance/financetest` | [Finance provider tests](#finance) |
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
the removed `fieldstore` package's store, migration and tests. Manually assign
custom-field persistence and schema lifecycle to the owning package; review
existing stored values and migrations before replacing the storage calls.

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
`blocks/payaccount` values, validation and tests. Manually move pay-account
behavior to the people owner's supported API and verify the validation relied
on by existing callers.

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

`ManifestCheckOptions` retains npm package names only. It no longer takes a
`StarterVersion`, environment-presence map or bool `CoreBindings` map. Read the
actual selected Core descriptor with `catalogue.ReadCoreManifest(coreSource)`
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

`module:describe` returns declared schema-2 metadata. Its optional fresh child
still boots an isolated application before Artisan; equality with the source
manifest establishes declared parity only. It must not be used as substitute
proof of observed registrations or retirement capture.

ADR-21 duplicate capability reports list all providers and the exact
`config/core.go` choices; tooling never selects or omits a provider. Capability
range acceptance is still pending access to the registry's authoritative
predicate. A `manifest.range_unchecked` diagnostic is an incomplete check, not
a compatibility pass. Static auto-acquisition from capability requirements,
first-install grouping, removed vocabulary metadata and observed retirement
capture must follow their coordinated owner rulings; do not infer module keys
from capability prefixes or populate invented empty lock facts.
