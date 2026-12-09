# Versioned package upgrades

Each breaking 0.x release adds `v0.MINOR.0.json` here. The JSON envelope has
`release` and `rules`; each record has `id`, `kind`, `package`, `symbol`, `change`,
`replacement`, `guide`, and `step`. `change` is the exact API diff message used
by G-2. Published tables remain available and keep their semantic records and
order so an older third-party package can apply every intervening release.

The CLI currently executes the exact `http.CorrelationID(ctx)` call rewrite and,
from v0.9.0, the `artisan-rewrite` of
`WithCommands(func() []Command { return console.Commands.All(r) })` to
`console.Artisan(r)` (ADR-23 R59.10); other `Commands.All` reads stay.
`remove` records identify references that need the linked manual migration.
For a removed package, set `kind` to `remove`, `package` to the exact Go import
path, `symbol` to `*`, and `change` to `package <import path>: removed`. The
planner reports each matching import at its path literal, including blank, dot,
aliased and unused imports. The import and its side effects stay in place for
manual migration. Each removed subpackage needs its own record.

Unsupported rule kinds fail explicitly; replacement text is not executable code.

Release tables land together with the API removals they cover. An empty catalog
does not authorize a future minor upgrade. Test fixtures exercise the engine
without publishing a release table early.
