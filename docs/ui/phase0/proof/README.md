# Reproducing the phase 0 experiments

These are isolated, synthetic experiments for design approval. They are not the production Core API, a new UI-kit release, an application migration, or a replacement Testbench. They import no Core production code and contain no application data or credentials.

## Inputs and tools

- Go 1.26.11, `GOWORK=off`; the server uses Core's SQLite driver version `github.com/ncruces/go-sqlite3 v0.25.0`.
- Node 22 or newer; the measured environment and exact browser version are recorded in `../evidence/results.json`. The recorded run uses Node 24.
- `browser/package-lock.json` pins React 19.3.1, Inertia 3.11.0, Vite 6.4.6, Tailwind 4.3.5, and the tested Radix versions. This mirrors the existing testbench's resolved React/Inertia versions; it does not update Core.
- `browser/input/tokens.source.json` is an attributed snapshot of Core's canonical tokens. `scripts/tokens.mjs` generates the proof bridge, aliases and bounded virtual-row spacing rules. `input/token-mapping.json` records the source SHA-256 and role mappings.

## Build

From this directory, with the pinned Go toolchain on PATH:

```sh
cd contract
gofmt -w .
GOWORK=off GOTOOLCHAIN=local go test -count=1 ./...
GOWORK=off GOTOOLCHAIN=local go vet ./...
GOWORK=off GOTOOLCHAIN=local go run ./cmd/fixtures -benchmark > benchmark-schema.json
GOWORK=off GOTOOLCHAIN=local go run ./cmd/fixtures > examples.json
cd ../browser
npm ci
npm run build
node scripts/tokens.mjs --check
cd ../server
GOWORK=off GOTOOLCHAIN=local go build -o phase0-server .
GOMAXPROCS=2 ./phase0-server
```

The foreground server creates a new synthetic SQLite database if one is absent. It seeds **1,000,000 rows for organization 1 and one isolation record for organization 2**, then listens on `127.0.0.1:4389`. Keep it running in that terminal. A partially initialized nonempty fixture is refused rather than silently rewritten. Its database, binary and dependencies are ignored by Git.

In a second terminal, from `proof/browser`:

```sh
npm run verify
```

For another loopback port, pass `-addr 127.0.0.1:<port>` to the server and set `PHASE0_BASE_URL=http://127.0.0.1:<port>` for verification. The recorded run uses an available ephemeral loopback port to avoid other development lanes. Chromium must be installed for the pinned Playwright version. The run used the already installed browser; if needed on another machine, install it with the project's approved Playwright setup.

The verifier writes raw timing samples, checks and screenshots to `../evidence` (relative to this directory). It exits nonzero on a selected-candidate proof failure. The unmodified Radix candidate has a separate result and does not get silently counted as the selected adapter.

The final recorded run was in an isolated workspace after the remote host became unavailable. Chromium was supplied by the pinned npm distribution `@sparticuz/chromium@158.0.0` (actual Chromium 158.0.8127.0), using its executable only and normal Playwright launch defaults. **The distributor's suggested flags were not used**, because some disable web security. `PHASE0_CHROMIUM_EXECUTABLE` selects an existing compatible binary; `PHASE0_BROWSER_DISTRIBUTION` records its provenance. The original remote run used the project's installed browser. These environments are recorded separately and their timing samples are not mixed.

Some execution environments give each command its own process/network namespace. In that case, start the server and verifier as children of one process; an independently started server will not be reachable from another command. The [isolated runner](browser/scripts/run-isolated.mjs) does this and cleans up its own server. In a normal terminal, the two-terminal instructions above remain sufficient.

From `proof/browser`, `npm run verify:isolated` uses an existing Playwright browser. `npm run smoke:isolated` checks only bootstrap. If using the recorded alternative distribution, install `@sparticuz/chromium@158.0.0` in a separate tool directory and set `PHASE0_BROWSER_MODULE` to its absolute `build/index.js` path; the runner extracts its executable without adopting its launch flags. Set `PHASE0_BROWSER_DISTRIBUTION` to identify that pinned package in the evidence. This is an optional test-browser dependency, not part of the UI bundle. `PHASE0_PROOF_ADDR` selects another loopback port, and `PHASE0_STARTUP_TIMEOUT_MS` can allow more time for initial fixture seeding.

## What is equivalent

Both list variants use the same Go handler and SQL path, organization filter, status distribution, allowlisted projection, keyset cursor, 50-row response, pagination controls, row virtualization, selection behavior, typography and styles. The database reads at most 51 rows to determine whether another page exists, then returns at most 50. The bounded DOM renders no more than 20 record rows at once, including overscan. Both pages stream the same export path.

The handwritten comparison spells out its three cells and headings. The described comparison reads the actual generated `PageSchema`, dispatches registered column types and consumes status option meanings. Both use `DataResponse` with a typed row DTO, `ListData.pagination`, an atomic controls snapshot and `fieldErrors`. The proof has no authenticated principal or record mutation, so controls are intentionally empty. Its synthetic integer IDs fit safely in JavaScript; production action keys are proposed as opaque strings.

The schema is serialized before the HTTP listener starts. Its independent ETag supports a real conditional 304. Inertia partial reload asks only for the `data` prop; that prop includes the complete per-request data-and-controls envelope. Full Inertia revisits advertise the cached definition ETag and omit a matching definition. The cache is memory-only in this proof. A production adapter must reauthorize schema access before 304 and handle permission/schema changes; this experiment does not prove those application behaviors.

## Measurements

The thresholds in `../WORK-PLAN.md` were recorded before timing. Server samples alternate variants, warm each path first and report both initial definition delivery and cached data-only responses. `Server-Timing` includes query, JSON encoding and optional gzip, ending before network write. Raw samples and p95/max statistics are retained.

Browser samples use independent cold Chromium contexts, alternate order and run serially. Operational interactive time runs from navigation start until the table is mounted, handlers are attached and two animation frames have elapsed. It is not Lighthouse TTI. Selection latency verifies the controlled row and selection-count update, then records the next painted-frame boundary. Initial JS bytes come from the actual gzip `Content-Length` of every initially loaded script, including vendor and route chunks; normalized Node gzip artifact sizes are also recorded for comparison. The server precompresses static assets once at startup.

This is a closed-loop local comparison, not a production capacity test. It does not establish Goravel adapter overhead, multi-user queuing, internet/device performance, all page kinds, permission revocation or the cost of a fully implemented workspace shell. The shared host's CPU, memory, load and browser version are recorded. Fixture totals are predetermined; production filtered-count and cache-invalidation cost was not benchmarked. Those limits apply to the conclusion even when every experiment passes.

## Token and CSP proof

The same canonical tokens feed CSS Modules and compiled Tailwind utilities. The Tailwind route changes the primary control to token-backed utilities; fields and dialog remain shared kit parts. This proves token utility/CSP compatibility, not two complete independently implemented design systems. It does not run Tailwind in the browser or inject runtime style sheets.

The selected dialog adapter uses the browser's native modal primitive inside a kit-owned part, with accessible title/description, focus, Escape and return focus. Radix Label is tested in the selected paths. The separate Radix candidate exercises the unmodified Radix Checkbox and Dialog/Overlay/Portal stack. Its CSP violations and style injection are measured both while open and after cleanup; do not generalize a Label pass to all Radix primitives.

Both selected paths are checked in light/dark and Studio/Indigo, with comfortable density, reduced motion, field error association, keyboard dismissal, focus restoration, a narrow viewport and axe. A negative probe verifies that the actual response policy blocks injected inline scripts and style elements. All CSS, utility classes and token interpretation live in `src/kit` or the generated bridge. `src/plugins/amount.tsx` contributes a field using only kit parts and typed business options, with no styles or raw DOM. The handwritten list is explicitly a comparison baseline and is not a proposed module pattern.

## Scope still requiring application integration

The [separate codegen proof](codegen/README.md) verifies a concrete typed wire adapter and phone plugin, and retains a failed direct-generic probe. Full production plugin aggregation, future schema adapters, scoped authorization and CSRF, compound-page drawers, all field/filter/action types, translated copy and seven workspace plugins remain implementation work after owner approval. Passing a narrow fixture never declares those capabilities built.
