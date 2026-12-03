# Module composition

`module` holds one application's installed modules and extension contributions.
The descriptor and registry interfaces are defined by ADR-19 decision 4, amended
by ADR-20, ADR-21 and ADR-22. The package imports no mechanism or delivery package.

Providers with private context key types implement `SensitiveContext`. After
provider selection and before any `Configure`, the registry adds only running
providers' type names to `logging.context.exclude`, retaining the application's
pre-set exclusions, sorting and removing duplicates. Invalid declarations are
boot errors; no provider is returned and no Configurer runs. The registry writes
the exclusions once without claiming that configuration on behalf of a module.

A package constructs its usual descriptor with `module.New(manifestJSON,
providers...)`. The manifest is schema 2. Construction does not run providers,
read runtime configuration, or open a store. A package with optional lifecycle
or store-inspection behavior can embed that descriptor in its own module value;
the registry retains that concrete value and its optional interfaces.

## Boot

The generated application bootstrap constructs `NewRegistry(Modules()...)`,
loads host configuration, calls `Bind(app, registry)`, and passes the result of
`registry.Providers(cfg)` to Goravel. That method reads `core.capabilities` as
`map[string]any` with string values or `map[string]string`, selects whole
providers, removes unavailable integrations to a fixpoint, and runs
`Configurer.Configure` once on the surviving provider instances. The same
instances proceed to `Register` and `Boot`. Selection and configuration errors
are retained by `Err()` and `Finalize()`; no provider is returned on error.
Repeated calls return a copy of the first result without reconfiguring.

An omitted provider contributes no routes, settings, or other extension items;
its concrete module remains installed with its lifecycle interfaces. Providers
with optional integrations implement `Integration.Integrates`; every listed
capability must have an optional manifest requirement. A provider that uses a
capability bound by another provider in its own module must declare that
requirement too, so a selected replacement is checked against its range.
Configurers must not change the selected `core.capabilities` map.

Each Configurer receives a view owned by its module. Reads use the application's
configuration; writes follow ADR-22 R19's root and named-extension rules. Claims
belong to this registry. Pre-existing application values and another provider's
claimed paths cannot be replaced. A refused Add changes nothing and records
`core.config.foreign_write`, without including the value or panicking. There is
no facade guard or container guard binding.

Providers obtain their owner-scoped registrar with `module.For(app, key)` and
contribute through the typed extension points. The registry validates point
identity, ownership, keys, duplicates and item validators, preserving original
error causes. Reads are ordered by module dependency, then registration order.

The delivery composition executes `pipeline.Routes.All(registry)` during routing.
Each callback records its actual route ownership in the application-local
registry. `Finalize()` checks route rules and required registered capability
bindings, then publishes immutable state. It returns every boot problem. A
later contribution is rejected and logged without changing the published data.

Static declarations, version ranges and provider relationships are checked
without starting services. Binding verification uses the application's binding
inventory, never service resolution. The compiled core version for this source
cohort is private in `core_version.go`; a breaking cohort updates it together
with its upgrade rules.

## Runtime

Consumers use `module.Of(app)`. Missing or invalid application bindings return
`core.modules.unavailable`; no registry is created implicitly. `Enabled` denies
unknown owners and unavailable entitlement services. A deliberately absent
entitlement provider uses the existing published default for known modules.

`RouteOwner` resolves the provenance of actual registered routes, including
unnamed routes. Unknown ownership returns an unavailable error. `NamedRoute`
and `NamedRoutes` return copied metadata; `NamedRoute.Build` escapes parameters
and validates missing or unknown values. UI consumers project only routes
declared through `ui.RouteKeys`, using the recorded owner to validate exposure.

Contribution slices and route parameter slices are copied on read. Point values
retain normal Go copy semantics, as specified by `kernel/extension`.
