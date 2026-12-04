# ADR-21: Provider selection for singular capabilities

Status: D2 ruling, 2026-12-03. ADR-22 adds to `Registry.Providers`: the log exclusions (R20) and the owner-bound Configurer view (R19), and gives the complete generated bootstrap (R21). "Module dependency order" counts required capabilities only; optional requirements create no ordering or cycle edge (ADR-22 R30). It amends ADR-02, ADR-19 decision 4 and target §5.1–5.2; this record wins over older text. Question: core PR #54, comment 7372087654 (B4). It follows the owner decision "No legacy": the old provider filters are deleted in the same step, with no aliases.

## Question

Module A supplies capabilities X and Y; module B supplies Y. The application selects Y → B, and another module requires X, which only A supplies. How do A's providers run? Dropping all of A loses X. Running A unchanged registers Y twice. The current `EnabledProviders` only handles missing optional dependencies.

## Ruling

**The unit of selection is the provider, never one binding inside a provider.** Core never runs part of a provider's `Register`: a Goravel provider is opaque, so partly suppressing it would either keep the losing binding or break whatever else that provider does. A module that wants its capabilities to be replaceable one by one gives each of them its own provider.

So, in the question's case:
- If A binds X and Y in **separate providers**, A's Y provider is omitted. A's X provider runs. Y comes from B.
- If **one provider of A** binds both X and Y, the configuration is **rejected at boot** with `core.capability.inseparable`. It names A, the provider type, Y (selected away) and X (still needed). The fix is to split that provider in A. Nothing is partly suppressed, and nothing runs twice.

### R11.1 — Selection input

The application selects in `config/core.go`:

```go
config.Add("core", map[string]any{
	"capabilities": map[string]any{ // capability → module key of the chosen provider
		"security.identity": "oidc",
	},
})
```

- Every capability is singular (ADR-02, target §5.2: plural needs use extension points, never a second binding). So selection applies to every capability that more than one installed module provides.
- The value must be a map whose keys are capability names and whose values are installed module keys, given as `map[string]any` with string values or as `map[string]string`. Anything else is a `core.capability.selection` error.
- Goravel v1.18 runs `WithConfig` before it calls the `WithProviders` function, so the selection is readable when providers are chosen.

### R11.2 — Final Go shapes (package `module`)

```go
// Providers returns the providers of the installed modules that run in this
// application: selection (R11.3) and integrations (R11.4) applied, in module
// dependency order and, within a module, in Module.Providers() order.
// It reads "core.capabilities" from cfg, then calls Configure on each returned
// provider that implements Configurer, and on no other provider.
// It never panics and never returns an error. On any problem it returns no
// module provider, records every problem in Err(), and Finalize reports them.
// A second call returns the result of the first.
func (r *Registry) Providers(cfg config.Config) []foundation.ServiceProvider

// Integration is implemented by a provider that runs only when every listed
// capability is bound by a provider that runs. Each listed capability must be
// in its module's manifest "requires" with "optional": true.
type Integration interface{ Integrates() []string }
```

`NewRegistry`, `Bind`, `Of`, `For`, `Finalize`, `Err` and `Module` are unchanged from ADR-19 decision 4. The generated `bootstrap/app.go` calls them in this order (`frameworkProviders` and `fail` stand for the generated file's existing framework list and its boot-failure exit; C3 owns their exact form):

```go
registry := module.NewRegistry(Modules()...)
builder.
	WithConfig(config.Boot).
	WithProviders(func() []foundation.ServiceProvider {
		module.Bind(facades.App(), registry) // before any provider Register
		return append(frameworkProviders(), registry.Providers(facades.Config())...)
	}).
	WithCallback(func() {
		if err := registry.Finalize(); err != nil {
			fail(err) // the application refuses to start and prints every problem
		}
	})
```

**Deleted in step 5:** `module.EnabledProviders`, `module.OptionalProvider` (`EnabledWithBindings`), `module.ValidateProviders`, `module.ValidateRuntimeRequirements` and the bootstrap code that calls them. No alias and no forwarding is kept.

### R11.3 — Execution rule

`Providers` computes this in order. Steps 1–4 use only manifests and each provider's `Relationship()`; no provider method other than `Relationship`, `Integrates` and (step 6) `Configure` is called.

1. **Claims.** For every installed module M and every capability C in M's manifest `provides`, the providers of M whose `Relationship().Bindings` contain C are *M's providers of C*. Each provided capability must be bound by exactly one provider of its module, and each binding a provider declares that any installed module lists in `provides` or `requires` must be in its own module's `provides`. Otherwise the error is `core.capability.undeclared` (manifest and provider disagree; the same rule as P-4).
2. **Winner per capability.** If C has exactly one providing module, that module wins. If it has more than one, `core.capabilities[C]` must name one of them, otherwise the error is `core.capability.ambiguous`, listing every provider and the exact config line to add. A selection entry naming an unknown capability, a module that is not installed, or a module that does not provide C is a `core.capability.selection` error. A selection entry that names the only provider is allowed and changes nothing.
3. **Omission.** For each capability C and each losing module L, L's provider of C is omitted. An omitted provider must bind **only** capabilities that are selected away from its module. If it binds anything else (a capability its module still supplies, or a module-internal binding), the error is `core.capability.inseparable`, naming the module, the provider's type, the capability selected away and each binding that would be lost.
4. **Own use of a lost capability.** For every provider that still runs and whose `Relationship().Dependencies` contains a capability C: C must be in its module's `requires` (with a range), unless the provider itself binds C. This holds even when the module also provides C through another provider: a module that uses its own capability from another provider declares that use, because selection can replace it. A module may list in `requires` a capability it also provides. The winning provider's version must satisfy every `requires` range, as for any requirement (`core.capability.version`). A missing declaration is `core.capability.undeclared`.
5. **Integrations.** From the remaining providers, repeatedly omit every `Integration` whose `Integrates()` names a capability that no remaining provider binds, until nothing changes (the same fixpoint as today's `EnabledProviders`). A name in `Integrates()` that is not an optional `requires` of its module is `core.capability.undeclared`. After that, every non-optional `requires` of every module must be bound by a remaining provider (`core.capability.missing`) with a version in range (`core.capability.version`).
6. **Configure.** Call `Configure(cfg)` on each remaining `Configurer`, in order. After that, `core.capabilities` must be unchanged. A Configurer that changes it is a `core.capability.selection` error. Omitted providers are never configured, registered or booted.

All problems are collected, not just the first. They are sorted by module key, then provider index, then capability, and reported together. `Providers` does not mutate any `Module`, manifest or provider slice. Two registries in one process are independent; selection is per registry, with no package-level state.

**An omitted provider's contributions are omitted with it.** Routes, settings, permissions and other points that a provider contributes through `module.For` describe the implementation it binds. They disappear when another module's implementation is selected. That is intended: for example, password-login routes leave with a local identity provider. Contributions a module needs whichever implementation runs belong in a provider that binds no selectable capability.

### R11.4 — Error codes

All are `*errs.Error` of kind `errs.Invalid`, created at boot, collected in `Err()` and returned by `Finalize`.

| Code | Fields (`errs.Field` names) |
|---|---|
| `core.capability.ambiguous` | `capability`, `modules` (sorted, comma-joined), `config` (the line to add) |
| `core.capability.selection` | `capability`, `module`, `reason` (`unknown_capability`, `not_installed`, `not_a_provider`, `bad_type`, `changed_by_configurer`) |
| `core.capability.inseparable` | `module`, `provider` (Go type, e.g. `*providers.AccessProvider`), `capability` (selected away), `bindings` (kept bindings that would be lost) |
| `core.capability.undeclared` | `module`, `provider`, `capability`, `reason` (`not_in_provides`, `not_bound`, `bound_twice`, `not_in_requires`, `integration_not_optional`) |
| `core.capability.missing` | `module`, `capability` |
| `core.capability.version` | `module`, `capability`, `range`, `provider_module`, `version` |

`core.capability.missing` and `core.capability.version` replace the messages of today's `ValidateProviders` and `ValidateRuntimeRequirements`; they did not have codes before.

## Required regression cases (step 5, `module` package)

Each case is a test on a real `NewRegistry` and `testing/fakes.App` config. Assertions use `errs.Is`.

1. A binds X and Y in one provider; B binds Y; `capabilities: {Y: "b"}`; another module requires X → `core.capability.inseparable` (module `a`, the provider's type, Y, X). `Providers` returns no module provider; no `Register` or `Configure` ran.
2. Same, with A split into a provider for X and a provider for Y → A's Y provider is omitted. The container resolves X from A and Y from B. Each binding has exactly one claim.
3. Case 2 without a selection → `core.capability.ambiguous` naming `a` and `b` and the config line.
4. Case 2 with `{Y: "a"}` → B's only provider is omitted. B stays installed (`Registry.Module("b")` is true, its lifecycle interfaces stay reachable) and contributes nothing.
5. Selection entries: the only provider → no change; an unknown capability, an uninstalled module or a non-provider → `core.capability.selection` with the matching `reason`; a value of the wrong type → `reason=bad_type`.
6. A's X provider depends on Y without A requiring Y → `core.capability.undeclared` (`not_in_requires`), with or without a selection. With `requires Y ^1` and B providing Y 2.0 under `{Y: "b"}` → `core.capability.version`.
7. A's omitted Y provider contributes a setting and a route through `module.For` → both are absent after `Finalize`, and A's X provider's contributions are present.
8. An omitted provider that implements `Configurer` → its `Configure` is not called. A Configurer that edits `core.capabilities` → `core.capability.selection` (`changed_by_configurer`).
9. An `Integration` listing Y runs when B's Y provider runs, and is omitted when no module provides Y. A chain of two integrations reaches the fixpoint. Listing a capability that is not an optional requirement → `core.capability.undeclared` (`integration_not_optional`).
10. Several problems at once → all are reported, in the stated order, identically across two runs. The input modules, manifests and provider slices are unchanged. Two registries with different selections in parallel tests do not affect each other.
11. A second `Providers` call returns the same providers and does not call `Configure` again.

## Step and companions

**Step 5 (core v0.8.0):** `Registry.Providers`, `Integration`, the rule and the codes above. The generated bootstrap uses them. Delete the four functions and the interface listed in R11.2. Upgrade rules (C3): `module.OptionalProvider` / `EnabledWithBindings` → `module.Integration` / `Integrates` (mechanical rename, plus a manual diagnostic that the listed names must be optional `requires`). `EnabledProviders`, `ValidateProviders`, `ValidateRuntimeRequirements` → manual diagnostic pointing to `Registry.Providers`. Add Breaking entries.

Companion PRs in the step-5 cohort:
- **defender:** `AccessPrivacyProvider`, `AccessDataProvider`, `AccessReadSourcesProvider` implement `Integrates()` instead of `EnabledWithBindings()`. Each listed name is an optional `requires` in `module.json`. No provider split is needed in step 5, because no installed pair of first-party modules provides the same capability yet.
- **tenancy:** the same for `TenancyReadSourcesProvider` and `TenancyDocumentVocabularyProvider`.
- **native, ui-react:** no change beyond their step-5 rows.

**Step 14 (security ports):** defender binds each of `security.identity`, `security.permissions`, `security.catalogue` and `security.accounts` (the four ports of ADR-06 and D-5) in **its own provider that binds nothing else**. An application can then select, for example, an OIDC identity while keeping defender's permissions. `AccessProvider` keeps only defender-internal bindings. Defender's provider-level test (ADR-21 case 2 applied to defender) is part of that companion PR.

**Tooling (C3, step 5):** `gorazana add` and `gorazana doctor` report each capability provided by more than one installed module, with the `config/core.go` line to add. They do not decide; boot is authoritative. The non-production lock comparison (target §5.1) compares registrations observed under the application's current selection.

**Architecture tests:** P-4 is extended (`architecture-tests.md`): each provided capability is bound by exactly one provider of the package, each capability a provider depends on that another provider of the package binds is in `requires`, and each `Integrates()` name is an optional `requires`.
