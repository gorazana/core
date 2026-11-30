# Single-tool verification

On 2026-11-29 the native Gorazana CLI generated an inventory package, composed it with defender and tenancy in a fresh Goravel application, and passed the package's Go and React tests. Application lint reported zero findings and the production frontend build passed.

## Revisions and inputs

| Input | Revision or setting |
| --- | --- |
| Core baseline | `48e9d7141283964807f0ce26586fb1c9eb9bd882`, with the consolidation changes applied |
| Defender | `1e50f870c08b6868c3e37adf64ea0a13264d1e7f`, registered as `access` |
| Tenancy | `927fd9bd2816e5fba54c91ce1d8a8330a9b70ad8`, registered as `tenancy` |
| Generated package | `github.com/gorazana/inventory`, group `records`, directory `.testbench/package` |
| Application | `.testbench/app`, Go module `goravel`, local core selected with `--core .` |
| Goravel | Skeleton tag and framework requirement both `v1.18.0` |

Both sibling checkout HEADs matched their local `origin/main` tracking refs. Their working trees also contained separate edits to CI, README and feature fixtures under `_testbench/`. The package test selected inventory's feature suite. The generated package, application and core all required `github.com/goravel/framework v1.18.0`. Core's `go.mod` and `go.sum` had no changes against the baseline.

Documentation-only main commits through `5646f946ac506abc630eb360bef3c7b97af87938` were integrated unchanged before publication. They did not change the verified executable code.

## Fresh applications with `new`

Both runs used the current local core checkout and a fresh destination.

| Command | Observed result |
| --- | --- |
| `go run ./cmd/gorazana new <dir> --core . --skip-frontend` | Passed in 74.2 seconds. Verified application key generation, migrations, the exact framework `v1.18.0` requirement and the absence of starter Git metadata, a testbench marker, `node_modules/` and frontend build output. |
| `go run ./cmd/gorazana new <dir> --core .` | Passed in 399.4 seconds. Verified application key generation, migrations, frontend types, routes, glyphs, TypeScript and the Vite build. Verified the exact framework `v1.18.0` requirement and the absence of starter Git metadata and a testbench marker. |

## Fresh testbench application run

The following commands use the core repository as their working directory. The application lint and build run in `.testbench/app`.

| Command | Observed result |
| --- | --- |
| `go run ./cmd/gorazana testbench reset` | Passed in 16.3 seconds and removed the previous marked app. |
| `go run ./cmd/gorazana new-package inventory --group records --dir .testbench/package` | Generated the standalone package and its app-level feature suite. |
| `go run ./cmd/gorazana testbench init --core .` | Passed in 305.4 seconds. Initialized the default `.testbench/app` through the shared initializer and installed the local core. |
| `go run ./cmd/gorazana testbench add ../defender ../tenancy .testbench/package` | Passed in 52.1 seconds. Linked all three checkouts, generated frontend types and glyphs, built the Go application and ran migrations. Bootstrap listed access, tenancy and inventory in that order. |
| `go run ./cmd/gorazana testbench test .testbench/package` | Passed in 70.2 seconds. Package vet, uncached Go unit tests, copied feature tests and both inventory Vitest cases passed. |
| `npm run lint` | Passed in 82.1 seconds with zero findings. The lint path includes the linked inventory sources. |
| `npm run build` | Passed in 205.8 seconds. Glyph checks, TypeScript checking and the Vite production build passed. |

## Focused checks and review

- Installer checks covered stable v1.18.x releases, unsupported versions, prereleases, missing requirements and version replacements. A failure-path fixture confirmed the installer left application files intact.
- Focused Go tests passed for `internal/appinit` and `cmd/gorazana`. The shared initializer uses the same Goravel `v1.18.0` skeleton clone for `new` and `testbench init`. Fixture checks confirmed an ordinary app has no inherited `.git` directory or testbench marker. With `--skip-frontend`, the initializer still sets up the backend and omits `npm ci`, `npm run types`, `npm run glyphs` and `npm run build`.
- The application architecture suite passed all 84 tests and preserved all 72 existing `expect` sites.
- Testbench checks covered descriptor edits and repeat registration, feature import rewriting and fixture copying, and ownership checks for reset. Review also covered duplicate keys, checkout relocation and import aliases that differ from a package's path.
- The shared scaffold's inventory golden fixture and component tests cover the generated page. The page supplies its empty state to DataTable and identifies rows by ID.
- The HTTP brand icon regression reproduced startup failure for a linked package. After the fix, `go test ./http -run '^TestBrandIcons' -count=1` passed for linked and ordinary package roots, including rejection of linked asset directories and SVG files.
- Generated CI uses the current repository's default checkout credential and a separately configurable token for private Gorazana dependencies. The workflow was reviewed and the CLI sequence ran locally. A hosted Actions run was outside this verification.

## Release references

At the time of this 2026-11-29 verification, `@latest` resolved to `v0.1.0`, which predates `new` and `testbench`, and these changes were published on `main`. This report records that earlier verification. The [README](../../README.md) contains the v0.2.0 release commands.

## Final gates

| Gate | Status |
| --- | --- |
| Fresh application via `new` | Passed with the local core checkout. |
| Fresh application via `new --core <checkout> --skip-frontend` | Passed with the local core checkout and backend setup. |
| Full application frontend suite | Passed across 127 files. 923 tests passed, one chart selector test was intentionally skipped and zero tests failed. The initial six-tab accessibility test hit its 5-second timeout under host contention. The rerun used one worker and a 20-second Vitest CLI timeout with the original assertions. |
| Full core Go tests | Passed: 48 test packages and 1862 test/subtest pass events, zero failures. The live generated-module build and two-tenant feature test ran and passed. |
| Full core Go vet | Passed: `go vet ./...`. |
| Goravel pin, module links and N25 inventory | Passed: core and app resolve framework v1.18.0; all three checkout symlinks have the expected targets; the N25 inventory covers 29 page/helper files with zero findings and explicitly includes the linked inventory page. |
| `testbench serve` HTTP smoke check | Passed: GET /login returned HTTP 200 with an Inertia page. The test server was stopped afterward. |

## Additional regression evidence

The JavaScript module-discovery suite passed 74 tests and the N25 rule suite passed 11, including deliberately invalid fixtures that confirmed lint still rejects violations. The isolated session test fixture now imports the already-pinned SQLite embedded runtime, following the other core fixtures; production session code and assertions are unchanged. Its focused test and the subsequent full uncached Go run passed.

The full Go command was `GORAZANA_SCAFFOLD_TEST_APP=.../.testbench/app go test -json -count=1 ./...`, with `GOMAXPROCS=2` and `GOFLAGS=-p=1` for this shared host.

## Conditional test coverage

The Go run retained 5 existing conditional test skips:

- `TestShippedProfileLabelsAreValidProductWords`: the enterprise-starter profile catalogue is absent from the standalone core checkout.
- `TestKeptFilesDoNotNeedStarterOnlyPaths`: the legacy test expects an enterprise-starter Git checkout above the extracted module.
- `TestNoGoIdentifierIsNamedLikeTheModule`: the legacy identifier-renaming scan expects that same enterprise-starter checkout.
- `TestInspectPostgresSchemaPrivilegesAndSSLMode`: STARTER_INIT_TEST_PG_ADMIN was not configured; this opt-in test creates a disposable PostgreSQL role and database.
- `TestWizardEndToEnd`: STARTER_INIT_E2E_ROOT was not configured; this opt-in test rewrites a disposable enterprise-starter clone through its interactive wizard.

No new-command, installer, native testbench or live scaffold test was skipped. Packages reported as having no test files are separate from these test skips. The frontend chart test is conditional on chart selectors being present; this composed application has none.

## Publication

This report accompanies the implementation commit. The delivery message records the published main commit SHA and remote verification. No release tag is created by this main-branch publication.
