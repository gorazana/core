# Core v0.6 release evidence

**Core main passed all eight verification jobs. Core v0.6.0 publication is blocked.** Both tag-job attempts failed before runner assignment and produced no steps or logs. The cause is unconfirmed because the job annotations were unavailable. No v0.6.0 tag was present at this checkpoint. Go 1.26.11, Goravel v1.18.0, Node.js 22 and Native's Wails v3.0.0 remain pinned. [Main run](https://github.com/gorazana/core/actions/runs/46499302980) · [First tag attempt](https://github.com/gorazana/core/actions/runs/46499302980/job/142143241880) · [Tag retry](https://github.com/gorazana/core/actions/runs/46499302980/job/142145901329)

## Release revisions

| Repository | Tag | Verified main/tag revision | Hosted CI |
| --- | --- | --- | --- |
| Core | v0.6.0 pending | Merge commit `40ce135e46560568f2f4491090ffce6b68e148b5`; tag target pending. | [PR #2](https://github.com/gorazana/core/pull/2) · [Passing PR workflow](https://github.com/gorazana/core/actions/runs/46495890430) · [Main verification](https://github.com/gorazana/core/actions/runs/46499302980) |
| Defender | v0.3.0 | `bd72d42f9be092522b717bb4ec2abd62d3bae629` | [Main, three jobs passed](https://github.com/gorazana/defender/actions/runs/46492892847) · [Tag, three jobs passed](https://github.com/gorazana/defender/actions/runs/46492901390) |
| Tenancy | v0.3.0 | `08026bdc59141edd479f294c0481b29d6993a8e3` | [Main, three jobs passed](https://github.com/gorazana/tenancy/actions/runs/46491864049) · [Tag, three jobs passed](https://github.com/gorazana/tenancy/actions/runs/46491873444) |
| Native | v0.1.2 | `74e4cf7577349f24947d4e8876b1f57fb74e2109` | [Main, two jobs passed](https://github.com/gorazana/native/actions/runs/46489909552) · [Tag, two jobs passed](https://github.com/gorazana/native/actions/runs/46489922035) |

### Previously published tags

| Repository | Tag | Preserved commit |
| --- | --- | --- |
| Core | v0.1.0 | `48e9d7141283964807f0ce26586fb1c9eb9bd882` |
| Core | v0.2.0 | `43ef75145bcf198e9592e9b4ecafb1871d5600bf` |
| Core | v0.3.0 | `aa5c7fd8a546c403e655b6eba0f49dcb034a15d9` |
| Core | v0.4.0 | `d04a766143e2611f1666ac6b865210a16336c2e1` |
| Core | v0.5.0 | `21b239ec37b683a52260c3e06f385674b625bfdb` |
| Defender | v0.2.0 | `4899dc31ac6923ce66bc9120f9332c56f45686f1` |
| Tenancy | v0.2.0 | `ed22977787fe5b212006c96f5a1abf48039fd3be` |
| Native | v0.1.0 | `d60f73e1e29128600e76290373712e1657dac91d` |
| Native | v0.1.1 | `401bcffa4f80a61dbda8f0c7c6c195379b325af7` |

## Results by requested item

| Item | Result | Evidence |
| --- | --- | --- |
| 1. Publish Native unchanged | Pass | Native v0.1.0 points to the original B1 commit `d60f73e1e29128600e76290373712e1657dac91d`. [Headless CI](https://github.com/gorazana/native/actions/runs/46467599216) |
| 2. Repair and merge core PR #1, then pin Native to published core | Pass | Fixed stale provider assertions. The merge commit `21b239ec37b683a52260c3e06f385674b625bfdb` became core v0.5.0. Native v0.1.1 pins that Go release without a replacement. [Core PR #1](https://github.com/gorazana/core/pull/1) · [Core main CI](https://github.com/gorazana/core/actions/runs/46469286874) |
| 3. Test packages independently | Pass | Plain and tenant packages boot and exercise CRUD independently. The mixed Linux bench verifies tenant route scoping, declared fixture grants, and replacement by real providers. [Generated-package job](https://github.com/gorazana/core/actions/runs/46495890430/job/142120594328) |
| 4. Publish facades | Pass | App and generated-package facades, Defender `Accounts()`, and Tenancy `Manager()` are declared and exercised. Both companions shipped at v0.3.0. [App facade stub](../stubs/app/facades/facades.go.stub) · [Manifest field reference](../README.md#package-manifest) |
| 5. Windows, CLI diagnostics, private access and CI | Pass | Windows covers cleanup, recovery, junction fallback and authenticated Go resolution. Companion Windows jobs passed real browser sign-in, Defender/Tenancy, Tenancy/fakeauth and Native benches. [Defender](https://github.com/gorazana/defender/actions/runs/46492901390/job/142109958757) · [Tenancy](https://github.com/gorazana/tenancy/actions/runs/46491873444/job/142106307162) · [Native](https://github.com/gorazana/native/actions/runs/46489922035/job/142099430228) |
| 6. Document setup and development | Pass | The setup and package reference covers manual Windows installation, source ownership and the package manifest. The worked example creates an app and package, tests the package, publishes a version and installs it. [README](../README.md) · [Getting started](getting-started.md) |
| 7. Version policy and compatibility | Pass | App and bench install check package core ranges. The simulated v2 migration updates package imports and validates the result. The education profile resolved both released v0.3.0 modules and recorded 27 landlord migrations. [Profile job](https://github.com/gorazana/core/actions/runs/46491307931/job/142110190993) · [v2 test fixture](../testdata/core-v2) |
| 8. CLI usability and self-management | Pass | Grouped Cobra help, progress and verbosity, terminal-only creation prompts, doctor, completion and self-update/removal have focused checks. Actual native terminal captures show the help on both platforms. [Bash screenshot](evidence/cli/bash-root-help.png) · [PowerShell screenshot](evidence/cli/powershell-root-help.png) |
| 8i. Upgrade an existing application | Pass on published v0.5.0 to candidate sources | The real app retained its config, module list, resource edits and SQLite data. The upgrade merged a customized bootstrap. Separate controlled tests cover divergent upstream resource edits and conflicts. [Upgrade proof](#authentic-v050-application-upgrade) |

The previous-tag table records preserved historical targets. B2 did not repeat earlier B1 core, Defender or Tenancy deliveries.

## Linux verification

| Scenario | Observed result |
| --- | --- |
| Core | Complete Go test suite and vet passed on local commit `9e68dfe64fd143e3f1ea4e05bfaee09b9f4582be`. |
| Plain and tenant package development | Generated and tested each package alone. Both real HTTP feature suites passed in one mixed bench. Adding Defender and Tenancy removed the automatic fixture configuration and the recomposed host passed the package gate. [Independent package gate](../.github/scripts/verify-independent-packages.py) |
| Defender alone | A real browser signed in with seeded credentials, reached the dashboard and obtained HTTP 200 from authenticated `/api/me` with the expected identity. The dependency inventory excluded Tenancy and there were zero browser errors. |
| Tenancy with an alternative identity provider | The standalone suite passed with the guarded fakeauth provider. Membership and tenant-realm isolation passed, and the database checks found no SQL authentication tables or user foreign keys on workspace tables. |
| Education profile | Installed core v0.6.0 with Defender and Tenancy v0.3.0 from isolated candidate sources. Built assets and the Go app, ran the app tests and migrations, and verified 27 landlord migration records. Companion resolution used exact versions without local replacements. Hosted CI subsequently repeated this check against the actual companion tags. [Profile gate](../.github/scripts/verify-profiles.sh) |
| Package-major migration | The upgrade-package fixture exercises the future Go /v2 import path. The simulated core v2 module is kept under testdata. [Fixture](../testdata/core-v2) |

## Authentic v0.5.0 application upgrade

1. Downloaded the published v0.5.0 module and installed its CLI. Its archive checksum matched `h1:9yXN1s5fSFGqtAWHpxb4hwG/UI8XjKbzJmP9Y+gkinI=` and the go.mod checksum matched `h1:SXXqPMYZfEUgfhrFFfrrvanF4XX2vv4s+YmL1YMWMZI=`. Created a bare app with the old CLI, then added a local module, an app-owned migration, a bootstrap comment, a custom config value, a published resource edit and a SQLite sentinel row. The customized v0.5.0 app compiled.
2. Served candidate commit `9e68dfe64fd143e3f1ea4e05bfaee09b9f4582be` as v0.6.0 through a temporary Go proxy and isolated module cache. Neither version used a replacement. The shared module cache remained free of synthetic v0.6.0 records.
3. Ran `gorazana upgrade --to v0.6.0 --dry-run`. The plan listed one update, one merge and zero conflicts. All 18,846 app file hashes matched before and after.
4. Ran the same command without `--dry-run`. It published `app/facades/facades.go` and merged the new facades wiring into the customized bootstrap. The app-owned module registration, provider, config, edited resource and environment file retained their exact bytes. The two release trees have identical upstream content for the edited resource.
5. Types, glyphs, frontend build and migration completed. The CLI reported exactly one app-owned migration, SQLite retained the sentinel row, and the new table existed. The lock recorded 530 publication baselines and cleared its pending marker. The upgraded app compiled; repeating the command reported that it was already current.

Separate controlled tests exercise diverging upstream resource edits, successful three-way merges, conflicting edits with preserved app content and .orig/.rej sidecars, conflict acceptance, rollback, resume, and major/range rejection. [Upgrade tests](../internal/appupgrade/upgrade_test.go)

## Windows and release gates

The Bash and Windows PowerShell screenshots show the actual native terminals running the help from candidate `440d455213c74076ecce2f665eaaffb8d60ffb73`. The checked-in captures map from local `8dc3b771ca62dec79eff068a00cfdaf86a9b17db` to [GitHub 4d0b9d15](https://github.com/gorazana/core/commit/4d0b9d15fe5bd3c09ec162bc491808343ae05fc9). [Captures and commands](evidence/cli/README.md)

The hosted Windows app lifecycle passed on `1be9fb178bf8847fea10038fc44f4eccdacc834d`. The job booted a bare server, checked GET and HEAD, generated plain and tenant packages and exercised init, add, test and reset with the package sources preserved. An earlier run served the plain package page successfully, then failed when Windows attempted to remove an open SQLite file. The generated test now closes its database connections before temporary directory cleanup. [Passing Windows lifecycle](https://github.com/gorazana/core/actions/runs/46485745071/job/142084712655) · [Earlier failure](https://github.com/gorazana/core/actions/runs/46483668496/job/142077391760)

The same run passed the Linux Go suite, UI contract check, generated package tests, Defender-only sign-in, fakeauth/Tenancy composition and package lifecycle. The released-companion profile row failed and the tag job was skipped. The later Windows gate also requires the full Go suite, vet and frontend lint. [Job results](https://github.com/gorazana/core/actions/runs/46485745071) · [Windows gate](../.github/scripts/verify-windows.ps1)

All eight verification jobs passed on the final PR head `0ba07cd33e2a4d6e67d539b2d669228831a82489`. Windows recorded 2,496 passing tests, eight skipped and zero failures. Vet, bare HTTP, npm lint/build and the plain and tenant init/add/test/reset lifecycles passed. PR #2 merged at `40ce135e46560568f2f4491090ffce6b68e148b5` with identical Git tree `8ad31fba9f38fb812a3908c0839c17b3fd768072`. [PR Windows job](https://github.com/gorazana/core/actions/runs/46495890430/job/142120594427) · [Released education-profile job](https://github.com/gorazana/core/actions/runs/46495890430/job/142120594104)

On the merge commit, Linux Go, the UI contract, all five Linux package jobs and Windows completed successfully. The Windows job includes the full Go suite, vet, bare HTTP checks, generated plain and tenant feature tests, frontend lint/build and bench reset. Only the publication job failed. [Main Windows job](https://github.com/gorazana/core/actions/runs/46499302980/job/142132596968) · [Main education-profile job](https://github.com/gorazana/core/actions/runs/46499302980/job/142132596911)

Native desktop-window acceptance remains an owner-run check. This release used the existing UI contract gate; shared UI-kit implementation, the separate ui-react repository and the A2 branch were outside scope.
