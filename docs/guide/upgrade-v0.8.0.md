# Upgrading a package to core v0.8.0

The step 5 staging cutover removes fourteen public import paths and 86 exported
identifiers from the root `contracts` package. Their source and tests are
preserved as documentation in the 13 owner folders linked below. The
[release rule table](../../internal/upgradepkg/rules/v0.8.0.json) and
[Breaking changelog](../../CHANGELOG.md) list every exact removal.

This guide covers those staging removals and the typed capability-version
change. The remaining manifest, module and companion changes belong to the same
coordinated step 5 release and must be completed before that release is published.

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
