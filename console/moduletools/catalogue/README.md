# Module catalogue metadata

Package declarations use the actual [`module/manifest.Manifest`](../../../module/manifest/manifest.go)
and [`manifest.Decode`](../../../module/manifest/decode.go), with the schema in
[`module/manifest/schema/module.schema.json`](../../../module/manifest/schema/module.schema.json).
There is no catalogue-owned manifest, alias, schema-1 runtime reader or second
schema. Historical schema 1 belongs only to `gorazana upgrade-package`.

`DecodeDescriptions` reads exactly one non-null array of strict schema-2
manifests, rejects duplicate module keys, and returns no partial result on an
invalid item or reader failure. Required package identity, duplicate/case/unknown
fields, semantic interface versions and scalar environment defaults are checked
by the authoritative decoder. Reads preserve the source bytes; decoded
metadata is never used to rewrite a copied package's `package` identity.

## Declared and observed evidence

`module:describe --json` returns the declared manifests of installed non-Core
packages in registry order. An optional module key selects one entry. It reads
`Registry.Modules()` and `Module.Manifest()` from the application's explicit
registry; it does not manufacture permissions, migrations, settings, routes or
other observed registrations. Those facts need their separately defined
runtime/lock evidence.

The optional fresh-declaration stage still runs `go run . artisan module:describe
--json` in a child. That entry point boots the application before Artisan, with
the existing isolated synthetic storage environment. Failure output is
sanitized, cancellation remains distinguishable, and source is read with
`-mod=readonly`. Successful equality proves declaration parity only. It is not
proof of observed registrations, provider selection, migration execution or
retired-data completeness. Source-only checks and the database-doctor protocol
do not use that fresh application boot.

## Pure checks and source authority

`CheckManifests` takes `[]manifest.Manifest` and `ManifestCheckOptions`, whose
only external fact is the npm package-name list. It validates declarations,
unique module identity keys, table ownership/collisions, environment-name
collisions, npm alias collisions, declared mandatory capability availability
and capability conflicts. An absent optional capability is allowed. Interface
names belong to the contract owner, so a provider may implement another
namespace's capability. Package release versions never supply interface
versions, and neither `goravel.*` nor a bool binding list invents a provider.

Include the actual selected Core descriptor among the input manifests.
`ReadCoreManifest(sourceDirectory)` independently verifies the selected source's
`go.mod` and `providers/module.json` name `github.com/gorazana/core` and the
`core` descriptor key. Replacements obey the same source check. Metadata and
ancestor symlinks are refused. The host's root `go.mod`, `Lock.Origin`, a compiled
`StarterVersion` and the former core-binding file are not identity or version
authorities. External package installation separately validates its selected
Go module and effective source identity; local packages without their own
`go.mod` use the application's actual module path plus the actual destination
relative path, never the application root identity alone.

`ModuleCatalogueCommands()` and `Run(ctx, root, args, out)` retain their
read-only command interfaces. Source-only checks use the parsed target root,
including an explicit `--root`, without importing or executing bootstrap or
installed modules. The runtime's `PackageSources` maps describe copied or
explicitly linked resources; catalogue source checks do not consume those
maps or require a generated resource map before reading metadata.

The command's declared checks and `BuildIndex` locate Core with fixed
`go list -m -json -mod=readonly github.com/gorazana/core` arguments in the parsed
target root, which must have its own regular `go.mod`. Go selects the module
and any local or versioned replacement; `ReadCoreManifest` then independently
validates the effective source. An unavailable source is an explicit error,
never a resource-directory or guessed-cache fallback. Source-selection failures
in command diagnostics are located at `go.mod`.

Both the initial `go env GOFLAGS` query and module lookup disable workspace
selection, toolchain downloads and Git prompts (`GOWORK=off`,
`GOTOOLCHAIN=local`, `GIT_TERMINAL_PROMPT=0`). Effective persisted and process
flags must not contain `-modfile` or `-overlay`; the checked effective flags are
pinned for the lookup. The Go subprocesses share a 30-second deadline and honor
caller cancellation; `BuildIndex`, whose API has no context, uses that same
bound. Go failure output is omitted. These queries do not compile or execute
application or provider packages and do not modify application or selected
source metadata. They can use ordinary Go metadata downloads, network access
and external module caches under the existing Go environment; read-only module
files do not imply offline or cache-free operation. The standalone command
remains independent of bootstrap and installed-package execution.

### Shared static manifest checks

`module.CheckManifests` is the declaration authority for both catalogue checks
and `module.NewRegistry`. It validates manifests, duplicate keys, Core ranges,
capability ranges and conflicts, dependency cycles, and table ownership. The
selected Core manifest supplies its release version and capability interface
versions. Capability requirements are checked against declared
`manifest.APIVersion` values through `module.ParseRange` and `Range.AllowsAPI`;
the catalogue does not maintain a second range evaluator.

Tooling passes no runtime capability selection. When several modules provide
one capability, `core.capability.ambiguous` names every declaring module and
the exact `config/core.go` entry the application can choose. This code alone is
advice; every other diagnostic is a failure. Local catalogue provider hints
do not add packages or satisfy requirements. `Registry.Providers` performs the
runtime selection, binding checks and integration omission.

Table ownership follows the physical names in each installed manifest's
`storage.installation` and `storage.scoped`. A table declared by distinct
modules fails with `core.storage.duplicate_table`, kind `Invalid`, with `table`
and sorted `modules` fields. Host preflight keeps existing names and applies
no table prefix rule. ADR-22 R29.2 assigns the `<key>_` prefix to package rule
P-3 and its package baseline; retained data remains covered by
`core.storage.retained_conflict`. Host checks also retain repeated storage
declarations within one module, environment-name collisions and npm-scope
collisions.

Schema-2 package selection, catalogue indexing, first-install placement and
retirement capture use these declarations. Observed names and migrations come
from the running registry through `ObserveLive` and `Lock.Capture`; a static
check does not fabricate observed facts. The lock, transaction and rollback
contracts below describe those operations.

## Installed source lock

The product root's committed `modules.lock.json` follows
`schema/lock.schema.json`. `Lock`, `LockSource`, `LockedModule` and
`RetiredModule` are its Go contract; `DecodeLock` and `Lock.Validate` enforce
strict JSON shape and provenance values without booting the application or
contacting Git. The lock records provenance. Module activation remains explicit
in `bootstrap/modules.go`.

`source.url` identifies the starter repository and `source.ref` records the
actual source revision. An untagged snapshot uses its pushed immutable commit;
release tags are recorded only when they exist. `modulePath` is the product's
current Go module path. Initial records use the reviewed manifest versions,
with `origin: "base"` for the approved eight base modules and
`origin: "catalogue"` for the other installed source modules. Their `from`
paths still begin with `modules/` until the catalogue move. Generic lock
validation does not decide the base set.

`group` is installed placement; omission or the empty string represents a flat
`modules/<key>` directory. `from` is a path within the original source revision,
ending in the module key. Its source group can differ from the installed group,
so moving a module does not rewrite its provenance. `make:module` adds local
records; a local record requires only `origin: "local"`. Versions, source paths,
installation dates and file baselines are optional for local modules. Dates
are actual calendar days in `YYYY-MM-DD` form; historical installation dates
are not invented when establishing the initial lock.

`HashFiles(moduleRoot, relativePaths)` hashes only an explicit source inventory,
such as the Git-tracked paths from the chosen revision. Callers must pass paths
relative to that module root. It does not discover ignored or untracked working
files. Paths use forward slashes and cannot escape the module root; symlink
roots, ancestors, file parents and source files are refused, as are nonregular
files. Files ending in `.generated.ts` are excluded. Hashes use
`sha256:<64 lowercase hexadecimal digits>`.

Recorded hashes are a source baseline, not a requirement that copied code
remain unchanged. Products own and edit that code. Adding a local module must
preserve existing hashes; it must not silently accept existing edits as a new
baseline. An omitted `files` member means no baseline was recorded. An explicit
`files: {}` means a known empty baseline and survives decode/encode.
`starter:init` updates the product module path and the known import rewrites,
while retaining the original source URL, ref and unrelated file baselines.

`retired` records retained table names and migration signatures, each
separated into `landlord` and `tenant` because the two migration histories
are separate tables. Tenant tables keep their registration order (parents
before children). Reading or validating it does not remove modules, create
tables or purge data. Installed and retired key sets must be disjoint, a
table is retained by one module in one realm, and table names are plain SQL
identifiers. A base module key is rejected in `retired` and `purged`: base
modules are never removed, retired or purged. Empty `modules` and `retired`
maps are JSON objects; null collections are rejected.

A retired entry written by `module:remove` also has `names`: every registry
name the module had registered, whatever its namespace (permissions,
settings keys, notification and job types, scheduled tasks, file policies,
features, sequences, audit types, catalogue namespaces, search kinds, help
keys and grandfathered names), sorted (owner decision P4, from
`core/module.Registry.RegisteredNames`). `bootstrap/retired.go` compiles
them into `module.RetiredModule.Names`, so `module:purge` can find rows
stored under names outside `<key>.` after the code is gone. Older entries
without `names` stay valid.

`purged` is optional. It lists, per module key, the tenant tables
`module:purge` removed and the date; purging a key again adds to its list.
While a key or table is recorded there, `make:module` refuses it and the
inventory reports `inventory.lock.purged` for an installed module that
declares the table, because the application refuses to boot in that
state. Remove the entry and regenerate `bootstrap/retired.go` to reuse it. Backups taken before the purge still
list those tables; restore accepts such an archive and skips them. A table
is retired or purged, never both.

`bootstrap/retired.go` is the compiled copy of both entries: it registers the
records with `core/module.RetiredTables` at boot, so a built binary needs no
source tree to know them. `RenderRetired(lock)` returns the exact file and
`CheckRetiredSource(root, lock)` compares it without executing it. The file
can be written by hand, but it must equal the rendering.

The provenance step preserves the existing immediate-write interaction of
`make:module`. `module:add`, `module:remove` and `module:move` print a plan
and change nothing unless `--apply` is given (see below).

## Adding, removing and moving modules

```sh
go run . artisan module:remove numbering                         # plan only
go run . artisan module:remove numbering --apply                 # asks: keep or delete the data
go run . artisan module:remove numbering --apply --keep-data     # scripts must choose
go run . artisan module:remove numbering --apply --purge-data --actor 1
go run . artisan module:remove calendar --cascade --apply --keep-data
go run . artisan module:move numbering --group finance --apply
go run . artisan module:add numbering --apply --migrate            # from the catalogue
go run . artisan module:add numbering reports --apply              # several, with what they require
go run . artisan module:add numbering --from https://example.test/starter.git#v1.2.0 --apply
go run . artisan module:add --profile education --accept-profile --apply
go run . artisan module:add --from ../other-checkout/modules/records/numbering --apply --migrate
```

**The catalogue.** Catalogue modules live in `catalogue/<default
group>/<key>` (a nested Go module, `catalogue/go.mod`, so the root `go
build`, `go vet` and `go test` skip them), indexed by `catalogue/catalogue.json`
(key, group, path, area, version, title, summary, requires, enhances;
regenerate it with `go run ./tools/modules catalogue:index`, which
`scripts/catalogue-check.sh` checks). `module:add <key>...` without `--from`
reads this repository's `catalogue/`. A product has none (`catalogue/` is
starter-only): it fetches the starter release that `modules.lock.json`'s
`source` records (`url`, `ref`), or the one `--from <git url>#<ref>` names,
into `storage/framework/catalogue/<ref>/` with a shallow, partial
(`blob:none`) sparse Git fetch: the index and the profiles first, then only
the folders of the requested modules and their `requires` closure. Git
downloads no other file. `--from <starter checkout>` reads that checkout's
`catalogue/`. The copy rewrites `starter/catalogue/<group>/<key>` imports to
`<module path>/modules/<group>/<key>` and `starter/...` to the product's
module path, and the lock records `origin: catalogue`, `from:
catalogue/<group>/<key>`. `module:add --profile <name>` reads the profile
and the offered modules from the same source.

`sh scripts/catalogue-check.sh` is the catalogue's CI job: the index check,
then `go build`, `go vet` and the unit tests of `catalogue/` against this
checkout's core (tests that boot the application need the module wired);
`sh scripts/catalogue-check.sh full` also installs every catalogue module
into a disposable worktree with `module:add --verify=full` and runs their
own tests there. `sh scripts/module-matrix.sh <key>...` proves add and
remove round trips one module at a time.

These are ordinary Artisan commands (`core/console/module_ops.go`); the
logic is in `core/console/moduletools/moduleops`. Applying takes the generator lock
shared with `make:module` and `module:purge`, refuses symlinks, stages module
folders under `modules/.module-stage-*` and moves them with one rename, then
runs `npm run types` and the verification: `go build ./...`, `go vet` of
`bootstrap` and the changed module, `go test` of `tests/architecture`,
`bootstrap` and `core/module`, `npm run lint` and `npm run build` (which
includes the TypeScript check). `--verify=quick` runs build, vet and
`npm run typecheck` only, for local repetition. Any failure restores
`bootstrap/modules.go`, `bootstrap/retired.go`, `tsconfig.json`, `tygo.yaml`,
`.env.example`, `modules.lock.json`, the loadtest import list and every
folder. `--json` prints the plan or result as one document. None of them is
available in production. The lock is read again under the generator lock;
if another module command changed it since the plan, nothing is changed.

**Interruptions.** Ctrl-C (SIGINT) or SIGTERM cancels the running tool
(each runs in its own process group) and the change is rolled back before
the process exits, with a non-zero status. A command that is killed or
crashes leaves its stage folder with a journal (`journal.json`: the owned
files as they were and every folder change so far, written before each
change). `module:doctor` reports it (`doctor.interrupted_change`); the next
`module:add`, `module:remove` or `module:move --apply` rolls it back first,
and `go run ./tools/modules module:recover` (or `go run . artisan
module:recover`) does so on its own, also when the tree does not build.
Recovery takes the generator lock first. The lock records its holder's
host, boot and process start time; a lock is taken over only when that
holder ran on this host and boot and is provably gone, so a command running
in another container or on another host sharing the tree is never rolled
back. Recovery also refuses when an owned file holds content that is neither
its state before the interrupted command nor something that command wrote
(someone edited it since); after checking, `module:recover --force` restores
anyway, and with no journal it clears a stale lock. `make:module` and
`module:purge` refuse while a journal is pending. The stage folders and the
generator lock are gitignored. Data that a `--purge-data` run had already
purged stays deleted, and a purge that was running is named as possibly
partly done; recovery says so.

**`module:remove <key>`**

1. Refuses Access, Tenancy and the other six base modules: base modules are
   always installed (owner decision P2).
2. Lists the installed modules that require it (manifest `requires` or the
   live provider dependencies) and refuses unless `--cascade`, which removes
   them too, dependents first. Glue modules whose partner goes are removed
   with it. Modules that only enhance it are listed as "will degrade" with
   the bindings they lose.
3. Refuses while a file outside the modules (tests, scripts, config, core
   code) names one of them by folder path, Go import path or `@<key>` alias,
   and lists each line. Prose (`*.md`, `docs/`), test data and the files the
   command rewrites are not checked.
4. Always needs a data choice (owner decision 5). On a terminal it asks
   "Keep or delete the data of …?"; with `--no-interaction`, or without a
   terminal, it refuses unless `--keep-data` or `--purge-data` is given.
5. Data, while the module is still compiled. `--keep-data` records in the
   lock's `retired` entry the module's exact tables and migration signatures
   per realm and every registry name it registered (`names`, whatever the
   namespace), from the running registry. Nothing is dropped; permission
   rows stay. `--purge-data` records the same `retired` entry: the data is
   purged only after the removal (step 8), because only a module that is
   no longer installed is purged (ADR-23 R61.7.2). The typed confirmation
   `purge <key>` is taken by module:remove itself (asked on a terminal, or
   `--confirm`) before anything changes, and covers every module removed.
6. Code: the folder, its two lines in `bootstrap/modules.go`, an emptied
   group folder, its input names in `.env.example` (a paragraph holding only
   them and comments goes whole; a warning names any still set in `.env`)
   and its lock `modules` entry. `bootstrap/retired.go` is regenerated.
7. `npm run types`, then the verification; the code phase rolls back on
   failure.
8. With `--purge-data`, once the removal is complete: `module:purge <key>
   --apply --purge-files` for each removed module, in a child that compiles
   the new tree, with the terminal's output and `--no-snapshot`, `--actor`
   and `--accept-uninspected-stores` passed through, so its backup and
   refusals apply unchanged. Each runs with `--no-interaction` and its own
   `--confirm "purge <module>"`, and never reads the terminal. It purges
   the retired record and records the tenant tables under `purged`, so
   backups taken before the purge stay restorable. A purge that does not
   complete leaves the removal done (the data is kept as a retired record,
   possibly partly deleted) and the error names the exact `module:purge`
   commands that finish it; a purge cannot be rolled back.

Adding the key again adopts the retained tables.

**`module:move <key> --group <group>`** copies the folder to
`modules/<group>/<key>`, rewriting the module's own import paths and
folder paths (Go imports through the syntax tree, then gofmt), replaces the
original in one rename, rewrites its import in `bootstrap/modules.go`
(its place in the list stays), removes an emptied group folder and records
the group in the lock. Recorded file baselines follow the rewrite: a file
that matched its baseline still does, an edited file stays edited. No data
changes: tables, migration signatures, permissions, routes and `@<key>` do
not include the group. It refuses while files outside the module name its
folder.

**`module:add --profile <name> [--variant <name>] --from <starter checkout>`**
applies a profile to an existing product. It shows the profile's
suggestions the product lacks, Required and Recommended ticked and Optional
unticked, lists what is already installed and what is not in the catalogue
yet, and adds only the list the developer confirms (a checklist, then a
confirmation, on a terminal). With `--no-interaction` and `--apply` it
refuses unless `--accept-profile` accepts the ticked list as shown. The
additions then run exactly as below, in their default groups.

**`module:add [key] --from <folder>`** adds a module folder from this tree
or another local checkout (the release catalogue source arrives with the
catalogue move, Phase 6):

1. Reads its `module.json` and resolves its `requires` closure from the same
   source checkout (`modules/` and `catalogue/`); a requirement neither
   installed nor offered refuses. Missing requirements are added in their
   default group and listed with the reason. `enhances` partners are
   suggested, and added with `--with-enhancements`. `conflicts` refuse.
2. Runs the section 6 manifest checks on the installed selection plus the
   additions, and refuses on any problem before writing a file.
3. Copies the Git-tracked files (all files outside Git), rewriting Go
   imports of the source module path and folder (`<source>/modules/<g>/<k>`
   and the source's other root packages) to this product's, then gofmt.
   A copied module that imports another module refuses.
4. Adds `<key>module.Module()` at the end of the list, after every installed
   module and in the order requested; requirements must already be activated
   (`scaffold.AddComposition`). It appends its missing input names to
   `.env.example` (documented defaults commented out, required ones empty,
   secret defaults never written) and records provenance in the lock:
   `origin: "catalogue"` with `from` for a source in this tree, otherwise
   `origin: "local"`, with version, group, date and the installed files'
   hashes. A `retired` record of the key is narrowed to what this version no
   longer registers: its tables and migrations the manifest does not list,
   and recorded names outside `<key>.` it does not declare. That remainder
   stays as a **leftover** record (`"leftover": true`, the only retired record
   allowed beside an installed key), so stores holding those tables stay
   valid; `module:purge <key> --leftover` deletes exactly them and rows under
   those exact names, never the installed module's own data or permissions.
   Purging or removing the module later includes them. Names under `<key>.`
   that the re-added version no longer registers are not kept (the manifest
   does not list every registered name); their rows stay until the module is
   purged as a whole. The `purged` record
   keeps the tables this version does not register again.
   `bootstrap/retired.go` is regenerated.
5. `npm run types`, the file checks of the copied source (imports,
   catalogues, icons, vocabulary) and the verification; any failure rolls
   everything back.
6. `--migrate` then runs `migrate`, `migrate:scoped` and the module's
   `*DatabaseSeeder`; otherwise it prints them.

Retained tables are adopted by the module's own idempotent migrations. A
store that holds a **data-only copy** of a table (it received the rows by a
transfer or restore after the removal) gets the real table instead
(owner decision P3): `tenant:migrate` sets the copy aside as
`<table>__retained`, runs the module's migration for it even when the store
already records its signature, moves the rows in, parents first and in one
transaction, and drops the copy. Rows that do not fit (a column the real
table lacks, a value its types or constraints refuse) stop it with a clear
message; they stay in `<table>__retained`, and the next `tenant:migrate`
resumes once they are corrected. On PostgreSQL a column whose copy type
differs from the real one (a copy inferred from an archive holds text where
the module has bigint, jsonb or uuid) is cast to the real type without its
length or precision, so the insert itself still refuses a value that is too
long or out of range instead of truncating it. In the same transaction every
converted value is read back: text must stay the same text ('007' is not 7,
a time without its zone is not reinterpreted), JSON objects keep every key,
other values convert back unchanged. Otherwise the rows do not fit. The copy keeps its record
until the rows have moved. If the module is removed again before that, the
next `tenant:migrate` (or a purge) gives the aside copy its name back as a
data-only copy of the retired table; until then the store's checks name the
aside copy and say to run `tenant:migrate`.

`scripts/module-matrix.sh [leaf...]` runs the remove/check/add round trip
for leaf modules in disposable worktrees (release CI, not the working
loop).

## Status, diff and update

```sh
go run . artisan module:status                                  # versions, local changes, retired and purged data
go run . artisan module:status --to v2027.03.0                  # also: is an update available in that release?
go run . artisan module:diff numbering                          # what this product changed in numbering
go run . artisan module:diff numbering --upstream --to v2027.03.0   # what the update would bring
go run . artisan module:update numbering --to v2027.03.0        # plan: the per-file merge and any conflict
go run . artisan module:update numbering --to v2027.03.0 --apply --migrate
go run . artisan module:update numbering --from ../starter --apply   # a starter checkout as the new version
go run . artisan module:docs --apply                            # rebuild docs/modules.md
```

The lock records file hashes, not file contents. The installed **baseline**
is re-created by rendering the module's source again exactly as `module:add`
installed it (Git-tracked files, the same import and path rewrites at the
module's current place) and is accepted only when every file hash equals the
lock's. The sources tried, in order: `--base <source>` when given, else the
module's own recorded `source` (a fetched release, or a clean local starter
checkout whose `catalogue/` folder `module:add`/`module:update --from` used,
recorded at its HEAD commit; a plain module folder records no source),
the product's starter release (`source` at the top of the lock) and this
repository's `catalogue/`. When none gives the recorded bytes the command
stops and asks for `--base`; a source that does not reproduce the baseline is
never used.

`module:status` lists each installed module's version, origin and recorded
source, its modified, missing and added files against that baseline, any
update stopped on conflicts, then retired and purged modules and whether
`docs/modules.md` is current. It compares with an available version only
when told where to look: `--from <checkout|git url#ref>`, `--to <ref>` (of
the lock's release URL), `--fetch` (the lock's release at its ref), or this
repository's `catalogue/`, module by module: a module the source does not
offer, or one without recorded hashes, is `unknown` with the reason; a
module whose installed version is newer than the source's (for example after
an update to a later release, compared with `--fetch`, which reads the
product's starter release) is `ahead`. Base modules are listed but never
updated here.

`module:diff <key>` prints a unified diff (`git diff --no-index`, paths
relative to the module) of the local tree against the baseline;
`--upstream` diffs the baseline against the available version instead, and
`--stat` summarises.

`module:update <key>...` merges three trees file by file: baseline, local
tree and upstream, both rendered at the module's place. It never downgrades:
an upstream version older than the installed one is refused before anything
changes, so after updating a module to a later release name that release
(`--to <ref>`) or a newer one; without `--from`/`--to` the source is the
product's starter release recorded at the top of `modules.lock.json`.

| Baseline / local / upstream | Result |
| --- | --- |
| only upstream changed (or added, or deleted) the file | upstream version |
| only the product changed or added it | the local file stays |
| both made the same change | unchanged |
| both changed a text file in different lines | merged (`git merge-file`) |
| both changed the same lines; changed on one side, deleted on the other; a binary file changed on both; upstream turns a folder into a file while local files stay in it | conflict |

The checks, the retired leftovers and `.env.example` follow the merged
`module.json` that stays in place, so what the product declared itself is
kept. A conflict in `module.json` is always refused (markers cannot be used
there).

**Conflicts are refused by default**: nothing is written and the plan lists
the files; reconcile them (`module:diff` both ways helps) and run the update
again. Only `--conflicts=markers --apply` writes the update with conflict
markers (`<<<<<<< local`, `||||||| baseline <version>`, `>>>>>>> upstream
<version>`; a file that cannot take markers keeps the local side and gets
`<file>.upstream` beside it). The lock then records the new baseline, a
pending record (part of the journal: a rollback removes it) is kept in
`storage/framework/module-update/<key>.json` for every module of the run,
those merged cleanly included, and verification waits: resolve the files,
delete any `.upstream` file, and run `module:update <key> --continue
--apply`. It refuses while a marker or sidecar remains or when the lock does
not hold the version the record names, then regenerates types, runs the
source checks and verifies every module of that run together. Another update
of a pending module is refused.

Like `module:add`, an applied update takes the generator lock, refuses a
lock or module folder changed since the plan, journals every change (the old
folder is swapped out in one rename), runs `npm run types`, the source file
checks and the verification, and rolls everything back on failure or
interruption (`module:recover`). An edit saved into an updated module folder
while it is verified is copied to `storage/framework/module-rollback/` before
a rollback swaps the folder back, and the error names the copy. It adds new inputs to `.env.example`,
records the new version, file hashes, source and date (`installedAt` is the
date of the current baseline), regenerates `bootstrap/retired.go` and
`docs/modules.md`, and prints (or with `--migrate` runs) `migrate`,
`migrate:scoped` and the module's database seeder. New migrations are
additive. Tables, migrations and names the new version no longer registers
are kept as a `leftover` retired record, as for `module:add` of such a
version; `module:purge <key>` deletes them later. The new manifest goes
through the section 6 checks with the product's other modules: a new
requirement must already be installed and activated before the module
(`module:add` it first), and the starter version range must cover the
product. Base modules are refused: they are updated with the starter.

## Generated `docs/modules.md`

`docs/modules.md` lists the installed modules (title, version, origin,
folder, source, installation date), retained and purged data, and each
installed module's declared licence and notice files (`licences` in
`module.json`) with links. It is generated from `modules.lock.json` and the
manifests (`ModulesDoc`), in sorted order, so the same inputs give the same
bytes; it leaves out what `starter:init` rewrites (module path, hashes, the
product's own source record). `module:add`, `module:remove`, `module:move`,
`module:update`, the `starter:init` module step and `module:purge` rebuild
it; `make:module` refreshes it when it exists. `module:docs` says whether it
is current, `--apply` rewrites it and `--check` fails when it is stale; an
architecture test runs that check.

## Base module hashes in the starter

In the starter repository a base module's lock hashes are its current
source: Git-tracked and untracked (not ignored) files, without `*.generated.ts`
files, with line endings counted as LF. tygo's
`resources/js/types/generated.ts` is part of the source and hashed, so run
`npm run types` first. `go run ./tools/modules lock:base` (refused in a
product) records them and the
architecture test `TestBaseModuleHashesAreCurrentInTheStarter` checks them
(it skips in a product, which has no `catalogue/`). Run it after changing a
base module. A product keeps the hashes of the starter code it was created
from (`starter:init` advances only its own known rewrites), so
`module:status` shows what the product changed in a base module before it
takes a newer starter.

## Read-only commands

From a building checkout:

```sh
go run . artisan module:list --installed
go run . artisan module:list --available --group records --json
go run . artisan module:show tasks --json
go run . artisan module:check --all --stage=1 --json
go run . artisan module:check --all --stage=2 --json
go run . artisan module:doctor --json
```

These four commands are selected before ordinary application boot. The Go
compiler still needs to build the root program. When an installed module has
broken Go code, use the standalone entry point, which imports only core:

```sh
go run ./tools/modules module:check --all --stage=1 --json
go run ./tools/modules module:show tasks
```

All four accept `--root <directory>`, `--json`, `--no-interaction`,
`--no-ansi` and `--help`. Help does not read the source tree. JSON output is
one plain document; a nonzero exit status means a reported check failed or
required evidence was unavailable. Writing the output can itself fail.

`ReadInventory` reads manifests, the lock and explicit activation calls in
`bootstrap/modules.go`, without executing module code. It refuses symlinked
source paths, keeps partial evidence and gives deterministic diagnostics for
discovery, activation, manifest and lock disagreements. Installed groups come
from actual placement, not a manifest's recommended group. Examples are not
activated or treated as available catalogue modules.

`module:list` shows installed and locally available versions separately. An
absent catalogue is an empty available set, not a list invented from design
documents. A recorded file hash mismatch produces `modified`; omitted hashes
mean no baseline was recorded. Retired entries appear in an unfiltered list.
The `--installed`, `--available` and `--group` filters change only the view.
`--profile <name>` (with optional `--variant <name>`) reads
`catalogue/profiles/<name>.json` and lists the modules that profile
suggests, in its order: key, mark (`required`, `recommended`, `optional`)
for the variant, area, group, state and the one-line reason. A suggestion
that no installed or local catalogue source offers yet has state
`unavailable`. The filters still apply. A profile installs nothing; its
labels and content packs are recorded by `starter:init` in the lock's
`profile` entry. Profile files are the only place industry words live; a
product created by `starter:init` does not carry them.

`module:show` prints the complete manifest, transitive required modules in
dependency order and installed dependents. Optional enhancements remain in
the manifest and never become mandatory dependencies. Missing dependencies
and hard cycles are reported instead of being silently omitted.

### File checks and live evidence

Stage 1 validates the installed selection, or that selection plus a named
local catalogue candidate. It reads the target source's compatibility version,
exact core binding declarations and npm package names. It checks names,
ownership, collisions, required dependency closure, conflicts, supported
version ranges, declared role SVGs and licence files, Go import boundaries,
and English/French catalogue keys, placeholders and `app_name`.

Required input names are checked against `.env` and process inputs, with the
process taking precedence. Values are never included in diagnostics. File
parsing does not load those inputs into the running process. The separate
`node scripts/glyphs.mjs --check` gate verifies generated glyph output and
glyph references; existence of a role SVG alone does not replace that gate.

Stage 2 compiles the target source in a fresh child and compares its actual
`module:describe --json` registrations with every installed manifest. The child
uses an owned temporary directory, synthetic SQLite settings, memory cache,
file sessions and private logging/storage paths. It does not run migrations or
seeders. `-mod=readonly` prevents Go dependency file updates; ordinary external
build caches can still be populated. Temporary metadata storage is removed
after the child exits. This checks composition, not operational credentials or
external service readiness. Raw failed-child output is withheld because
initialization errors can contain deployment values.

Both child stages bound inherited-pipe waits. Unix cancellation stops the
owned process group, including the executable launched by `go run`; this is
covered by synthetic descendant-process tests. Windows uses bounded tree
termination while the wrapper is alive, with a documented limitation after
that wrapper exits. Other platforms provide direct-process cancellation and
a bounded pipe wait. Windows/other-platform behavior was not executed in the
current Linux verification environment. Invalid child JSON is reported without
quoting its fields or values; the direct `DecodeDescriptions` API keeps detailed
validation errors for callers inspecting source metadata.

Live states are `passed`, `failed`, `unavailable`, `partial` or
`not_requested`. A candidate that has not been activated can pass an explicit
Stage 1 check. Its Stage 2 result remains `partial` with a nonzero exit status,
even when all installed modules match, because the candidate has not run.
No candidate is installed or activated by checking it. Exact named-route,
static/signed endpoint and configuration-write ownership also rely on live
runtime guards; saved metadata is not proof that those guards ran.

The architecture suite runs a cheap, file-based manifest subset. It deliberately
does not test deployment input availability. Separate bootstrap tests compare
the core binding file to configured providers and installed manifests to live
registrations. The version `1.0.0` is the in-tree compatibility candidate; it
does not assert an existing release tag.

### `module:purge`

```sh
go run . artisan module:purge observability                  # dry run: counts only
go run . artisan module:purge observability --apply --actor 1
go run . artisan module:purge observability --apply --no-snapshot --confirm "purge observability"
APP_ENV=production ./main artisan module:purge observability --apply --production --actor 1 --confirm "purge observability"
```

`module:purge <key>` is the only command that deletes a module's data. It
works for a removed module (its retired record), and with `--leftover` for
what an earlier version of an installed module left (its leftover retired
record). An installed module is refused before anything is counted, dry
run included (ADR-23 R61.7.2): its tables would be recreated by the next
`migrate:scoped` while its code runs on them. Remove it first with
`gorazana remove <key>` (its data is kept), then run `module:purge <key>`. Unlike the read-only commands
it needs the booted application and a reachable database. The logic is in
`core/console/moduletools/purge`; the Artisan command only resolves its ports.

Without `--apply` it prints the plan and changes nothing: each central
table with its row count, the migration records, permissions and grants,
what other modules keep about the module, then every organisation with its
rows per table, and every organisation store.

With `--apply`, nothing is deleted until every check has passed:

- With `APP_ENV=production` (owner decision P1) `--apply` also needs
  `--production`, the typed confirmation and a snapshot: `--no-snapshot` is
  refused there, as is a purge without the Backup module (so a removed
  Backup module cannot be purged there). The command is on the production allowlist by its exact
  name; its dry run needs no flag and only reads. Outside production
  `--production` changes nothing.
- A snapshot comes first. When Backup is installed, `--actor <id>` names
  the platform operator each organisation's backup is taken for; a failed
  backup stops the purge. Without Backup, or to skip it, `--no-snapshot`
  must be given explicitly. Organisation backups do not contain the central
  database.
- Snapshot first means no organisation is purged without its backup from
  the same run. If an organisation or a store could not be counted,
  `--apply` refuses. An organisation that was blocked while counting is not
  purged in that run even if it is free when the purge reaches it; the run
  ends incomplete and the next run counts and backs it up. `--no-snapshot`
  lifts both rules.
- An archived organisation that holds data of the module is backed up like
  any other (owner decision P6): the snapshot reads it under its exclusive
  operation lock and leaves it archived.
- The operator types `purge <key>`. Scripts pass `--confirm "purge <key>"`;
  with `--no-interaction` and no `--confirm` the command refuses.
- Access, Tenancy and the other six base modules are refused,
  unconditionally (owner decision P2): base modules are always installed
  and are never removed, retired or purged.

The work then runs in this order:

1. Each organisation, archived ones included, under its exclusive
   operation lock: its permissions and grants for the module, the other
   modules' purge handlers, then its rows in the module's tables, children
   first. In a shared store only that organisation's rows are deleted.
2. Each organisation store: when none of the module's tables holds a row
   of any organisation, they are dropped together with their
   `tenant_migrations` rows. A shared table that still holds another
   organisation's rows is kept.
3. The central database: the other modules' central rows, the landlord
   permissions and grants, then the module's tables, children first, and
   their `migrations` rows.
4. For a removed module, its retired record is deleted from
   `modules.lock.json`, its organisation tables are recorded under `purged`,
   and `bootstrap/retired.go` is regenerated. This happens only when
   everything above is complete and no stored file of the module remains.

**Backups stay restorable.** A backup taken before the purge, including
the purge's own snapshot, still lists the module's tables. While the
retired record exists, restore carries them. Once they are recorded as
purged and the product is rebuilt, restore accepts the archive, restores
every registered table and skips the purged tables: their rows do not come
back. An archive that lists a table which is neither registered, retired
nor purged is still refused. To bring purged rows back, move the tables
from `purged` to `retired` again, regenerate `bootstrap/retired.go`,
rebuild and restore.

**Stored files.** Without `--purge-files` the module's stored files are
kept, and a removed module's retired record is kept with them: without the
record they could never be purged. The command says how many remain. Run
it again with `--purge-files` to delete them and remove the record.

**Stores.** The organisation phase covers the shared store, every
organisation's current store, every database the platform created and
recorded, and every other configured connection profile that holds one of
the module's tables, even when no organisation uses it now. Only static
profiles that can be tenant stores are looked at: those on the shared
store's engine (the landlord's default profile too, when it is not the
shared store), and for SQLite only when the file exists, so a dry run
never creates a database. If such
a store cannot be opened it may still hold the module's tables: the purge
names it, ends incomplete and keeps the retired record. Make it reachable,
remove the profile, or name it in `--accept-uninspected-stores=<a>,<b>`
when you know it holds nothing. The flag covers only the stores it names,
and only stores whose connection could not be opened: a store that opens
and then fails is a failed store and always blocks completion.

Rows other modules keep under the module's names are deleted by their
owners' purge handlers: setting values (Settings), notification preferences
(Notifications), job schedules and pending executions (Jobs), licensing
rows (Licensing), stored files (Files, with `--purge-files`), help progress
(Help), recent and saved searches (Search), sequence changes, counters and
issued references (Numbering), translations (Localisation) and launcher pins
and visits (core workspace). A handler whose own tables are gone (its module
was purged and is still installed) counts nothing. Audit events, the setting
change history, sent notices and finished job executions are kept. Stored files of the module's file policies are kept
unless `--purge-files` is given.

A purge can stop early: an organisation with an unfinished database move
or restore is skipped, another module's cleanup can fail, a file can be
under legal hold. The command then says what is left, exits with an error,
does not touch the central database or the retired record, and leaves what
it deleted deleted. Every step is idempotent, so the same command is run
again once the cause is resolved.

After purging an installed module its tables are gone while its code still
registers them: snapshots, restores and transfers of the affected stores
refuse until the module is removed or `migrate` and `migrate:scoped`
recreate the empty tables.

A deployed binary has no source tree. It purges the data and then says
which retired record to remove from the product source. Until that record
is removed, `module:doctor` reports it as `doctor.retired_empty`.

Names: rows that other modules keep about the module are matched by every
name under `<key>.` and by each exact name the module registered, whatever
its namespace (owner decision P4). An installed module supplies them from the
live registry (`RegisteredNames`); a removed one from the `names` that
`module:remove` recorded in its retired entry, so a grandfathered name such
as `notify.<something>` is counted in the dry run and removed by `--apply`.
Permissions and grants are matched by their owning module column. A retired
entry written before names were recorded has none: rows under its names
outside `<key>.` are then not matched.

Limits: the two ends of an unfinished database move are not touched: finish
the move first.

### Vocabulary coverage

`CheckVocabulary` examines English/French catalogue **values**, not identifiers,
for the configured product/organisation names, developer words such as tenant
and locataire, and the explicit school/student/guest/patient examples and their
listed French forms. It uses Unicode word boundaries and ignores placeholders.
Source defaults and supplied environment labels are inputs; database settings,
custom translation overrides, other languages and direct component/Go literals
are outside this lexical check. Its output states that coverage. Passing it is
not proof of semantic neutrality across every user surface.

Ordinary-user copy, including staff administration, uses the shared
`{productName}`, `{tenantLabel}` and `{tenantLabelPlural}` parameters. Go resolves
them from the current request; React resolves them from the current page.
Explicit caller parameters take precedence. Existing record placeholders such
as `{name}` and `{tenant}` keep their original meanings. Raw catalogues stay
unformatted and can be reused across requests.

`vocabulary-policy.json` contains reviewed exceptions only for an exact module,
language, message key, rule and current UTF-8 text hash, with a reason. It is
embedded in this package, so the same reviewed policy applies in Core's own
checks and in every generated application, which has no Core checkout. Changing
or removing that text invalidates its exception. Genuine Directory entities,
common-word uses and executable developer command names may retain their
meaning; no blanket module exception hides violations. Industry modules are
exempt only from the industry-word rule, not the product-label or developer-word
rules. UI review and browser tests remain required for the displayed result.

### Retired-table doctor

`module:doctor` compares discovery, explicit activation, manifests and lock
records. It also reports `doctor.retired_registry` when `bootstrap/retired.go`
differs from the lock's `retired` entry. It reports recorded source changes separately: copied modules are
allowed to be customized, so a hash mismatch alone is not source corruption.
With no retired tables, database inspection is `not_required` and no database
child starts. An invalid or missing lock makes requirements `unavailable`.

When retired tables exist, a dedicated child uses the configured database
profiles through Tenancy's optional diagnostic factory. It bypasses normal
configuration composition, provider registration, application boot and runtime
connection openers. Unlike metadata description, this stage must inspect the
configured stores. Explicit `diagnostic_driver` metadata selects the supported
SQLite or PostgreSQL adapter; it does not execute arbitrary `via` callbacks.

Without an inspection owner, `inspection.Default()` retains only the
application root. Inside `InspectTables`, it reads the already initialized
`facades.Config()`: `database.default` selects the existing connection profile,
`diagnostic_driver` identifies its adapter, and its prefix maps physical table
names back to the logical names in the request. The observation carries the
safe configured connection name. Environment variables and `.env` are not a
second connection authority. A missing, malformed or unsupported selected
profile returns a sanitized per-store `Err` with empty `Present`, `Missing` and
`Recorded` lists. This includes DSN overrides, read/write replica profiles and
PostgreSQL settings whose store or namespace cannot be identified unambiguously,
including fields whose URI interpretation would change the selected identity.

Profile metadata errors are kept per connection. An unused unsupported profile
does not block valid observations. A selected unavailable profile is reported
without table-presence claims while healthy stores retain their results. The
landlord remains necessary to enumerate organisation placements.

The inspector reports central, shared and every recorded current, pending and
cleanup placement, including archived organisations. Multiple associations with
one connection remain visible. Each result distinguishes a table observed
missing from a store that could not be inspected. Partial observations survive
other failures, errors are sanitized, and incomplete evidence never becomes a
successful database check. Requests and responses use strict JSON envelopes.

Each tenant store also reports which of the retired modules' tenant
migration signatures its `tenant_migrations` table records (owner decision
P5). That record is the evidence: a store records a module's migration only
if it once held its tables, and `module:purge` deletes the record together
with the tables. So:

- a store that records none of a module's migrations and holds none of its
  tables never held them (it was created after the removal) or was purged:
  not a problem;
- a store that records one of its migrations, or holds some of its tables,
  but lacks any of its tables has lost retained data (`doctor.table_missing`).
  This covers a store that lost all of them and a module with a single tenant
  table. A missing landlord table is reported the same way.

A data-only copy (a store that received the rows through a transfer or
restore) records no migration; it is judged by its tables. When no inspected
store holds any table or migration record of a retired module, the record
itself is stale (`doctor.retired_empty`); `module:purge <key> --apply`
removes it. The request and every observation carry the signatures in strict
JSON (`tenantMigrations`, `recorded`).

Inspection does not change records or schema, create missing databases or their
parent directories, migrate, seed, transfer or purge. Normal engine coordination
remains enabled: SQLite WAL reads can create or update a shared-memory sidecar.
This is not a filesystem-wide no-write guarantee. Results are point-in-time
observations, not a transactionally stable snapshot across concurrent moves.
SQLite WAL, unavailable-store and no-create behavior have synthetic regression
coverage; PostgreSQL configuration/SQL construction has unit coverage, but a
live PostgreSQL inspection has not been verified. See Tenancy's README for the
connection and inspection contract.
