# Declarative target and sync metadata

Targets are optional packages that publish an additional application entry point.
Installing a target does not select it for ordinary web startup. The package's
descriptor exports the same metadata as its `module.json`; Core preserves both
target and sync declarations when exporting the installed catalogue.

## Target files

```json
{
  "kind": "target",
  "target": {
    "files": [
      {
        "source": "stubs/cmd/native/main.go.stub",
        "destination": "cmd/native/main.go",
        "template": true
      }
    ]
  }
}
```

This is an excerpt of a complete module manifest. `source` is relative to the
package root. `destination` is relative to the application root. The optional
`template` flag uses Go's `text/template` with missing values treated as errors;
no package-supplied functions or executable hooks run. The optional `executable`
flag selects mode 0755 instead of 0644.

Templates receive three values:

| Value | Meaning |
| --- | --- |
| `.AppModule` | The application's Go module path, for generated imports |
| `.AppName` | A filename-safe final component of that module path |
| `.AppID` | A bounded readable module prefix plus a digest of the exact module path, for stable per-application native data directories |

The digest keeps modules such as `example.com/foo/bar` and
`example.com/foo.bar` from sharing the same normalized application-data name.
The generated identifier is at most 117 ASCII characters.

Destinations are additive files under `cmd/`, `config/`, `internal/`, `build/`
or `docs/`, or the explicit root files `NATIVE.md`, `wails.json` and
`Taskfile.*.yml`. Clean relative paths are required. Hidden components,
traversal, duplicate/case-folded destinations, overlapping file/directory
destinations and source symlinks are refused. Targets cannot claim `go.mod`,
environment files, bootstrap composition, CI workflows or application storage.
Each source and rendered file is limited to 8 MiB, with at most 512 files per
target declaration.

`gorazana add` preflights every target in the selection before writing target
files. It records hashes alongside existing package publication ownership.
An existing unowned file is preserved even if its content happens to match.
Locally edited or missing owned files stop later package operations before
subprocesses run. Failed verification rolls back target files and metadata
along with the other managed source. Once verification succeeds, migration
failures retain the verified installation under the existing package-manager
semantics.

Unchanged owned files can be removed; unrelated host files remain. Go imports
of generated application packages and custom Go files sharing generated
declarations also require reconciliation before removal or a conflicting
upgrade. An import-only tagged config bridge can be removed while the rest of
the host config package remains.

Testbench `add` uses the same renderer, preflight and target ownership rules.
Its target transaction restores target files after a failed bench setup; the
existing linked-package and Go-module bench behavior remains unchanged.

## Sync opt-in

```json
{
  "sync": {
    "entities": [
      {
        "key": "notes",
        "idField": "id",
        "revisionField": "revision",
        "conflictPolicy": "manual"
      }
    ]
  }
}
```

Absent sync metadata or an empty entity list opts out. Each entity key is
unique within its module. ID and revision fields must be distinct simple
identifiers. Policies are exactly `server_wins`, `last_write_wins` or `manual`.
Metadata does not start a synchronizer, create tables, infer fields, grant
permissions or make a module's other entities syncable.

Core's `outbox` package supplies an explicit SQLite outbox using a trusted
tenant scope and a caller-owned transaction. Native's sync design and one-slice
proof demonstrate how an opted-in record and its outbox event commit together,
how the server rechecks identity and permissions, and how two devices preserve
a conflict. Files use a separate future transfer protocol. These primitives
are not a production sync service.
