# Authentication contract release verification

Verified locally on **2026-11-30**. The authentication release candidate targets **Core v0.4.0**, **Defender v0.2.0** and **Tenancy v0.2.0**. Core v0.3.0 was already assigned to `aa5c7fd8a546c403e655b6eba0f49dcb034a15d9`; its UI and bootstrap changes were preserved and merged into this candidate. This report does not assert publication of the candidate tags.

The runs used Go 1.26.11 on Linux. Applications selected local package checkouts through the Go testbench. The three application bootstraps were generated before the concurrent UI/bootstrap merge. Their composition and browser results therefore establish the authentication changes against those original bootstraps; the subsequent merged-Core gates below cover the integrated source. A fresh consumer built from release artifacts is outside this report's completed evidence.

## Application compositions

| Exact composition | Observed result |
| --- | --- |
| **Core + Defender**, without Tenancy | Testbench installation, production frontend build and Go vet passed. Defender unit tests passed in 16 packages; five application feature packages passed, including authorization, administration, route URLs and large IDs. Vitest passed **78 tests in 11 files**. N25 lint reported **zero findings**. |
| **Core + Defender + Tenancy** | Testbench installation and migrations passed. The final Tenancy Testbench gate passed frontend generation/typechecking/build, Go vet, unit tests and applicable application feature suites, including authorization, identity and transfers. Vitest passed **64 tests in 8 files**. Defender-specific login, cookie and password-isolation coverage remained enabled. |
| **Core + fakeauth + Tenancy**, without Defender | Testbench installation, migrations and the complete applicable Tenancy gate passed, including frontend build, vet, unit tests, shared feature coverage and alternate-provider identity tests. Vitest passed **64 tests in 8 files**. Both the module and application dependency inventories contained no Defender. |

The optional Calendar integration had no Calendar provider installed and did not exercise Calendar scenarios. Defender-specific authentication assertions are conditional on Defender; shared Tenancy authorization and administration coverage runs with both providers.

The fakeauth fixture supplies in-memory accounts, identity and permissions through `security.*` contracts. Its schema inspection found **no authentication account tables**: the landlord database contained migrations, sessions, Tenancy tables and workspace tables, with no `users`, roles or permissions tables. All three inspected workspace tables had no account foreign keys. Alternate-provider tests exercise membership and administration without creating substitute authentication tables. Fakeauth is a guarded test fixture, not a production login provider.

## Real browser and database checks

Separate Chromium runs against the Defender-only and combined applications both loaded the real login page with HTTP 200 and the **“Sign in”** submit label. Each submitted a synthetic account, reached `/dashboard`, and received HTTP 200 from `/api/me` with the expected account. Both recorded zero browser errors and zero CSP violations; CSP bypass was disabled. Manifest and all three manifest icon requests returned 200.

A disposable **PostgreSQL 17** server ran the account-foreign-key migration test and all **12 Tenancy PostgreSQL storage tests**, including both snapshot/restore subcases. All passed. The migration test verified schema isolation, removal of the composite account foreign key, preserved rows and tenant foreign-key cascade, and repeatability. Storage tests covered migration/adoption, purge, transfers, retained tables, foreign-key cycles, snapshot/restore and rejection of lossy type changes. Core's SQLite migration preservation tests also passed. Final review added passing regressions for dependent views and external triggers, successive detachment with preexisting account orphans, retained foreign-key ID renumbering, rollback on newly damaged incoming references, and restoration of both connection PRAGMAs after failure.

## Generated package and merged Core

A newly generated `github.com/gorazana/contractproof` package was installed as `records/contractproof` in the combined application. Generation, migrations, production build, Go package/feature tests and **2 React tests** passed. N25 lint again reported **zero findings**. Selected-dependency tests passed for Core's catalogue and application-package resolver.

After integrating the concurrent Core changes, `go test ./...` passed in **53 tested packages**, and `go vet ./...` completed without findings. The UI contract gate exited zero under verified Node **22.23.5**: neutral dependency boundary, Go UI/HTTP/module tests, generated contracts for five pages and ten selected types, TypeScript checks, **103 tests in 3 files**, and five concrete Go → Node → Go fixture round trips all passed. The release-tag guard's **21 tests** passed; these are guard tests, not evidence of tag creation.

## Evidence records

The local release run retained concise results and full logs under `auth-native-v030/proofs/`: `defender-only-{features,vitest,n25}.log`, `defender-unit-tests.log`, `tenancy-combined-gates-final.log`, `fakeauth-tenancy-test-r2.log`, `fakeauth-schema-proof.json`, both fakeauth dependency inventories, `tenancy-postgres.log`, `generated-{add,test,n25}.log`, `selected-dependencies-tests.log`, and `core-ui-{contract,release-guard}.log`. Browser records are `login-defender-only/browser-proof.json` and `login-combined/browser-proof.json`; final Core results are `core-final-test.log` and `core-final-vet.log` in the release workspace root. Credentials and session material are excluded from this report.
