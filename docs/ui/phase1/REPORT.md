# Phase 1 local verification and review

Date: **2026-11-30 (UTC)**. Review branch: **`a1/ui-phase1`**.

**The Phase 1 implementation, local acceptance gates and independent review
are complete. Owner review is required before merge.** This report records
the verified local candidate. Hosted CI runs after publication; use the run
for the exact containing commit, not an older green branch run.

The [usage guide](README.md) describes the implemented APIs and integration
requirements. The [roadmap](../../ui-react-plan.md) and
[owner approval](../phase0/OWNER-APPROVAL.md) define the phase boundary.

## Source and review identity

| Item | Identity |
| --- | --- |
| Original Core starting commit | `3117e50a007d982f97ec023499974c2614b099b2` |
| CI token fallback checkpoint | `308e7d6a5e65e4a9d64ddeca1aaacad8229b5ddd` |
| Current Core main incorporated into this branch | `43ef75145bcf198e9592e9b4ecafb1871d5600bf` |
| Phase 0 source in Defender | `7daf225659bc5b1617ac23c5b23de537e09cd48c`, `docs/ui-react-phase0/` |
| Implementation tree examined by the first scoped reviewer | `1ca8d0d067f92d1970c9d12fa082a8af3021cdba` |
| CI compatibility correction examined by the scoped reviewer | `66da77983024f1743f1e8ee4ac1bba9aedb9c1c7` |

The first scoped review covered the five contract/history corrections.
The second scoped review covered the generated-application compatibility
correction identified by hosted CI. Subsequent edits are report, checklist
and usage documentation only. The containing Git commit
identifies the published source; the final handoff supplies its SHA and the
matching hosted run URL.

Core main advanced independently during implementation with two changes:
Defender companion installation and generated logging-key verification.
Their seven changed files were incorporated byte-for-byte into the review
branch. Both affected package suites passed before the complete Core run.
No write to Core main was made as part of this work.

## Acceptance results

| Required item | Result | Evidence and behavior |
| --- | --- | --- |
| Approved plan and phase 0 import | **PASS** | Plan records React 19 / Inertia 3, current appearance, compiled Tailwind over canonical tokens, adapted shadcn and per-primitive CSP checks. All seven special workspaces are kit plugins. All 95 original files are accounted for: 93 unchanged blobs and two documented documentation updates; all proof/evidence bytes are unchanged. |
| Neutral Go API | **PASS** | `ui` imports only the standard library. Typed plugin handles, model declarations and page declarations compile without the outer framework. The consolidated gate verifies this dependency boundary. |
| Startup registration and validation | **PASS** | Typed declarations compile against finalized module routes and permissions. Invalid ownership, duplicate IDs, missing or incompatible selected types, malformed options, missing routes/policies, invalid DTOs/bindings and incompatible action destinations fail validation. Only a complete successful registry is published. |
| Immutable cached schemas | **PASS** | Schema identity includes module/descriptor, selected kit/plugin contracts, variants, major version and DTO shape. Detached copies and concurrent readers are tested. Authorization and availability checks precede conditional 304 responses. |
| Concrete wire DTOs | **PASS** | Deterministic generation emits five named response DTOs and concrete selected-type contracts. Strict TypeScript, generated drift detection and complete Go → Node → Go checks pass. Input DTOs and safe echoed values are separate. |
| Plugin aggregation | **PASS** | Two independent plugin packages, phone and editor, join the selected catalogue without adding a closed options union to Core. Five pages use ten selected contracts. Malformed, unknown and incompatible options fail explicitly. |
| Compound page and drawer | **PASS** | Member list binds rows, query and summary; the summary is a declared accessory. The edit drawer targets a separately declared form with its own route, data and policy. Complete replacement clears revoked or omitted data, controls and errors. |
| Workspace named actions | **PASS** | A selected editor workspace plugin declares typed options plus save/publish slots. Slot placement, action type/scope, route and policy bindings validate. The fixture intentionally leaves its declared minimum at the default, exercising effective version requirements. |
| Existing routes and policies | **PASS** | The outer adapter consumes actual Core named routes, exposed client routes and Gate permissions. Public policies bind exact page/route/method endpoints. Trusted identity, tenant and session determine the scope; client hints cannot authorize access. |
| Inertia and input integration | **PASS** | Tests use the actual Core page helper and Inertia manager. A complete reserved `ui` prop survives partial-only and partial-except requests. Core CSRF/frame handling remains in the request path. Failures/unavailable state cannot attach a successful snapshot. |
| Previous-version adapter | **PASS** | The prerelease V1 envelope has different fields from V2 and is genuinely decoded, normalized and re-encoded. Unsupported versions and V2-only capabilities reject, including default-minimum workspace plugins with named slots. |
| Stale-response rejection | **PASS** | Identity/tenant/session changes clear pending state and snapshots, including responses arriving after cancellation. Exact ticket, page/drawer generation, request order and schema checks prevent late or older control snapshots from returning. |
| Per-tab history isolation | **PASS** | Two logical tabs sharing one session are exercised through the real server-side Inertia adapter. Each acknowledges only its own accepted navigation. Absent, invalid or mismatched hints clear history; rendered but unaccepted responses and failed retries do not consume that requirement. |
| Independent review | **PASS** | Whole-branch review found five Important defects and no Critical defects. One combined correction pass addressed all five. The scoped re-review accepted every correction and independently reran the focused Go regressions and the applicable client suites. The final compatibility review also reran both compiler profiles and all 103 client tests. |

The implementation tests are in [neutral contracts](../../../ui/contract_test.go),
[DTO validation](../../../ui/validation_test.go),
[response validation](../../../ui/response_test.go),
[module registration](../../../module/ui_descriptions_test.go),
[HTTP integration](../../../uihttp/adapter_test.go),
[Inertia integration](../../../uihttp/inertia_test.go),
[generated client contracts](../../../ui/examples/generated/contract.test.ts)
and [client lifecycle tests](../../../resources/js/lib/ui/transport.test.ts).

## Commands and results

Local runtime: Go **1.26.11**, Node **24.22.3**, npm **11.19.1** and Python
**3.12.14**. The verification lockfile pins TypeScript **5.9.3**, Vitest
**3.2.7** and `@types/node` **22.15.30**. Hosted CI uses Node 22 and the same
pinned client verification lockfile.

| Command | Result |
| --- | --- |
| `npm ci --prefix ui/verification --ignore-scripts` | **PASS** — pinned tools installed |
| `bash .github/scripts/verify-ui-contract.sh` | **PASS** — formatting, standard-library boundary, focused Go tests, generated-byte drift, strict and generated-app TypeScript, 103 client tests and full cross-language fixtures |
| `TERM=xterm-256color GOMAXPROCS=2 GOFLAGS=-p=2 GOTOOLCHAIN=local go test -json -count=1 ./...` | **PASS** — 2,299 passing test events, six explicit skips, zero failures; 53 passing packages and 26 packages with no tests |
| `npm --prefix ui/verification run typecheck:app` | **PASS** — production runtime and generated consumer compile using the actual installer template (ES2020/DOM, no automatic ambient types) |
| `go vet ./ui/... ./uihttp ./module` | **PASS** — exit 0, no diagnostics |
| `go test -race -count=1 ./ui` | **PASS** — race-enabled neutral package tests |
| `go test -count=1 ./internal/apppackages ./installer` | **PASS** — newly incorporated Core fixes |
| `python3 docs/ui/phase0/inventory/verify.py` | **PASS** — captured inventory: 257 files, 250 standard and seven special |
| Imported Git blob SHA/length verification | **PASS** — 95 original files accounted for; unchanged historical proofs/evidence |
| `git diff --cached --check -- . ':!docs/ui/phase0'` | **PASS** — new/changed implementation whitespace; original phase 0 bytes deliberately preserved |

Go totals include parent tests and subtests. Client tests comprise 52 raw
contract tests, 33 transport/history tests and 18 generated-contract tests.
The round trip preserves all five complete concrete responses and every
representable current/prior schema fixture; it does not substitute a
version-number check for conversion.

The full Go log's SHA-256 is
`42b067468418fa4ec42f727710f593fa82611f6edf862439a64aebb20ec0f8e8`.
A compact machine-readable record is in
[verification-summary.json](verification-summary.json).

### Explicit skips in the broader Core suite

None of the Phase 1 contract, integration or client acceptance tests skipped.
The complete Core suite reported these six pre-existing conditional skips:

| Test | Reported condition |
| --- | --- |
| `catalogue.TestShippedProfileLabelsAreValidProductWords` | No shipped product profiles |
| `scaffold.TestGeneratedModuleBuildsAndRunsTwoTenantFeature` | `GORAZANA_SCAFFOLD_TEST_APP` is unset |
| `setup.TestKeptFilesDoNotNeedStarterOnlyPaths` | The app-oriented fixture reports it is not an application Git checkout |
| `setup.TestNoGoIdentifierIsNamedLikeTheModule` | The same app-checkout precondition is unavailable |
| `setup.TestInspectPostgresSchemaPrivilegesAndSSLMode` | `STARTER_INIT_TEST_PG_ADMIN` is unset |
| `setup.TestWizardEndToEnd` | `STARTER_INIT_E2E_ROOT` is unset |

An earlier run inherited `TERM=dumb` and exposed the existing console password
prompt fixture's terminal-mode assumption. The unchanged test and the full
suite pass with `TERM=xterm-256color`; no console source or test was changed.
The six skipped cases are reported separately and are not counted as passes.

## Corrections verified during final review

1. **History acknowledgement is per browsing context.** The shared session
   cursor was removed. `X-Gorazana-UI-History-Scope` is only a comparison hint
   for history rotation. `UINavigationHistory` records the last accepted
   authoritative navigation separately from async data adoption.
2. **Regular expressions use the same admitted syntax.** Quantified bare
   anchors reject. Node constructed all 20 admitted expressions and rejected
   all six bare-anchor repetition probes; escaped literals and valid repeated
   groups remain supported.
3. **Custom text codecs cannot contradict generated DTOs.** Recursive shape
   admission rejects JSON and text codecs on both values and pointers. Eight
   text-codec receiver/field combinations reject; ordinary nested controls
   remain supported.
4. **Collection nullability agrees across languages.** Positive minimums on
   direct slices reject `null` and narrow TypeScript accordingly. Pointer
   nullability, no/zero minimum and optional omission remain supported. A real
   selected phone plugin exercises the emitted decoder and Go validation.
5. **Named action slots enforce their effective schema minimum.** Both Go and
   generated clients reject V1 for the workspace contract, including omitted
   or explicitly V1 declared minimums. V2 remains valid.

## Generated-application compatibility correction

The first full implementation run, [46414697765](https://github.com/gorazana/core/actions/runs/46414697765)
on `6e2312b1c72a8f040e9d5f9435a6aa815b5f3fbf`, passed the complete Go suite
(2,299 passes, six skips) and the original UI contract job (99 passes), but
failed the generated application's frontend build. Authentication succeeded.
The compiler rejected `Object.hasOwn`, the direct `AggregateError` symbol,
and the frozen conditional-header inference under the app's existing
ES2020 library configuration.

The bounded correction preserves those application settings. Runtime and
emitted schema checks use `Object.prototype.hasOwnProperty.call`. Header
branches return separate frozen objects. Callback failures retain the native
aggregate error where available and preserve its name, message and ordered,
non-enumerable errors list on the ES2020 fallback path. Four additional
regressions cover these behaviors.

[`tsconfig.app.json`](../../../ui/verification/tsconfig.app.json) extends the
actual installer template, checks production UI runtime and generated wire
code, and disables automatic ambient type packages. Its compiler gate is
part of the consolidated script alongside the stricter ES2022 test harness.
It reproduced the hosted diagnostics plus the emitted decoder's equivalent
use before the fix, and now passes. Independent review reran both compiler
profiles and all 103 client tests successfully. A fresh complete Core run
also passed with 2,299 passes, six skips and no failures after the correction.

## Hosted verification and review boundary

The CI checkpoint at `308e7d6a5e65e4a9d64ddeca1aaacad8229b5ddd` completed
successfully in [run 46401373983](https://github.com/gorazana/core/actions/runs/46401373983).
Both existing verification jobs passed with:

```yaml
GH_TOKEN: ${{ secrets.GORAZANA_CI_TOKEN || secrets.GORAZANA_READ_TOKEN }}
```

The branch workflow adds the UI contract job alongside the complete Core Go
suite and real private-package lifecycle job. Final hosted status must be
checked against this report's containing commit in
[the branch runs](https://github.com/gorazana/core/actions?query=branch%3Aa1%2Fui-phase1).
The release-tag job is intentionally ineligible on this review branch.

Phase 1 establishes contracts and integration fixtures. The later kit phase
will wire the per-tab navigation acknowledgement into its browser router,
implement the React renderers and all seven production workspace plugins,
and run their visual, accessibility and per-primitive CSP gates. The missing
history hint has a conservative clearing default in the current server.
Historical phase 0 measurements and screenshots remain evidence of those
experiments, not a new production-browser or performance certification.

Stop for owner review here. Do not merge Core main, create a release tag,
start the native spike or begin module page conversion as part of this
checkpoint.
