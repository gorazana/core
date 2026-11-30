# Phase 1: described UI contracts and integration

**Review branch: `a1/ui-phase1`. Stop after phase 1 for owner review; do not
merge Core main.** This guide describes the implementation and its usage.
The final handoff must supply the branch SHA and actual gate results; the
commands and fixtures below are not a declaration that every gate is green.
Actual local results and review outcomes are recorded in [REPORT.md](REPORT.md).

The [approved plan](../../ui-react-plan.md) and
[phase 0 approval](../phase0/OWNER-APPROVAL.md) remain binding: **React 19 /
Inertia 3**, the current look, and strict kit/plugin ownership. The kit owns
every field, column, filter, action, widget, renderer, style and token.
Modules describe pages. New rendering types are registered kit plugins
built from kit parts and tokens, including the scheduling designer,
timetable designer, task board, CMS editor, document-template designer,
report builder and branding editor.

Phase 1 supplies the neutral contract, compilation, concrete generation,
HTTP/Inertia integration and client response guards. It does **not** install
the phase 2 React kit, implement its renderers or CSS, convert package pages,
or implement all seven production workspace plugins. Compiled Tailwind over
canonical tokens, adapted shadcn and per-primitive CSP checks remain the
approved implementation direction for that later kit work.

## 1. Package boundaries

| Source | Responsibility |
| --- | --- |
| [`ui`](../../../ui/doc.go) | Standard-library-only Go declarations, concrete DTO metadata, startup validation, immutable compiled schemas, response validation and version adapters |
| [`ui/codegen`](../../../ui/codegen/generate.go) | Deterministic Go/TypeScript contracts and client manifest from a validated registry; standard-library reflection over explicitly selected types |
| [`uihttp`](../../../uihttp/startup.go) | Core/Goravel integration: actual routes, Gate, trusted request context, schema HTTP responses and Inertia delivery |
| [`module/ui_descriptions.go`](../../../module/ui_descriptions.go) | Optional module contributions and finalized route/permission inputs |
| [`resources/js/lib/ui`](../../../resources/js/lib/ui/transport.ts) | Strict raw decoding and guarded adoption of complete responses |
| [`ui/examples`](../../../ui/examples/application.go) | Independent-consumer contract fixtures, including two separate plugin packages; no production route registration |

`ui` does not import React, Inertia, an ORM, the application container or
Core's HTTP/Gate implementation. `uihttp` supplies those outer integrations.
`ui.Compile(ui.Application)` is useful for isolated contract consumers and
build tools; production startup obtains its route and permission tables
from Core rather than accepting a second invented authority.

## 2. Startup registration and finalization

An existing module may optionally implement the actual
`module.UIDescriptionProvider` interface:

```go
type UIDescriptionProvider interface {
    UIDescriptions() ui.Module
}
```

It contributes one `ui.Module` whose `ID` matches its registered owner.
Defender's owner remains `access`. The alternative explicit registration is
`module.UIDescriptions(owner, description)`; use one registration path for
an owner, because duplicates fail validation. Modules without descriptions
do not need to implement the interface.

The startup order is:

1. Reset the module and UI startup state with `module.Reset(...)` and
   `uihttp.Reset()` before provider setup.
2. Collect module descriptors and call
   `module.Current().CollectUIDescriptions(modules)`.
3. Application or selected-kit startup code calls `uihttp.Configure(...)`
   with the selected types, generated client manifest and exact public-policy
   bindings. This happens after reset and before `module.RegisterRoutes`.
4. Register the existing application/module routes, UI route exposures and
   permissions through their normal Core APIs.
5. Run `module.Finalize()`, then check the error from `uihttp.Finalize()`.
   Compilation now uses the actual finalized named routes, exposed client
   routes and registered permissions. Startup must fail on an error.

The [generated bootstrap template](../../../stubs/bootstrap/app.go.stub)
contains the reset, collection and finalization hooks. Existing applications
must adopt the same ordering in their bootstrap. The template deliberately
does not choose a default kit or component. Described modules without an
explicit `uihttp.Configure` fail finalization; an application without
described modules can continue without a kit configuration.

With `manifest`, `selectedTypes`, `publicPolicies` and `kitComponent` supplied
by the application's selected kit, the configuration call is:

```go
err := uihttp.Configure(uihttp.Configuration{
    KitID:          manifest.KitID,
    BuildID:        manifest.BuildID,
    Types:          selectedTypes,
    ClientManifest: manifest,
    PublicPolicies: publicPolicies,
    Component:      kitComponent,
})
```

`Component` is the kit's Inertia entry point, not a module React page. The
configuration registers `GET /__gorazana/ui/schema/{page}` with route name
`core.ui.schema` through Core's normal route pipeline. A separately managed
adapter can use `uihttp.New(config)` and `adapter.Compile(registry)`, but
`Compile` still requires a finalized `module.Registry`.

An anonymous endpoint needs a `uihttp.PublicPolicy` containing its exact
`ID`, `Page`, `Route`, `Method` and
`Authorize func(contractshttp.Context, uihttp.PublicEndpoint) (bool, error)`.
Login view and login submission are distinct policy bindings. A public
layout never makes a route public, and a policy evaluation error is an
unavailable result rather than permission to continue. Authenticated
policies use existing Core Gate permission names.

The [compiler](../../../ui/compile.go) checks ownership, selected type
families/versions, client-manifest parity, bindings, concrete DTO shapes,
routes, policies, action destinations and page composition before publishing
schemas. The resulting registry is immutable through its public API; its
accessors return copied schema/metadata values. Runtime handlers do not
register or mutate descriptions.

## 3. Declare explicit data, input and safe echoed values

The [neutral API](../../../ui/api.go) provides:

- `ui.DefineReadModel[T](id, properties...)` for an explicit read projection.
- `ui.DefineInputModel[I, V](id, properties...)` for submitted input `I` and
  a separately chosen safe echoed-value projection `V`.
- `ui.DefinePage[D](spec, slots...)` for a page's concrete response data DTO.

`ModelSlot` names a literal top-level JSON property in `D` and its `one` or
`many` cardinality. Bindings select declared model/property IDs; they are not
ORM fields, executable paths or recursive object searches. Compilation
checks the selected struct's actual JSON fields, property kinds and
cardinality. Open maps/interfaces and unsupported or ambiguous codecs are
not a fallback for undeclared wire data.

The [login example](../../../ui/examples/data.go) makes the distinction
concrete: `LoginInput` contains `email` and `password`, `LoginValues`
contains only `email`, and `LoginData.input` is `LoginValues`. A secret kit
field has an input binding without a read-back value. Do not use the input
struct as the response DTO merely because the submitted form already has
all its fields.

The handler still projects data for the current actor, tenant and record,
and enforces operation-specific input rules. Contract validation does not
perform business authorization, mass assignment or database access. A
hidden field or an omitted client action does not protect its execution
endpoint.

## 4. Typed kit plugins and concrete generation

A plugin defines typed options and registers a `ui.TypeSpec[Options]` through
`ui.DefineType`. The type identifies its family, accepted value kinds,
cardinality, minimum schema and any named action slots. Constructors such
as `ui.NewField`, `ui.NewColumn`, `ui.NewFilter`, `ui.NewWidget`,
`ui.NewAction` and `ui.NewSpecialPage` bind that selected type to its typed
options. There is no public arbitrary-value options constructor.

The [phone package](../../../ui/examples/phone/types.go) defines
`PhoneOptions` and `example.phone.field@1`. The separately packaged
[editor contract](../../../ui/examples/editor/types.go) defines
`example.editor.workspace@1` with `document.save` and `document.publish`
action slots. The application's `Types()` aggregates their `Definition()`
values with the kit catalogue. Neither plugin needs a new closed option arm
inside `ui`.

Portable constraints use shared `ui` struct tags: `enum`, `pattern`, `min`,
`max`, `minlen` and `maxlen`. The neutral validator and generated TypeScript
runtime enforce that supported subset; length tags also cover collections.
Patterns use [one shared portable syntax policy](../../../ui/pattern.go) and
must match the full string. The subset supports plain groups, ranges,
anchors and repetitions; bare anchors cannot be quantified (`^+`, `$?`,
`^{2}`). Escaped literal anchors and valid group repetitions remain allowed.
The policy rejects engine-specific escapes, Unicode/POSIX classes, wildcard
dots and shorthand whitespace classes with different Go/JavaScript meanings.
Use explicit character classes for those cases.

Collection constraints preserve Go's distinction between a direct slice and
a nullable pointer. The selected phone plugin's `RegionOptions` exercises
these cases in both Go and the generated client:

| Declared field | `null` | Empty array | Omission |
| --- | --- | --- | --- |
| `[]T` with `minlen=1` | Rejected | Rejected | Rejected unless the JSON member is optional |
| `*[]T` with `minlen=1` | Accepted | Rejected | Rejected unless the JSON member is optional |
| `[]T` with no minimum or `minlen=0` | Accepted | Accepted | Rejected unless the JSON member is optional |

An optional member with a positive minimum may be absent; if supplied, its
value must still satisfy the field's nullability and minimum. Generated
TypeScript declarations also remove `null` from direct positive-minimum
slice members.

Wire integer values must fit JavaScript's exact integer range and their
declared Go width. The raw decoder rejects fractional/exponent spellings
for integers and negative spellings, including `-0`, for unsigned values.
Use `float64` or a semantic string for floating-point DTO properties;
`float32` is explicitly rejected because its overflow/rounding boundary
does not match a JavaScript number. Custom JSON and text codecs, including
`encoding.TextMarshaler` and `encoding.TextUnmarshaler` on values or pointers,
are rejected throughout nested declared options and DTOs. Open maps/interfaces,
byte sequences and recursive DTO shapes also require an explicit supported
projection instead of a permissive fallback.

An additional `TypeSpec.Validate func(Options) error` is **server-only Go
logic**. The generator cannot translate arbitrary Go functions into browser
validation. Put shared structural constraints in tags and retain additional
domain checks on the server; do not claim client parity for that callback.
See the [type constructors](../../../ui/types.go) and
[constraint implementation](../../../ui/shape.go).

`codegen.Generate(codegen.Spec{...})` consumes a validated registry and emits
concrete Go response structs, concrete TypeScript DTOs/selected-type unions,
strict raw decoders and a client manifest. It uses standard-library
reflection over explicitly declared DTOs and selected plugin options.
Unknown representations fail generation. Generic authoring helpers do not
become unbounded generic wire payloads.

This direct generator is the chosen phase 1 implementation. Phase 0's
[generic tygo experiment](../phase0/proof/codegen/README.md) failed with
`fallback_type: never` / `D extends never`; its retained negative result is
not described as passing or used as a production fallback.

The [example generator](../../../ui/examples/cmd/generate/main.go) writes
`wire_gen.go`, `wire.ts`, `client-manifest.json` and `fixtures.json` under
`ui/examples/generated/`. Its `-check` mode compares exact output bytes and
fails on drift. Production composition should consume the emitted manifest
and compare it against selected server types at startup. The example
`Candidate()` helper constructs a manifest for build-time fixtures; it is
not a replacement for checking the deployed client manifest.

## 5. Authorized schemas and complete response snapshots

`uihttp.Selection` chooses `Page`, optional finite `Variant`, and `Version`.
A zero `Selection.Version` means the current version; an omitted HTTP
`version` query has the same effect. Schema requests use the registered
schema endpoint with optional `?variant=...&version=...` parameters.

[`Adapter.Schema`](../../../uihttp/schema.go) checks module availability,
the page policy and any variant policy **before** it reads or answers an
ETag condition. An old cached schema is never authority to access the page.
Successful schema responses use `Cache-Control: private, no-cache`,
`Vary: Cookie, Authorization` and the compiled document ETag. Matching
authorized GET/HEAD requests may receive 304. The render wrapper also checks
for an unavailable request discovered after response preparation.

Schemas contain static description metadata and contract dependencies.
Current data, secrets, controls, resolved action targets and validation
messages belong to the request response. For the page's own registered
route, [`Adapter.Data`](../../../uihttp/response.go) serves exactly four
top-level fields:

| Field | Meaning |
| --- | --- |
| `schemaRef` | The selected compiled schema ID and negotiated version |
| `data` | Exactly the concrete DTO selected by `DefinePage[D]` |
| `controls` | Complete context/revision, page/record/bulk actions, field access and named action snapshots |
| `fieldErrors` | Complete binding-addressed validation messages |

The adapter checks the actual named route and HTTP method against the
compiled page, so a handler cannot reuse a page's public policy on another
endpoint. It validates the DTO and controls, filters declared actions
through current policies, and supplies a fresh controls revision. The caller
remains responsible for authorized data projection and record/field
restrictions. Execution endpoints independently recheck access, tenant,
record, input and current business state.

`controls.context` contains `scope`, `instance`, `generation` and `request`.
The [HTTP context adapter](../../../uihttp/context.go) derives `scope` from
server-resolved actor, tenant/connection and session state, then emits an
opaque fingerprint. Raw session identifiers/tokens and connection names are
not wire fields. `X-Gorazana-UI-Instance`, `X-Gorazana-UI-Generation` and
`X-Gorazana-UI-Request` supply only instance and counter correlation; they
cannot select identity or tenant. When all three
headers are absent, initial navigation uses `bootstrap`, generation 1,
request 1. Counters must be positive JavaScript-safe integers.

Data and error responses use `Cache-Control: no-store`; data has no schema
304 path. `Adapter.Prepare` returns the validated JSON envelope for a custom
integration, while `Adapter.Data` supplies the guarded-reader HTTP response
and headers. Use `Data` for the provided client's async reads.

## 6. Atomic Inertia delivery and client lifecycle

`Adapter.Page(ctx, selection, data, controls, fieldErrors, frame, options...)`
uses Core's existing page/frame/CSRF preparation and the selected kit
component. It attaches the complete four-field envelope as the reserved
Inertia **`ui`** prop with `Always`. This is one replacement snapshot; do not
configure it as a mergeable or append-only collection and do not split
controls/errors into independently retained props.

The pinned Inertia engine can apply `X-Inertia-Partial-Except` even to an
`Always` prop. The adapter removes only a requested exclusion of `ui` during
render, preserves other exclusions, and restores the original request
header afterward. Thus partial-only and partial-except requests cannot
silently keep an old controls/error snapshot. Described pages request
encrypted Inertia history. The adapter compares the trusted current scope
with the requesting browsing context's last accepted scope hint in
`X-Gorazana-UI-History-Scope`. A missing, malformed or mismatched hint requests
`clearHistory`; an exact canonical `s1.<64 lowercase hex>` match retains
same-scope history. This hint is used only for that decision. It cannot
select identity/tenant context or bypass module, page or action policies.

There is no session-wide history cursor and no server-side acknowledgement
on render. Two tabs sharing a session must each acknowledge their own
accepted navigation. A successful server render that the client discards
therefore cannot consume either tab's next clear directive. See
[response integration](../../../uihttp/response.go) and
[the actual Inertia regression tests](../../../uihttp/inertia_test.go).

The [client transport](../../../resources/js/lib/ui/transport.ts) accepts a
generated strict raw decoder. For a member-list consumer, using the generated
`decodeAccessMembersIndexResponse`, a validated initial `initialUI`, the
authorized `schema` and a local route from the application's route adapter:

```ts
const history = new UINavigationHistory() // One per browsing context.
const transport = new UITransport(decodeAccessMembersIndexResponse)
transport.activate(initialUI.controls.context.scope)
history.acceptNavigation(initialUI.controls.context.scope) // Initial document already accepted.

const outcome = await transport.read('members', localMembersRoute, {
  expectedSchema: schema.ref.id,
})
const current = transport.snapshot('members')
```

`read` expects the raw four-field JSON from `Adapter.Data`, not the outer
Inertia page object from `Adapter.Page`. It adds correlation headers, uses
same-origin credentials/no-store, validates raw bytes and adopts a response
only for its exact pending ticket, scope, instance, generation, request and
expected schema. A generated decoder must match that page's concrete DTO;
the kit chooses the appropriate decoder for another page kind.

The kit's navigation coordinator owns the separate `UINavigationHistory`
helper and attaches `history.navigationHeaders()` to outgoing server-backed
Inertia visits. The helper starts with no hint. Call
`history.acceptNavigation(scope)` only after strict decoding, schema checks
and the router's acceptance of the authoritative navigation, including the
initial document. Use the accepted page's `controls.context.scope`, never a
request header or a proposed tenant value. Receiving bytes, a successful
server render, an async data read, and a local history restoration are not
new authoritative navigation acceptance.

The hook only records a history hint; it does not activate `UITransport`.
`activate`, `invalidate`, async `accept` and `read` likewise never advance the
history hint. Leave it unchanged after a failed, cancelled or discarded
navigation. Keep this helper local to the browsing context, separate from
cookies, shared session state and `localStorage`; sharing the cursor between
tabs recreates the defect it prevents. If the coordinator does not supply a
hint, the server conservatively requests clearing on every described visit.
The helper and server directives are implemented here; wiring the kit's
navigation lifecycle remains explicit integration work for the renderer.

Before beginning a tenant, identity, login/logout or session transition,
call `transport.invalidate()` for every active transport. It synchronously
detaches all page/drawer snapshots and pending work before abort handlers
or subscribers run. After the authoritative new navigation/session response
establishes its scope, call `activate(newScope)` before starting new reads.
For an accepted server-backed navigation, also call
`history.acceptNavigation(newScope)` after that navigation commits. A
separate session response may establish an active scope without acknowledging
navigation history. Never activate a scope from a late background response.
Cancellation is best-effort; adoption still rejects a response whose
cancellation lost the race.

Use distinct instance IDs for parent pages and drawers. `close(instanceID)`
invalidates that drawer incarnation while preserving other instances; a
reopened drawer gets a different generation. `subscribe` receives full
immutable replacements or `null` clears. Omitted values/actions/errors must
clear existing state. Reentrant callbacks cannot deliver a superseded
snapshot to later subscribers; synchronous subscriber failures are surfaced
after remaining cancellations/notifications finish. The lifecycle
coordinator and React renderer that consume these APIs are kit work in the
later phase, not a module-specific state/style escape hatch.

The [raw contract runtime](../../../resources/js/lib/ui/contract.ts) rejects
duplicate/reserved members, unknown shapes and non-selected definitions.
Generated raw decoders retain numeric token spelling while checking Go
integers and integer literals, so a rounded decimal or exponent cannot
become an accepted integer/version. `parseStrictJSON` still returns ordinary
JSON values; use the generated raw decoder rather than parsing first and
casting to a DTO.

## 7. Compound pages, drawers and workspace slots

The [acceptance application](../../../ui/examples/application.go) declares
`access.members.index` with `rows`, `query` and `summary` model slots, a
`SummaryRegion` stat widget and an edit action whose destination is
`PageTarget{Page: "access.members.edit", Surface: ui.DrawerSurface}`. The
destination is an existing form description with its own route and policy;
it is not embedded module JSX or an unchecked component name.

The editor contract is a `PageFamily` plugin with versioned options and
typed `document.save` / `document.publish` slots. Its fixture deliberately
omits `MinimumSchema`: although the declared default is V1, named slots make
the effective minimum V2. Both Go and generated decoding enforce that
capability requirement for default and explicit minimum declarations.
Module actions use `ActionSpec.Slot` to bind those slots; request controls use `controls.named`. Compilation checks accepted
action types, scopes, routes and ownership. A plugin consumes the authorized
named controls, not executable callbacks embedded in the schema.

These fixtures demonstrate representable contracts and validation paths.
They do not claim that a production drawer, rich editor, list renderer or
every classified workspace interaction has been rendered in phase 1.

## 8. Genuine prerelease version adaptation

[`ui/version.go`](../../../ui/version.go) implements two **prerelease** wire
majors. There was no released predecessor UI protocol; V1 is an intentionally
different compatibility fixture, not a historical production-release claim.

V1 uses `schemaId`, `schemaVersion`, `contract`, `dependencies`, `bindings`
and `definition`. V2 uses `ref`, `kitContract`, `dependencies`, `modelSlots`
and `page`. `Registry.DecodeSchema` and generated `decodePageSchema` decode
the actual old shape into the common `PageSchema` representation while
retaining its negotiated version and identity. Generated
`encodePageSchema` emits the corresponding original wire shape. The
[generated adapter source](../../../ui/codegen/schema_adapter.go) is part of
generation, not a hand-maintained client type table.

V1 cannot represent list accessories, drawer destinations or named workspace
action slots. Any selected dependency with named slots requires V2, even
when the plugin omits `MinimumSchema` or declares V1. Such pages require V2;
negotiation returns an error if the client offers only an unrepresentable
version. Unsupported versions,
unselected/incompatible plugin contracts and malformed legacy envelopes
reject explicitly. Required capabilities are never dropped to manufacture
compatibility. The response envelope keeps its four fields and references
the negotiated schema; version-specific control capabilities are validated
too. The round trip covers current/prior schemas where representable, not
just a numeric version predicate.

## 9. Local gates and review handoff

Use the Go version declared by Core's `go.mod` (currently Go 1.26.11) and the
pinned Node verification lockfile. From the repository root, regeneration
and drift verification are separate actions:

```sh
go generate ./ui/examples
go run ./ui/examples/cmd/generate -check
go test ./ui/... ./uihttp ./module
go vet ./ui/... ./uihttp ./module
```

Review generated diffs before committing them. The committed output must
also pass `-check` in a fresh checkout without regeneration repairing drift.
Then run the client gates and compile the executable round-trip fixture:

```sh
(
  cd ui/verification
  npm ci --ignore-scripts
  npm run typecheck
  npm run typecheck:app
  npm test
  node node_modules/typescript/bin/tsc -p tsconfig.roundtrip.json
  node roundtrip.cjs
)
go run ./ui/examples/cmd/roundtrip ui/verification/build/roundtrip.json
```

The `typecheck:app` gate extends the actual installer `stubs/tsconfig.json`
for the production runtime and generated wire consumer, without automatic
Node/test ambient types. It preserves the app's ES2020 target and catches
compatibility differences that the stricter ES2022 test harness can miss.

The [Node round-trip driver](../../../ui/verification/roundtrip.cjs) decodes
and re-encodes the generated fixtures; the
[Go verifier](../../../ui/examples/cmd/roundtrip/main.go) validates the
returned responses against the compiled page and generated concrete structs,
and compares complete data and normalized current/prior schemas. This is
stronger than checking that a generator produced a file or that TypeScript
compiled one interface.

The consolidated branch gate is added at
`.github/scripts/verify-ui-contract.sh`; use its final checked-in invocation
for CI and the combined review. The commands above document the underlying
generation, drift, type, runtime and round-trip checks. The final handoff
must also report the broader Core checks required by the branch workflow.

Review evidence should map each plan item to its test result: neutral
startup validation, concrete wire generation, separate plugin aggregation,
compound/drawer and named-slot contracts, actual route/policy integration,
authorization before 304, atomic Inertia behavior, genuine prior-shape
adaptation, and stale identity/tenant/session or older-controls rejection.
Relevant sources include [neutral response tests](../../../ui/response_test.go),
[registry tests](../../../ui/registry_test.go),
[HTTP adapter tests](../../../uihttp/adapter_test.go),
[generated contract tests](../../../ui/examples/generated/contract.test.ts),
and [client lifecycle tests](../../../resources/js/lib/ui/transport.test.ts).

Report actual pass/fail and limitations with the pushed branch SHA. Keep the
[phase 0 evidence](../phase0/README.md) as historical evidence; do not use it
as a substitute for these current gates. Stop at the phase 1 review boundary
without merging Core main or beginning phase 2/package conversion.
