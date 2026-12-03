# Upgrading a package to core v0.8.0

The step 5 staging cutover removes nine public import paths and 86 exported
identifiers from the root `contracts` package. Their source and tests are
preserved as documentation in the 11 owner folders linked below. The
[release rule table](../../internal/upgradepkg/rules/v0.8.0.json) and
[Breaking changelog](../../CHANGELOG.md) list every exact removal.

This guide covers the staging removals, historical manifest conversion and
typed capability-version change, and provider integrations. The runtime, bootstrap and companion changes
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
Replace string values in Go literals with their existing major and minor
components. For example, a version of `"1.0"` becomes:

```go
capability := manifest.Capability{
    Capability: "inventory.items",
    Version:    manifest.APIVersion{Major: 1, Minor: 0},
}
```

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
`APIVersion` validates the components when decoding and marshaling. Use its
`Major` and `Minor` fields in Go code; the interface version remains independent
of the package's semantic version.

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
