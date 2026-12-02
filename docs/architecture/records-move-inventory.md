# Records move inventory

Inventoried for P-A step 3 at core `4147f37813923571c20eab1c8f309be4a41d7c80`; moved under the owner's subsequent D-12 authorization from core `a8f0dbfb2058114e74062fc8b6d88e7da58f7cca`.

The canonical destination is [gorazana/records](https://github.com/gorazana/records/tree/main/core). The following **113 files / 1,685,601 bytes** retain their original relative layout under `core/`, including binary evidence and the isolated reproduction modules. The [complete index](https://github.com/gorazana/records/blob/main/core/README.md) links each destination to its immutable Core source; the [manifest](https://github.com/gorazana/records/blob/main/core/manifest.json) records Git blob identities, modes, sizes and SHA-256 checksums. [Core's records index](../records.md) points readers to each collection.

The destination import is merged at [records `7c2bd1af1bf54b523ebc8203fa1547a62993365f`](https://github.com/gorazana/records/commit/7c2bd1af1bf54b523ebc8203fa1547a62993365f), tree `06fafa7d63d1745c79a4a3790adf0cd9c00ed49e`. Every imported remote blob identity, file mode and byte count matched its Core source before this cleanup.

This move closes process-record gap **G-178**. The source copies are removed only after the destination import is published and verified; current architecture decisions and runnable Core fixtures remain in Core. The records move itself did not archive a repository; the separate testbench archive is recorded below.

| Group | Tracked files |
| --- | ---: |
| Lead notice | 1 |
| Release evidence | 1 |
| Evidence directory | 3 |
| Development verification reports | 3 |
| UI phase 0 | 100 |
| UI phase 1 | 4 |
| UI phase 2 | 1 |

Total: **113 tracked files**.

## Lead notice

- `docs/LEAD-NOTICE.md`

## Release evidence

- `docs/release-v0.6-evidence.md`

## Evidence directory

- `docs/evidence/cli/README.md`
- `docs/evidence/cli/bash-root-help.png`
- `docs/evidence/cli/powershell-root-help.png`

## Development verification reports

- `docs/development/auth-contracts-verification.md`
- `docs/development/native-headless-verification.md`
- `docs/development/single-tool-verification.md`

## UI phase 0

- `docs/ui/phase0/.gitignore`
- `docs/ui/phase0/OWNER-APPROVAL.md`
- `docs/ui/phase0/PROVENANCE.md`
- `docs/ui/phase0/README.md`
- `docs/ui/phase0/REPRODUCING.md`
- `docs/ui/phase0/WORK-PLAN.md`
- `docs/ui/phase0/evidence/browser-startup-fixed.json`
- `docs/ui/phase0/evidence/ci-reruns.json`
- `docs/ui/phase0/evidence/codegen-verification.txt`
- `docs/ui/phase0/evidence/described-desktop.png`
- `docs/ui/phase0/evidence/described-phone.png`
- `docs/ui/phase0/evidence/go-verification.txt`
- `docs/ui/phase0/evidence/handwritten-desktop.png`
- `docs/ui/phase0/evidence/handwritten-phone.png`
- `docs/ui/phase0/evidence/inventory-verification.json`
- `docs/ui/phase0/evidence/launcher-lifecycle.json`
- `docs/ui/phase0/evidence/launcher-smoke.json`
- `docs/ui/phase0/evidence/launcher-verification.txt`
- `docs/ui/phase0/evidence/results.json`
- `docs/ui/phase0/evidence/runtime-verification.txt`
- `docs/ui/phase0/evidence/styling-cssmodules-dark.png`
- `docs/ui/phase0/evidence/styling-cssmodules-phone.png`
- `docs/ui/phase0/evidence/styling-radix-dark.png`
- `docs/ui/phase0/evidence/styling-radix-phone.png`
- `docs/ui/phase0/evidence/styling-tailwind-dark.png`
- `docs/ui/phase0/evidence/styling-tailwind-phone.png`
- `docs/ui/phase0/evidence/verification-history.json`
- `docs/ui/phase0/import-manifest.json`
- `docs/ui/phase0/import-validation.json`
- `docs/ui/phase0/inventory/README.md`
- `docs/ui/phase0/inventory/pages.csv`
- `docs/ui/phase0/inventory/pages.json`
- `docs/ui/phase0/inventory/review-a.md`
- `docs/ui/phase0/inventory/review-b.md`
- `docs/ui/phase0/inventory/source-files.txt`
- `docs/ui/phase0/inventory/source-tree.json`
- `docs/ui/phase0/inventory/summary.json`
- `docs/ui/phase0/inventory/verify.py`
- `docs/ui/phase0/proof/.gitignore`
- `docs/ui/phase0/proof/README.md`
- `docs/ui/phase0/proof/browser/index.html`
- `docs/ui/phase0/proof/browser/input/token-mapping.json`
- `docs/ui/phase0/proof/browser/input/tokens.source.json`
- `docs/ui/phase0/proof/browser/package-lock.json`
- `docs/ui/phase0/proof/browser/package.json`
- `docs/ui/phase0/proof/browser/scripts/run-isolated.mjs`
- `docs/ui/phase0/proof/browser/scripts/tokens.mjs`
- `docs/ui/phase0/proof/browser/scripts/verify-ownership.mjs`
- `docs/ui/phase0/proof/browser/scripts/verify.mjs`
- `docs/ui/phase0/proof/browser/src/baseline/HandwrittenPage.tsx`
- `docs/ui/phase0/proof/browser/src/generated/tokens.css`
- `docs/ui/phase0/proof/browser/src/kit/DescribedPage.tsx`
- `docs/ui/phase0/proof/browser/src/kit/Styling.tsx`
- `docs/ui/phase0/proof/browser/src/kit/base.css`
- `docs/ui/phase0/proof/browser/src/kit/field-registry.tsx`
- `docs/ui/phase0/proof/browser/src/kit/kit.module.css`
- `docs/ui/phase0/proof/browser/src/kit/parts.tsx`
- `docs/ui/phase0/proof/browser/src/kit/tailwind.css`
- `docs/ui/phase0/proof/browser/src/main.tsx`
- `docs/ui/phase0/proof/browser/src/plugins/amount.tsx`
- `docs/ui/phase0/proof/browser/src/types.ts`
- `docs/ui/phase0/proof/browser/tsconfig.json`
- `docs/ui/phase0/proof/browser/vite.config.ts`
- `docs/ui/phase0/proof/codegen/README.md`
- `docs/ui/phase0/proof/codegen/cmd/roundtrip/main.go`
- `docs/ui/phase0/proof/codegen/failed-generic/draft.ts`
- `docs/ui/phase0/proof/codegen/failed-generic/phone.ts`
- `docs/ui/phase0/proof/codegen/failed-generic/wire.ts`
- `docs/ui/phase0/proof/codegen/go.mod`
- `docs/ui/phase0/proof/codegen/package.json`
- `docs/ui/phase0/proof/codegen/plugin/phone/options.go`
- `docs/ui/phase0/proof/codegen/proof.json`
- `docs/ui/phase0/proof/codegen/proof.roundtrip.json`
- `docs/ui/phase0/proof/codegen/test-runtime.cjs`
- `docs/ui/phase0/proof/codegen/ts/decoder.ts`
- `docs/ui/phase0/proof/codegen/ts/generated/draft.ts`
- `docs/ui/phase0/proof/codegen/ts/generated/phone.ts`
- `docs/ui/phase0/proof/codegen/ts/generated/wire.ts`
- `docs/ui/phase0/proof/codegen/ts/narrowing.ts`
- `docs/ui/phase0/proof/codegen/tsconfig.generic.json`
- `docs/ui/phase0/proof/codegen/tsconfig.json`
- `docs/ui/phase0/proof/codegen/tygo-generic.yaml`
- `docs/ui/phase0/proof/codegen/tygo.yaml`
- `docs/ui/phase0/proof/codegen/wire/fixture.go`
- `docs/ui/phase0/proof/codegen/wire/generic_probe.go`
- `docs/ui/phase0/proof/codegen/wire/proof.go`
- `docs/ui/phase0/proof/contract/DESIGN.md`
- `docs/ui/phase0/proof/contract/README.md`
- `docs/ui/phase0/proof/contract/benchmark-schema.json`
- `docs/ui/phase0/proof/contract/cmd/fixtures/main.go`
- `docs/ui/phase0/proof/contract/contract.go`
- `docs/ui/phase0/proof/contract/contract_test.go`
- `docs/ui/phase0/proof/contract/examples.go`
- `docs/ui/phase0/proof/contract/examples.json`
- `docs/ui/phase0/proof/contract/go.mod`
- `docs/ui/phase0/proof/contract/registry.go`
- `docs/ui/phase0/proof/contract/validate.go`
- `docs/ui/phase0/proof/server/go.mod`
- `docs/ui/phase0/proof/server/go.sum`
- `docs/ui/phase0/proof/server/main.go`

## UI phase 1

- `docs/ui/phase1/PLAN.md`
- `docs/ui/phase1/README.md`
- `docs/ui/phase1/REPORT.md`
- `docs/ui/phase1/verification-summary.json`

## UI phase 2

- `docs/ui/phase2/AUTHORIZATION.md`

## Fixture migration

The checkout-only fixtures have moved as follows:

| Previous checkout path | New checkout path | Go module identity |
| --- | --- | --- |
| `testdata/fakeauth` | `testing/fixtures/fakeauth` | `github.com/gorazana/core/testdata/fakeauth` (unchanged) |
| `testdata/core-v2` | `testing/fixtures/core-v2` | `github.com/gorazana/core/v2` (unchanged) |

The independent-package verification script now uses the relocated fakeauth directory. The fakeauth README updates its checkout commands and the relative path used to verify against local core. Published dependency requirements, exported names, and nested module identities stay unchanged. No public deprecations or upgrade-table entries are added by these filesystem moves.

## Core-v2 fixture relocation

All six files from `testdata/core-v2` now live under `testing/fixtures/core-v2`, with their original bytes and module identity intact. The real-build CLI test `TestGeneratedPackageMigratesToSimulatedMajor` resolves the new directory with `filepath.Join(root, "testing", "fixtures", "core-v2")`. Its build, vet, test commands and assertions are unchanged. The owner authorized C2 to make this C1 consumer update alongside the directory move.

The repository-wide `testdata` directory is now empty and removed. Its F-6 and F-8 baseline records are removed with it; no new baseline or compatibility alias is needed for these checkout-only paths.

## UI fixture relocation assigned to Phase F

The owner explicitly assigned the `ui/examples` named-type relocation to the coordinated Phase F cutover. It is no longer a P-A step 3 blocker. Until that release, exported behavior and wire identities remain unchanged. The move cannot be treated as a purely physical relocation: `ui/shape.go` includes each named Go type's `reflect.Type.PkgPath()` in the contract shape. Moving a definition and adding a legacy type alias changes that identity.

An isolated relocation candidate preserved all exported Go names and the command entrypaths. Typed catalogue forwarding also preserved reassignments of legacy `kit.Text`, `phone.Field`, and `editor.Page`. However, generating the relocated implementation changed every options fingerprint and consequently the client contract digest and schema IDs. A pre-move client manifest passed to the legacy `examples.Application` then failed compilation with `ui: invalid contract at client manifest: server/client contract mismatch`.

Concrete before/after evidence from that candidate:

| Value | Before relocation | Relocation candidate |
| --- | --- | --- |
| Client contract digest | `f6903dad323d95ac75b00faab2a25426453cc34495f4de5966c38b7c9bc1b6b4` | `d161e22cdab7e0c111cf32b1367cc1899051daf573f3227987a318d1456ef052` |
| First options contract | `554d3ac3aee3ca583cb234ccb923683824083115aa5bdbe8997fd1c8cb27cf0c` | `30abcb32f85c11d61bb99c88ed5b9577b82ac603a0efeee1819be4654c728499` |
| Login schema v2 ID | `e994c9f4ea615945b72234bae3ad2e12a8b37fa7f53eb45fd6072a266a6d5d40` | `ddd106225636cbfd280f285f7dd6198f3b75989bc4831dcfa7fe33b6608c13f8` |

The UI relocation candidate is excluded from this change. The complete legacy UI implementation, assets, tests, and verification paths remain in their current locations and keep their original identities and fingerprints.

### Accepted owner decision

The owner approved moving this relocation to Phase F. That cutover must ship as a `v0.MINOR.0` release with the applicable upgrade rules and companion updates. The general UI hash algorithm remains unchanged during P-A. The later [No legacy owner decision](owner-decisions.md) governs the cutover: remove the old paths directly in its breaking 0.x release.

Core file relocations for P-A step 3 are complete under the owner decisions: the records move closes G-178, and both fakeauth and core-v2 live under `testing/fixtures`. The UI named-type relocation remains part of the coordinated Phase F cutover.

## Testbench archive

On 2026-12-02, [gorazana/testbench](https://github.com/gorazana/testbench) was archived through the existing authenticated owner connection. An independent repository API read confirmed `archived: true`. This closes **G-181**. The earlier notice commit `973d69866910ecc252f7bdf0bfcede4a6047cab4` remains historical notice evidence; the repository setting supplies the actual archive acceptance.

The [continuation record](https://github.com/gorazana/records/blob/6764972dfb705e123a9780acc9cf56dc2a53c900/core/architecture/phase-a/continuation-2026-12-02/README.md) and its [immutable acceptance snapshot](https://github.com/gorazana/records/blob/6764972dfb705e123a9780acc9cf56dc2a53c900/core/architecture/phase-a/continuation-2026-12-02/acceptance-2026-12-02T095340Z.json) preserve the archive result and the separate verification results with their exact source SHAs. The original architecture audit remains a historical snapshot.
