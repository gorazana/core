# Core v0.6 release evidence

**Pre-tag checkpoint, 30 November 2026.** The local Linux proofs below passed. The released-companion profile passed on Linux. Final hosted Linux and Windows results on the release revision and the core v0.6.0 tag remain pending. The target toolchain is Go 1.26.11, Goravel v1.18.0 and Node.js 22. Native retains Wails v3.0.0.

## Candidate provenance

Each pair identifies a local integration commit and the GitHub commit with the same source tree. These are candidate checkpoints. Use the final main commit and its completed workflow when recording a release.

| Repository | Local integration commit | Published checkpoint | Hosted verification |
| --- | --- | --- | --- |
| Core | `61ad2b53b7847e3521e10dea502c1d5606bb9c21` | [c1cca83b](https://github.com/gorazana/core/commit/c1cca83b7a4087d1f1966dcc1c583b89f21b7fb3) | [Core CI](https://github.com/gorazana/core/actions/workflows/ci.yml) |
| Defender | `357ad34977d3fd573186beabc3618e49b72e81ad` | [874874d7](https://github.com/gorazana/defender/commit/874874d700b55373a0c83d542f2f1f8d28303293) | [Defender CI](https://github.com/gorazana/defender/actions/workflows/ci.yml) |
| Tenancy | `be39f2eb60223d1c45058d230b252a83be1499e4` | [4658e91f](https://github.com/gorazana/tenancy/commit/4658e91f17bfbe0c62bf475d4fb63ea3e1bfcf77) | [Tenancy CI](https://github.com/gorazana/tenancy/actions/workflows/ci.yml) |
| Native | `59aa33ff4b0f21db7d0ad200366ce6d6cee728b3` | [a08251fb](https://github.com/gorazana/native/commit/a08251fbd932ca518d0401f5a0f298ab910670c2) | [Native CI](https://github.com/gorazana/native/actions/workflows/ci.yml) |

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

| Release record | Status at this checkpoint |
| --- | --- |
| Final hosted core Linux and Windows run on the release revision | Pending |
| Defender v0.3.0 | Main and tag point to `bd72d42f9be092522b717bb4ec2abd62d3bae629`. All three jobs passed, including Defender-only browser sign-in and the Defender/Tenancy feature suite on Windows. [Run](https://github.com/gorazana/defender/actions/runs/46488145833) · [Windows job](https://github.com/gorazana/defender/actions/runs/46488145833/job/142093142415) |
| Tenancy v0.3.0 | Main and tag point to `08026bdc59141edd479f294c0481b29d6993a8e3`. All three jobs passed, including the Windows feature suite with fakeauth. [Run](https://github.com/gorazana/tenancy/actions/runs/46488167026) · [Windows job](https://github.com/gorazana/tenancy/actions/runs/46488167026/job/142093219138) |
| Native v0.1.2 compatibility metadata and CI | Main and tag point to `74e4cf7577349f24947d4e8876b1f57fb74e2109`. Both Linux and Windows jobs [passed](https://github.com/gorazana/native/actions/runs/46488184331). Existing v0.1.1 remains at `401bcffa4f80a61dbda8f0c7c6c195379b325af7`. |
| Education profile using released companion tags | Passed with candidate core v0.6.0, two exact published packages and 27 landlord migrations. All Linux jobs passed in this run. Windows reported five test failures, so the tag job was skipped. [Profile job](https://github.com/gorazana/core/actions/runs/46491307931/job/142110190993) · [Windows job](https://github.com/gorazana/core/actions/runs/46491307931/job/142110194615) |
| Core v0.6.0 tag and matching verified main SHA | Pending |
