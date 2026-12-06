# Module scaffold

The `make:module` generator writes a new tenant module from embedded templates,
registers it in `bootstrap/modules.go`, verifies its embedded schema-2 declaration
in a fresh child process and records its local provenance in `modules.lock.json`.

`go run . artisan make:module <name> --group <group>` is the only supported way
to create a module. It uses the templates in `templates/`, not Goravel's
upstream generators. It never replaces an existing module and has no force mode.

## Quick start

```bash
go run . artisan make:module inventory --group records
# Created inventory; run npm run types, then verify the generated module before adding features.

npm run types                                   # props, route helpers, frontend metadata
go test ./modules/records/inventory/...         # domain, use cases, two-tenant feature test
npm test -- inventory/resources/js              # page rendering and axe
go run . artisan tenant:migrate --all           # create inventory_items in every tenant
```

The generated module's own `README.md` explains how to enable, use and grow it.
The output is a starting point, not a finished backlog module.

## Command and flags

| Part | Required | Meaning |
| --- | --- | --- |
| `<name>` | Yes | The module key. Becomes the directory name, permission prefix and route prefix |
| `--group <group>` | Once any module lives in a group | Writes `modules/<group>/<name>`; without it the module goes to `modules/<name>` |

Extra positional arguments are refused with
`usage: make:module <name> [--group <group>]`.

### Name and group rules

- Module keys match `^[a-z][a-z0-9_]{1,31}$` (2–32 characters), as required
  by schema 2. Group names allow 1–32 characters with the same lowercase
  letters, digits and underscores, starting with a letter.
- Both use `module/manifest.CheckKey` / `CheckGroup`, the same rules as
  discovery. Repository roots, framework roots, core names, npm scopes and
  Go keywords are reserved. The `api` key and `platform` group remain allowed;
  `platform` cannot be a module key.
- The name may not repeat an existing module key or name an existing group
  directory. `modules/<name>` must not exist either.
- The group may not be an existing module key, and the group and name must
  differ.
- The composition import alias `<name>module` must be free. Existing explicit
  import aliases, implicit imports with that basename and package declarations
  cannot be overwritten.
- `--group` is optional only while every module is flat. Once any module lives
  in a group, omitting it fails with
  `--group is required: modules are organised in group directories`. This
  repository uses groups, so the flag is required here.

Existing modules and groups come from the explicit
`bootstrap.PublicationDirectories()` map supplied to `Generate`. The command
does not rediscover source directories. Keys use the manifest's 2–32 character
grammar; a group may have one character. The Node discovery export comes from
the same `manifest.NameRules()` definition.
The root `modules.lock.json` must already be valid, match the current Go module
path and contain neither an installed nor a retired record for the new key.
Generation preserves its source reference and existing records; it does not
rehash locally edited modules or change their original source paths.

### What it writes

The module lands in `modules/<group>/<name>`, with the Go import path
`<go.mod module>/modules/<group>/<name>` (the template field `Package`). All
generated identifiers and imports use the module path in the current `go.mod`.

The output is a neutral tenant Items example:

- `domain/` and `usecases/` with unit tests, including use-case authorization.
- The starter's single persistence pattern, as in the Directory module: an
  entity with `TableName()` in `database/entities`, a mapper in
  `database/mappers` and a repository on `facades.TenantDB(ctx)`.
- A complete, idempotent tenant migration in `database/migrations/tenant`.
- Provider, Gate and workspace wiring, `permissions.go` and an explicit
  `<name>:permissions` install command in `console/`.
- An embedded schema-2 `module.json` and a passive `module.New` descriptor.
  The declaration includes its actual destination import path, version `0.1.0`,
  Core range, versioned capabilities, scoped table ownership and standard pages.
  Placement remains in the local lock entry. Flat modules stay at
  `modules/<name>` and have an empty lock group.
- A controller, typed props, routes, a React page and Vitest/axe tests.
- An English and French catalogue in `resources/lang/{en,fr}.json` with
  `app_name`. The launcher, Licensing and Search use it, and
  `bootstrap/module_labels_test.go` requires it. Translate the French entry.
- A real two-tenant HTTP feature test in `tests/feature/`.
- Typed contributions through the owning application's registrar: scoped
  migrations, permission declarations, catalogues, commands and route callbacks.
  The existing migration signature, columns and primary key remain executable
  behavior; they are not inferred from manifest table names.

It adds no production rows, no implicit administrator grants and no
`facades.Orm()` access to tenant data. The sample page is read-only on purpose:
the permission-checked save use case and repository are tested but not exposed
as an unvalidated HTTP endpoint.

### What it changes outside the module

1. `bootstrap/modules.go`: one import (alias `<name>module`) and one
   `<name>module.Module()` entry in the slice `Modules` returns. The edit is
   AST-based and refuses an already registered import or a clashing alias.
   See "Composition edits" below.
2. `npm run modules:sync` then regenerates `tsconfig.json` paths, `tygo.yaml`
   and, when supported by the app's sync script, `bootstrap/package_paths.generated.go`.
   The descriptor and its exact declared `module.json` already exist at this point.
3. A fresh `go run . artisan module:describe <name> --json` child process compiles
   the updated application and reads the generated module's declared manifest.
   Standard output must contain exactly one strict schema-2 manifest in an array,
   with the requested key and actual destination package identity. Its decoded
   declaration must equal the staged declaration. Verification never replaces
   the staged bytes with a new JSON encoding. Diagnostic standard error is kept
   separate.
4. `modules.lock.json` gains one `origin: "local"` record containing the
   installed group and the verified declared version. Existing source,
   module and retired records retain their values.

The description command does not migrate or seed databases or start the HTTP
server. Generation requires the Go toolchain as well as the existing Node sync
command to succeed.

### Composition edits

`composition.go` holds the three edits the module commands make to
`bootstrap/modules.go`. Each parses the file, finds the exact lines through
the syntax tree and changes only those lines, so comments, blank lines and the
order of every other module stay as they were; the result is gofmt-formatted.

| Function | Used by | Effect |
| --- | --- | --- |
| `AddComposition(source, importPath, key)` | `make:module`, `module:add` | Imports `<key>module` and appends one `<key>module.Module()` line, preserving the existing activation order. The registry determines capability dependency order. |
| `RemoveComposition(source, importPath)` | `module:remove` | The inverse: deletes that import line and that descriptor line. |
| `MoveComposition(source, oldPath, newPath)` | `module:move` | Rewrites the import path and keeps the alias and the descriptor line in place. |

They refuse rather than rewrite a file they cannot edit line by line: a
descriptor sharing its line with another, an alias used elsewhere in the
file, a module imported or listed twice, or no explicit `Modules` slice.
Golden files in `testdata/composition` record the exact output for the real
composition file; refresh them with `UPDATE_GOLDEN=1` and review the diff.

## Safety

- **Symlinks**: the generator refuses a symlink at `modules`, `bootstrap`,
  `bootstrap/modules.go`, `tsconfig.json`, `tygo.yaml`, `modules.lock.json`,
  an existing `bootstrap/package_paths.generated.go`, or the group path.
  The embedded manifest and owned sync outputs must remain regular files before
  child compilation and after it returns.
- **Provenance**: missing, malformed, duplicate-key or invalid lock data is
  rejected before generating files. Installed and retired keys are reserved.
- **Lock**: it creates `modules/.starter-generator.lock` exclusively, so two
  runs cannot overlap. A second run fails with
  `generator lock unavailable (check for another running generator)`. Do not
  bypass the lock.
- **Staging**: files are rendered into a temporary `modules/.module-stage-*`
  directory and moved into place in one rename.
- **Rollback**: composition, sync, child compilation/export, manifest validation
  and manifest or lock validation failures restore `bootstrap/modules.go`,
  `tsconfig.json`, `tygo.yaml` and `modules.lock.json` from backups, preserving
  their original file permissions. The optional generated package-path map is
  restored when it existed and removed when it was absent before generation. The new module is removed, together with
  any group directory created for this run. Files are replaced by rename;
  cleanup errors are returned with the original failure.
- **Interruption**: if the process is killed, nothing is deleted
  automatically. Inspect the state and recover by hand. The lock file may be
  left behind; remove it only after you confirm no generator is running.
  Never delete an existing module to make room.

## Testing

```bash
go test ./console/moduletools/scaffold/...

# Also exercise the live make:module command, its manifest and the two-tenant HTTP test.
# Point this at a Gorazana app with Defender and Tenancy installed.
GORAZANA_SCAFFOLD_TEST_APP=/absolute/path/to/.testbench/app go test -count=1 ./console/moduletools/scaffold/...
```

The tests cover:

- Deterministic golden hashes of every rendered file
  (`testdata/inventory.golden.json`). Files are rendered in a group; a flat
  render differs only in the module import path.
- The descriptor embeds the strict schema-2 declaration. Its title, translation
  namespace and workspace launcher retain the generated identity, including the
  flat `custom` key.
- Generated plain-package sources compile against the actual Core graph; typed
  contributions remain scoped to their owning app. These focused tests do not
  supply missing providers or claim a complete composed-app boot.
- Both generated migration callbacks preserve their concrete columns, primary
  keys, signatures, error propagation and existing scoped idempotency.
- Safe names, existing directories, group placement, symlinks and the lock.
- Strict live output validation, local provenance and preservation of existing
  source records and file permissions. Unit tests inject a private description
  function and do not launch a child application.
- Rollback after sync, child and manifest failures, including removal of a
  newly created group only.
- AST duplicate protection in `bootstrap/modules.go`.
- Real CLI generation in a temporary copy of the configured app, followed by
  strict checks of the declared manifest and local lock record, `go build ./...`
  and the generated two-tenant feature suite. No production database, session
  or storage is used.

After a template change, refresh the golden data and review it together with
the template diff:

```bash
cd console/moduletools/scaffold && UPDATE_GOLDEN=1 go test -run TestRenderGolden .
```

Never regenerate golden data just to make an unexplained failure pass.

## Limitations

- It generates one fixed Items example; it does not take a schema or fields.
- Browser acceptance of the generated page is deferred and is not part of
  these tests.

<!-- starter-only -->
Phase 3 frontend and demo results are recorded in
`docs/starter/09-progress-and-decisions.md`.
<!-- /starter-only -->

## See also

- [Module recipe](../../../../docs/module-recipe.md): how to grow a generated module.
- [Console commands](../../README.md)
- [Module composition](../../../module/README.md)
- [README style](../../../../docs/readme-style.md)
