# Gorazana single-tool implementation plan

Publish the application creator, installer, standalone package generator and package testbench through `cmd/gorazana`. Preserve the existing `install` and `new-package` interfaces. Keep the Goravel skeleton and Go requirements at v1.18.0 while accepting stable v1.18.x applications for installation.

## Implementation

- [x] Check the target application's Goravel requirement before the installer changes files. Diagnose incompatible versions and replacements with the core and application versions.
- [x] Port `testbench init`, `add`, `test`, `serve` and `reset` from the standalone script. Default to `.testbench/app` and support local installation with `--core`.
- [x] Add `gorazana new <dir> [--core <checkout>] [--skip-frontend]`. Share application initialization with `testbench init` and use the Goravel v1.18.0 skeleton for both. The new application command runs migrations and prepares the frontend by default.
- [x] Link checkouts with Go replacements, filesystem symlinks and ordered bootstrap descriptors. Preserve existing registrations, aliases and comments. Recognize linked module roots in Go and frontend discovery, linting and brand asset loading.
- [x] Copy package feature tests and their fixtures into the application. Rewrite placeholder application imports and preserve source files and binary data.
- [x] Update the shared page template, its component tests, README variants and inventory golden fixture. Generate with the current PageHeader, DataTable and EmptyState APIs.
- [x] Document `new`, `install`, `new-package` and `testbench`. Generate package CI that checks out defender and tenancy, runs the core testbench against the generated package, then lints and builds the application.
- [x] Review the combined changes, including checkout relocation, duplicate module keys, descriptor aliases, private dependency credentials and linked frontend assets.

## Release checks

- [x] Create a fresh application with `new` and verify the application key, migrations, generated frontend assets and production build.
- [x] Exercise `new --core <checkout> --skip-frontend` and verify the local core replacement and backend setup.
- [x] Reset the default bench, generate inventory, initialize from local core and link defender, tenancy and inventory in dependency order.
- [x] Run inventory through native `testbench test`, then run application lint and the production frontend build.
- [x] Complete the full application frontend suite.
- [x] Complete core-wide Go tests and vet.
- [x] Verify the Goravel pin, module links and N25 inventory.
- [x] Start `testbench serve` and verify an HTTP response.
- [x] Prepare the reviewed changes and verification evidence for main publication.

The verification report records commands, dependency revisions, results. The delivery message records the main commit SHA after push and remote verification. [Single-tool verification](https://github.com/gorazana/records/blob/main/core/docs/development/single-tool-verification.md)
