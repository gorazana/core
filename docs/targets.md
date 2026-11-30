# Application targets and in-process HTTP

Core keeps the ordinary web application as the default. A second entry point
can explicitly select a registered target, configure its data paths before
providers start, serve the existing router in process, and retain the
application's non-HTTP runners. These hooks use Goravel **v1.18.0** unchanged.

## Public API

| API | Purpose |
| --- | --- |
| `target.Register(target.Definition{Name, Modes}) error` | Register an available target once during package initialization. This does not activate it. |
| `target.Lookup(name) (target.Definition, bool)` | Inspect a copied declaration. |
| `target.Options{Name, Mode, Paths, Configure}` | Select one target and its settings for this application startup. Zero options mean web. |
| `target.Options.Validate() error` | Reject unknown targets, unsupported modes, and relative path overrides. |
| `bootstrap.SetupFor(target.Options)` | Configure the generated application's builder before `Create`. Invalid options and configuration errors panic, consistently with the existing bootstrap. |
| `server.Handler(app) (http.Handler, error)` | Obtain the created application's decorated HTTP handler without starting a listener. |
| `target.Run(ctx, app) error` | Start and stop the selected non-HTTP runners with the host's lifetime. Call once instead of `app.Start()`. |

The `target` package defines modes `Local`, `Client`, `RemoteDB`, and `Synced`.
A target declares which modes it supports. The target package chooses actual
database and transport settings; selecting a mode in Core alone does not
configure PostgreSQL, synchronize records, or create a native window.

The generated `bootstrap.Setup()` calls `SetupFor(target.Options{})`.
`bootstrap.Boot()` still calls `Setup().Create()`. Merely importing or installing
a target package leaves that ordinary web path unchanged.

## Configuration order

Target-specific environment preparation must happen before the host's config
package initializers. Goravel validates `APP_KEY` when the first config facade
is constructed, which can happen before `main`. Calling a preparation function
only from `main` is too late for that requirement.

For Native, the generated `native`-tagged config file imports an application-owned
initialization package. That package imports Native and prepares settings,
keys, assets, and paths. Go initializes that dependency before any host config
initializer. This does not require a Core facade hook or activate Native in
an ordinary web build.

After that preparation, `SetupFor(options).Create()` applies these steps:

1. Validate the selected target and reject client mode before building a local
   application.
2. Apply the ordinary Core framework paths, followed by nonempty target
   `Storage`, `Public`, and `Resources` absolute path overrides.
3. Build the module registry and load host configuration as usual.
4. Rebase the path values that host config initializers already computed.
5. Call `options.Configure(config.Config) error` for explicit target settings.
6. Record `target.name` and `target.mode`, and append only `goravel:http` to the
   configured disabled runners if it is not already there.
7. Prepare SQLite when it remains the default connection, configure modules,
   and create providers, routes, and runners through the normal bootstrap.

The configuration callback runs before SQLite preparation and module/provider
configuration. It can choose a remote database or override a rebased path.
The HTTP driver remains configured: disabling the listener does not remove
the router, middleware, sessions, or application routes. Existing disabled
runner settings are preserved unless the explicit callback changes them.

| Path option | Precomputed configuration values rebased by Core |
| --- | --- |
| `Storage` | SQLite database; session files; local/public filesystem disk roots; single/daily log paths |
| `Public` | Inertia Vite public directory and hot file |
| `Resources` | Inertia root view at `inertia/app.gohtml` |

Empty path values retain the application's existing configuration. Core does
not choose OS application-data locations; the target owns those decisions.
Client mode must open its remote application before calling `SetupFor` or
`Create`, so it never opens a local database or starts backend providers.

## Serving the application in process

After the target's early preparation and client-mode branch, the embedding host
uses the generated bootstrap and Core handler:

```go
app := bootstrap.SetupFor(prepared.TargetOptions()).Create()
handler, err := server.Handler(app)
if err != nil {
    return err
}

// Give handler to the embedding transport. It serves normal application URLs.
// No goravel:http listener is selected by the target bootstrap.
return runHost(handler, func(ctx context.Context) error {
    return target.Run(ctx, app)
})
```

`runHost` above represents the embedding host's own lifecycle, not a Core API.
The host creates a background context, starts the runner lifecycle, and cancels
and joins it when the host exits. It must surface returned startup errors. HTTP
requests retain their normal contexts and middleware; the host remains
responsible for draining requests and validating any transport-specific
origin/host mapping.

`server.Handler` is also used by the web service provider. Both paths apply
the same semicolon query normalization, request references, and safe early
failure pages around the existing Goravel router. Obtaining or serving this
handler does not call the router's `Listen` or `Run` methods.

## Optional in-process jobs

Core declares `contracts.JobRunnerBinding`, whose value is `jobs.runner`, and
the optional `contracts.JobRunner` interface. Its methods are the existing
Goravel `foundation.Runner` lifecycle. Core does not implement a job engine or
require a Jobs package.

For an embedded target, the bootstrap resolves this binding after providers
boot and supplies it through `WithRunners`. A missing binding is allowed.
A broken factory, missing dependency, wrong type, typed nil pointer, empty
signature, or HTTP signature fails startup. Ordinary web startup does not
resolve this optional binding.

The framework still selects the provider runners, honors `ShouldRun` and
`app.disabled_runners`, deduplicates signatures, and preserves shutdown
priorities. If a provider already exposes the same worker signature, Goravel
keeps that provider runner. Its ordinary lifecycle remains authoritative.

When selected through the optional port, Core wraps the jobs runner with a
stop latch: invocation after application cancellation or prior shutdown does
not start work. A worker can additionally implement
`contracts.ContextJobRunner.RunContext(context.Context) error`. The adapter
uses that method and passes the application context, allowing the worker to
handle cancellation during startup as well. The worker still owns its drain
behavior; `Shutdown` must unblock the running worker and finish its cleanup.

## Lifecycle guarantees and Goravel 1.18 limits

`target.Run` returns a pre-canceled context's error without starting any
workers. On normal cancellation it asks Goravel to stop and drain its runners
and returns nil if successful. The application remains alive until cancellation
even if no background runners were selected. Goravel's `Start` reports returned
runner failures through an error panic; Core converts that to a returned error
while preserving `errors.Is`. Errors returned by `Application.Shutdown`, such
as its drain timeout, are returned too.

The pinned framework has two relevant limits:

- Goravel marks a runner active inside its goroutine and has no public startup
  readiness barrier. Cancellation racing an arbitrary provider's startup can
  make Goravel skip that runner's `Shutdown`. Providers must tolerate shutdown
  during startup. The optional jobs adapter makes a late invocation after
  cancellation harmless, but it does not change the lifecycle of unrelated
  provider runners.
- Goravel logs individual runner `Shutdown` errors and does not return them
  through `Application.Shutdown`; the latter reports a timeout if workers stay
  active. Core does not claim to return errors the framework suppresses.

Do not call `target.Run` concurrently, call it after `app.Start`, or reuse the
same application for a second startup. Other provider runners retain their
normal behavior, including any non-HTTP listeners they explicitly own.

## Verification

`go test ./target ./http/server ./contracts` covers target registration and mode
validation, unchanged web defaults, both framework and precomputed paths,
callback precedence, client refusal, handler parity, optional binding failure
cases, and cancellation before startup. Subprocess fixtures use the actual
Goravel 1.18 application builder to exercise provider workers, optional jobs,
signature deduplication, startup errors, and drain after cancellation. The
fixture also includes Core's real HTTP runner with a deliberately unusable
listener address; it remains unselected while its driver is enabled.

The generated application integration gate must also serve the real
application's `/login` route through `httptest.ResponseRecorder`. Native window,
WebView, and packaged GUI checks are separate from these headless Core gates.
