# Module composition

`module` holds one application's installed modules and extension contributions.
The descriptor and registry interfaces are defined by ADR-19 decision 4, amended
by ADR-20. The package imports no mechanism or delivery package.

A package constructs its usual descriptor with `module.New(manifestJSON,
providers...)`. The manifest is schema 2. Construction does not run providers,
read runtime configuration, or open a store. A package with optional lifecycle
or store-inspection behavior can embed that descriptor in its own module value;
the registry retains that concrete value and its optional interfaces.

## Boot

The generated application bootstrap constructs `NewRegistry(Modules()...)`,
loads host configuration, and calls `Bind(app, registry)`. It checks `Err()`
before provider configuration or registration. The same provider instances are
used for `Configurer.Configure`, `Register`, and `Boot`.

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
