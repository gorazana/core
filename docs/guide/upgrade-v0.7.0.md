# Upgrading a package to core v0.7.0

This release replaces the old context helpers, log keys and error sentinels
with the step 4 kernel APIs. It removes the 13 names listed below. Use the core
and companion releases from the same release cohort.

Start on a clean package branch and run:

```sh
gorazana upgrade-package --to v0.7.0
```

`--to` is required. The CLI applies each intervening release table in version
order and updates both `go.mod` and the `module.json` core range. At each release
it runs `go build -mod=mod ./...`, then vet and tests. A failed build, manual
report, vet error or test error stops later release tables. The source and
dependency edits for the attempted release remain available for you to finish.
Fix the reported uses and rerun the same command; a retry scans the current
minor even when `go.mod` already names v0.7.0. If Go's dependency selection raises
core past the attempted stage, the CLI reports the selected version, retains
the attempted core requirement and preserves unrelated dependency edits.

Remove core `replace` directives before running the command. Verification runs
with `GOWORK=off` against the requested version. Unrelated replacements remain.
The source scan includes tests and files behind build tags. Verification uses
the current Go target and the checked `GOFLAGS`, including any `-tags` setting.
Run any additional platform and tag configurations your package supports.
Nested modules, vendor directories and the disposable `.testbench` application
are separate upgrade targets.

## What the CLI changes

| Removed name | CLI action | New mechanism |
|---|---|---|
| `contracts.ErrUnavailable` | Manual report | Typed errors in `kernel/errs` |
| `contracts.LocaleFrom` | Manual report | `scope.From(ctx).Locale`, with an explicit presence check if needed |
| `contracts.TenantScope` | Manual report | `scope.TenantID` and tenancy-owned store selection |
| `contracts.TenantScopeFrom` | Manual report | Tenant scope and store checks, considered separately |
| `contracts.WithLocale` | Manual report | Copy the scope, update Locale, attach it to the same parent |
| `contracts.WithTenantScope` | Manual report | Update tenant scope and selected store separately |
| `http.CorrelationID` | Automatic for an unambiguous direct value-producing call | `scope.From(ctx).Correlation` |
| `http.LogCorrelation` | Manual report | Correlation from request scope or the safe log context |
| `http.LogField` | Manual report | Explicit scope fields in the logging integration |
| `http.LogTenant` | Manual report | Tenant from request scope or the safe log context |
| `uihttp.ErrBadRequest` | Manual report | Typed `errs.Invalid`; HTTP 422 requires review |
| `uihttp.ErrForbidden` | Manual report | Typed `errs.Forbidden` |
| `uihttp.ErrUnavailable` | Manual report | Typed `errs.Unavailable` |

The manual diagnostics contain the file, line, column, rule ID and guide path.
The CLI does not guess error codes, a parent context, a store or an application's
meaning of a missing tenant. No compatibility aliases or forwarding wrappers
are generated.

<a id="correlation"></a>
## Correlation

The canonical import is `github.com/gorazana/core/kernel/scope`:

```go
import "github.com/gorazana/core/kernel/scope"

id := scope.From(ctx).Correlation
```

The automatic rule changes a direct call such as
`corehttp.CorrelationID(nextContext())` into
`scope.From(nextContext()).Correlation`. It evaluates the original argument
once, recognizes renamed imports, avoids locally shadowed names, and removes
the old HTTP import only when no other package use remains. It chooses an
unused scope import name or reuses an existing scope import when that binding
is visible at the call.

Function values, dot-imported calls, discarded results, `go`/`defer` calls and
calls where the existing scope import is shadowed require a manual update.
Adapt a function-valued use at its consumer according to the new API; do not
add an old-name compatibility function to the package. The rule does not change
arbitrary context producers or invent a context for a call site.

<a id="locale"></a>
## Locale

`contracts.LocaleFrom` returned `(string, bool)`, with the boolean requiring a
nonempty locale. `scope.From(ctx).Locale` is a string field; preserve the
nonempty check where it matters. Do not silently drop the second result.

For an existing non-nil parent context and an already evaluated locale value,
update only the locale field:

```go
current := scope.From(ctx)
current.Locale = locale
ctx = scope.With(ctx, current)
```

Copying the existing scope preserves tenant, actor, correlation, causation,
unit and timezone. Constructing a new scope with only Locale would discard
those values. A call whose context or locale argument has side effects needs
an explicit local adaptation that preserves its original evaluation order.

<a id="tenant-and-store"></a>
## Tenant and store

The former `contracts.TenantScope` combined `TenantID uint` and a connection
name. `scope.Scope.Tenant` is a `scope.TenantID` (a uint64-based type); it does
not contain a connection. Use the tenancy companion's store-selection API for
the selected store. Do not copy the old Connection into another scope field.

`contracts.TenantScopeFrom` reported success only when both the tenant ID and
connection were present. A nonzero `scope.From(ctx).Tenant` alone does not
preserve that contract. Review each caller's isolation and store requirements,
including installation-wide operations where zero tenant is meaningful.

`scope.WithTenant(ctx, tenantID)` changes only the tenant field and preserves
the rest of the scope. Store changes belong to tenancy and must retain its
request memo and permission-cache reset behavior. Adapt calls to
`contracts.WithTenantScope` explicitly at the point where both responsibilities
are known. The CLI cannot infer a store or choose the appropriate parent
context from the old two-field value.

<a id="log-context"></a>
## Log context

`http.LogContext` remains the safe log-context constructor. Its returned scope
carries tenant and correlation; it is not a replacement for the complete
request context. Read these through `scope.From(logContext)` when adapting an
existing logging integration. Choose the request context explicitly if the
consumer needs the full scope and is allowed to receive it.

The removed `LogField`, `LogCorrelation` and `LogTenant` names were typed
context keys. Replacing a key with a string literal would keep using a storage
mechanism that the new producer no longer populates. Replace the read or write
at its owner, including any type assertions and the new TenantID type.

<a id="error-classification"></a>
## Error classification

Import `github.com/gorazana/core/kernel/errs`. The `errs.Unavailable`,
`errs.Forbidden` and `errs.Invalid` names are **Kind constants**, not `error`
values. They cannot replace old sentinels in returns, `errors.Join` calls or
`errors.Is` comparisons by identifier substitution.

For a newly owned failure, choose a stable package-owned code and a safe
message key, then construct an error with `errs.New(kind, code, message)`.
Classify an existing cause with `errs.Wrap(cause, kind, code)` when that is the
appropriate boundary; wrapping retains the cause and nil stays nil. Do not
copy private driver text into a public message or invent a new code for an
error whose code is owned by another package.

Review matching separately from error creation:

- `errs.KindOf(err)` classifies the first typed error it finds. It does not
  reproduce an `errors.Is` search for a sentinel anywhere in a joined tree.
- `errs.Is(err, ownedCode)` searches typed error codes through the unwrap tree.
  Use a code whose owner defines the condition your caller needs.
- Ordinary `errors.Is` and `errors.As` remain useful for causes retained by
  wrapping. Database-specific availability checks belong to the database API;
  do not replace them with a guessed sentinel equivalent.

The UI invalid-request classification uses `errs.Invalid`, whose HTTP mapping
is **422**. The old `uihttp.ErrBadRequest` path returned 400. Update affected
response contracts and tests deliberately. Forbidden and Unavailable map to
403 and 503 respectively, but their new matching and construction semantics
still need review.

These choices are why the sentinel, tenant, locale and logging records produce
manual reports. The v0.7.0 catalog covers every approved removed name while
leaving application-specific behavior explicit.
