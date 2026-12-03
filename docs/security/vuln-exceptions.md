# Temporary vulnerability exceptions

Reviewed: **2026-12-03**. Original owner authority: [P-A continuation decisions](../architecture/owner-decisions.md#p-a-continuation-decisions-2026-12-01), merged in core commit `0d24c2db5d14e48baaf099a8385d478d9d7f61c0`.

**Renewal authority:** the owner's current **C3 task 2** instruction explicitly authorizes renewing each existing exception with fresh evidence and a new expiry. This review records that authorization for the same six exact scopes below, through **2026-12-17 00:00 UTC**. It changes no dependency versions and does not broaden the exception scope.

These exceptions accept known vulnerabilities that cannot be fixed while the published, unmodified Goravel modules remain exactly **v1.18.0**. They do not declare the affected code safe or unreachable. No framework fork, source replacement, `replace` directive, advisory wildcard or module-wide exemption is authorized.

Every exception expires at **2026-12-17 00:00 UTC**. CI must fail from that instant. Remove an exception as soon as its exact finding disappears; a further expiry extension or a framework migration requires a new owner decision. A new advisory, module or version is outside this list.

The [3 December immutable evidence index](https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/README.md) preserves the fresh module graphs, compiler outcomes, compatible builds and source scan. These commands ran against core [`b4e0f9184d61c16f4230e10aceffd40baeadd4eb`](https://github.com/gorazana/core/tree/b4e0f9184d61c16f4230e10aceffd40baeadd4eb), tree `e0fe03e5dceb1a21faeb1c97f4c9bf9abeb2d168`, with Go **1.26.11** and `govulncheck` **v1.10.0**. The source scan and compatible builds began with a clean tracked checkout. [Source identity](https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/accepted-source.json) and command status files record the exact commit and module hashes; these results do not claim a later security integration head was tested.

The [1 December evidence index](https://github.com/gorazana/records/blob/5f781c5192eef7a5ce539e61e86bbfaf46b3a24e/core/architecture/phase-a/security-2026-12-01/README.md) remains historical evidence for the original dependency update, telemetry tests and HTTP endpoint probes. Those earlier commands ran against core `df67fb79977a2df5be03bb57c117822d227dd3f0` with archived modified module files. The 304 telemetry test/subtest pass events and endpoint probes were **not rerun** for this renewal.

## Compatible dependency updates

This review leaves the compatible graph unchanged. Go remains exactly **1.26.11**, and all seven Goravel modules remain **v1.18.0**. The 1 December update advanced OTel tracing and metrics APIs, SDKs and exporters from **v1.44.0 to v1.46.0**; the logging API, SDK and exporters remain **v0.20.0**. It advanced pgx from **v5.7.2 to v5.9.2**, gRPC to **v1.83.2** and `golang.org/x/net` to **v0.62.0**. The [fresh compatible graph and pin record](https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/compatible-pins.json) confirms those source inputs, all seven Goravel pins and zero main-module replacements.

The fresh source scan does not report [GO-2026-6505](https://pkg.go.dev/vuln/GO-2026-6505), [GO-2026-6443](https://pkg.go.dev/vuln/GO-2026-6443), [GO-2026-6866](https://pkg.go.dev/vuln/GO-2026-6866) or [GO-2026-6860](https://pkg.go.dev/vuln/GO-2026-6860). The remaining four advisories produce the same six exact module/version scopes:

| Advisory | Exact module | Version | Highest finding level | First fixed version |
| --- | --- | --- | --- | --- |
| GO-2026-6508 | `go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc` | v0.20.0 | Symbol | v0.21.0 |
| GO-2026-6615 | `go.opentelemetry.io/otel/sdk/log` | v0.20.0 | Symbol | v0.21.0 |
| GO-2026-6974 | `go.opentelemetry.io/otel/sdk` | v1.46.0 | Symbol | v1.47.0 |
| GO-2026-6974 | `go.opentelemetry.io/otel/sdk/log` | v0.20.0 | Module | v1.47.0 |
| GO-2026-6974 | `go.opentelemetry.io/otel/trace` | v1.46.0 | Symbol | v1.47.0 |
| GO-2026-6975 | `go.opentelemetry.io/otel` | v1.46.0 | Package | v1.47.0 |

The [fresh raw stream](https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/govulncheck.json) contains **6 module, 13 package and 32 symbol findings**. Multiple findings can belong to one exact scope. The gate checks every finding, including module-only scopes. The plain report groups these as three called advisories and one additional advisory in imported packages; that grouping must not hide the module-only `sdk/log` scope for GO-2026-6974. Finding level records the scanner's result, rather than an independently demonstrated exploit in a deployed application.

## Compile evidence

On 3 December, two isolated alternate module graphs were resolved using external copies of `go.mod` and `go.sum`, without changing Goravel source or the committed compatible graph:

1. The fully patched OTel generation (`otel`, tracing/metrics APIs and SDKs, `log` and `sdk/log` v1.47.0, logging exporters v0.23.0) resolves successfully, but `go build github.com/goravel/framework/telemetry/instrumentation/log` fails.
2. The minimum fixes for GO-2026-6508 and GO-2026-6615 (`log`, `sdk/log` and `otlploggrpc` v0.21.0, retaining the compatible tracing/metrics generation) also resolve successfully and fail the same build.

The [minimum graph pin record](https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/minimum-fixed-log-pins.json) and [full graph pin record](https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/full-otel-pins.json) confirm Go 1.26.11, all seven Goravel modules at v1.18.0 and zero main-module `replace` directives. The [framework source identity record](https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/goravel-source-identity.json) verifies the cached mapper, handler and telemetry logger files against the upstream v1.18.0 GitHub blob identities obtained during preflight.

Both compiler failures report removed APIs from the immutable framework source:

```text
telemetry/instrumentation/log/mapper.go:41:29: undefined: otellog.Value
telemetry/instrumentation/log/handler.go:72:25: undefined: otellog.StringValue
telemetry/instrumentation/log/handler.go:77:26: undefined: otellog.KeyValue
telemetry/instrumentation/log/handler.go:80:33: undefined: otellog.String
```

The [Goravel mapper](https://github.com/goravel/framework/blob/v1.18.0/telemetry/instrumentation/log/mapper.go) and [handler](https://github.com/goravel/framework/blob/v1.18.0/telemetry/instrumentation/log/handler.go) call these APIs directly. The first fixed logging exporter and SDK v0.21.0 require log v0.21.0. SDK v1.47.0 and trace v1.47.0 require root OTel v1.47.0, whose module graph requires log v1.47.0. Independently raising the tracing SDK to the fixed version therefore also selects the incompatible logging API. The exact upstream module manifests are recorded per exception below.

The fresh evidence includes [full graph resolution output](https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/full-otel-get.stderr), [its successful status](https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/full-otel-get.status.json), [full graph compiler failure](https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/full-otel-build.stderr), [minimum fixed graph resolution output](https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/minimum-fixed-log-get.stderr), [its successful status](https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/minimum-fixed-log-get.status.json), [minimum fixed graph compiler failure](https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/minimum-fixed-log-build.stderr), and adjacent build status files. Each graph resolves with exit 0 and then fails compilation with exit 1 on the removed symbols. These are compiler incompatibilities after successful resolution.

## Verification

### Fresh C3 review, 3 December 2026

The exact source and toolchain identities are preserved in the [handoff manifest](https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/handoff-manifest.json) and [toolchain record](https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/toolchain.json).

| Check | Result |
| --- | --- |
| Compatible selected modules and full module graph | PASS, exit 0; seven Goravel modules pinned at v1.18.0, no replacements |
| Minimum fixed logging graph resolution / instrumentation build | Resolution PASS, exit 0; compiler incompatibility, exit 1 |
| Full patched OTel graph resolution / instrumentation build | Resolution PASS, exit 0; compiler incompatibility, exit 1 |
| Build immutable Goravel log instrumentation on the compatible graph | PASS, exit 0 |
| Compatible `go build ./...` | PASS, exit 0, without a VCS-stamping override |
| `govulncheck -json -scan=symbol -mode=source ./...` | Completed, exit 0; the same six exact finding scopes remain |
| Convert that same JSON with `govulncheck -mode=convert -show=verbose,traces` | Exit 3; known vulnerabilities remain as listed |
| Evaluate the captured stream with its actual scanner exit against the existing exact policy | PASS; no unlisted or unused exceptions |

The [raw scan](https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/govulncheck.json) is byte-identical to captured scanner stdout. The [converted full report](https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/govulncheck.txt) was generated from that same JSON; no second source scan was run. Their exit codes are in the adjacent status files. The database timestamp reported by the fresh scan is **2026-11-24T15:56:00Z**. JSON-mode exit 0 means analysis completed; it does not mean the vulnerabilities are fixed. The [captured-stream policy evaluation](https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/exception-gate-evaluation.json) records the original policy and scanner hashes.

Core `go.mod` and `go.sum` were unchanged before and after every captured command. Their SHA-256 values remain `2af8f1b601ba5f126d760109738775650b4c72027d9f468f86423fb94c8c7640` and `5c18b052f9892354e7039512ec4bda9402a31a810506f19efcdd436b0bd83cad`, respectively, matching the 1 December compatible inputs. This review advances no Goravel module and introduces no replacement. The scan covers the root module's `./...` packages; separate nested fixture modules and generated Wails application graphs are outside that scan. Core test-suite and CI acceptance belong to the relevant Core PRs.

### Historical prerequisite verification, 1 December 2026

These preserved results belong to the earlier source `df67fb79977a2df5be03bb57c117822d227dd3f0` and were not rerun on 3 December:

| Check | Historical result |
| --- | --- |
| `go mod tidy` on the compatible graph | PASS, exit 0 |
| Build immutable Goravel log instrumentation | PASS, exit 0 |
| `go build -buildvcs=false ./...` | PASS, exit 0 |
| All five `github.com/goravel/framework/telemetry/...` packages | PASS, 304 test/subtest pass events, exit 0 |
| Source scan `govulncheck -json ./...` | Completed, exit 0; six exact finding scopes remained |
| Convert that JSON with `govulncheck -mode=convert -show=verbose,traces` | Exit 3; known vulnerabilities remained |

For that earlier isolated worktree, `-buildvcs=false` was necessary to obtain a successful build after its VCS-stamping failure. No repository build default was changed. Upstream telemetry tests used a copied module file with the same `go.mod` bytes, allowing test-only checksums in the external copy. The host's `OTEL_RESOURCE_ATTRIBUTES`, `OTEL_TRACES_SAMPLER` and `OTEL_TRACES_SAMPLER_ARG` were removed only from that subprocess because they changed expected resource values and sampled away 99% of test spans. The historical archive preserves all [non-output test result events](https://github.com/gorazana/records/blob/5f781c5192eef7a5ce539e61e86bbfaf46b3a24e/core/architecture/phase-a/security-2026-12-01/telemetry-tests-clean-env.results.jsonl) from the passing run and its original full-log hash. Host resource output and inherited environment values are excluded from the public record; no upstream tests or source were modified.

## HTTP exporter compatibility

The historical 1 December tracing/metrics exporter comparison shows how `WithEndpointURL` treats a scheme-bearing URL with no path. Its localhost probe sent real trace and metric payloads before and after the update; the probe was not rerun for this renewal:

| Endpoint form | v1.44.0 request path | v1.46.0 request path |
| --- | --- | --- |
| Bare `host:port`, with transport security configured separately | `/v1/traces` or `/v1/metrics` | Unchanged |
| `http://host:port` with no path | `/v1/traces` or `/v1/metrics` | `/` |
| Explicit `/v1/traces` or `/v1/metrics` URL | Explicit path | Unchanged |
| Explicit custom path | Custom path | Unchanged |
| Explicit `/` URL | `/` | Unchanged |

[Goravel v1.18.0 forwards scheme-bearing endpoints to `WithEndpointURL`](https://github.com/goravel/framework/blob/v1.18.0/telemetry/otlp.go). Applications that opt into its HTTP tracing or metrics exporters should use explicit signal paths, such as `https://collector.example/v1/traces` and `https://collector.example/v1/metrics`, to preserve their previous destination. Bare-host configurations continue to use the default signal paths. Core's generated logging configuration does not register the telemetry provider, so its default file logging configuration is unchanged. The comparison is an SDK runtime probe combined with the immutable Goravel forwarding source; it is not a full application deployment test.

Evidence: [probe source](https://github.com/gorazana/records/blob/5f781c5192eef7a5ce539e61e86bbfaf46b3a24e/core/architecture/phase-a/security-2026-12-01/endpoint_probe.go), [before results](https://github.com/gorazana/records/blob/5f781c5192eef7a5ce539e61e86bbfaf46b3a24e/core/architecture/phase-a/security-2026-12-01/endpoint-before.log), [after results](https://github.com/gorazana/records/blob/5f781c5192eef7a5ce539e61e86bbfaf46b3a24e/core/architecture/phase-a/security-2026-12-01/endpoint-after.log) and their adjacent module/status files. Both probes exited 0. No Goravel source or core public API was changed to restore the old pathless behavior.

## Machine-readable exceptions

The gate must match the exact `(id, module, version)` tuple, validate the expiry and reject unused exceptions. C3 task 2 renews only these same six scopes through 2026-12-17 00:00 UTC, using the fresh evidence above. The reasons record the exact-pin incompatibility rather than a blanket waiver for OpenTelemetry.

<!-- govulncheck-exceptions:start -->
```json
{
  "schema_version": 1,
  "exceptions": [
    {
      "id": "GO-2026-6508",
      "module": "go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc",
      "version": "v0.20.0",
      "reason": "Unfixable under the immutable Goravel v1.18.0 pin, re-reviewed on 2026-12-03 at Core b4e0f9184d61c16f4230e10aceffd40baeadd4eb. The first fixed exporter, v0.21.0, requires log and sdk/log v0.21.0. The fresh minimum-fixed graph resolves successfully, then Goravel mapper.go and handler.go fail to compile because the logging API removes Value, KeyValue, StringValue and String. The fresh source scan reports symbol-level findings for this exact scope. This accepts the known finding on proven compile-conflict evidence; it does not claim unreachability.",
      "expires": "2026-12-17",
      "evidence": [
        "https://pkg.go.dev/vuln/GO-2026-6508",
        "https://proxy.golang.org/go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc/@v/v0.21.0.mod",
        "https://github.com/goravel/framework/blob/v1.18.0/telemetry/instrumentation/log/handler.go",
        "docs/security/vuln-exceptions.md#compile-evidence",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/minimum-fixed-log-get.status.json",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/minimum-fixed-log-build.stderr",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/minimum-fixed-log-build.status.json",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/minimum-fixed-log-pins.json",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/govulncheck.json"
      ]
    },
    {
      "id": "GO-2026-6615",
      "module": "go.opentelemetry.io/otel/sdk/log",
      "version": "v0.20.0",
      "reason": "Unfixable under the immutable Goravel v1.18.0 pin, re-reviewed on 2026-12-03 at Core b4e0f9184d61c16f4230e10aceffd40baeadd4eb. The first fixed sdk/log, v0.21.0, requires log v0.21.0. The fresh minimum-fixed graph resolves successfully, then Goravel mapper.go and handler.go fail to compile because the logging API removes Value, KeyValue, StringValue and String. The fresh source scan reports symbol-level findings for this exact scope. This accepts the known finding on proven compile-conflict evidence; it does not claim unreachability.",
      "expires": "2026-12-17",
      "evidence": [
        "https://pkg.go.dev/vuln/GO-2026-6615",
        "https://proxy.golang.org/go.opentelemetry.io/otel/sdk/log/@v/v0.21.0.mod",
        "https://github.com/goravel/framework/blob/v1.18.0/telemetry/instrumentation/log/mapper.go",
        "docs/security/vuln-exceptions.md#compile-evidence",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/minimum-fixed-log-get.status.json",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/minimum-fixed-log-build.stderr",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/minimum-fixed-log-build.status.json",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/minimum-fixed-log-pins.json",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/govulncheck.json"
      ]
    },
    {
      "id": "GO-2026-6974",
      "module": "go.opentelemetry.io/otel/sdk",
      "version": "v1.46.0",
      "reason": "Unfixable under the immutable Goravel v1.18.0 pin, re-reviewed on 2026-12-03 at Core b4e0f9184d61c16f4230e10aceffd40baeadd4eb. Fixed SDK v1.47.0 requires otel and log v1.47.0. The fresh fully patched graph resolves successfully, then Goravel mapper.go and handler.go fail to compile because that logging API removes Value, KeyValue, StringValue and String. Keeping sdk v1.46.0 independently fixes GO-2026-6505. The fresh source scan reports symbol-level findings for this exact scope; acceptance is based on the compile conflict, not unreachability.",
      "expires": "2026-12-17",
      "evidence": [
        "https://pkg.go.dev/vuln/GO-2026-6974",
        "https://proxy.golang.org/go.opentelemetry.io/otel/sdk/@v/v1.47.0.mod",
        "https://proxy.golang.org/go.opentelemetry.io/otel/@v/v1.47.0.mod",
        "https://github.com/goravel/framework/blob/v1.18.0/telemetry/instrumentation/log/mapper.go",
        "docs/security/vuln-exceptions.md#compile-evidence",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/full-otel-get.status.json",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/full-otel-build.stderr",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/full-otel-build.status.json",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/full-otel-pins.json",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/govulncheck.json"
      ]
    },
    {
      "id": "GO-2026-6974",
      "module": "go.opentelemetry.io/otel/sdk/log",
      "version": "v0.20.0",
      "reason": "Unfixable under the immutable Goravel v1.18.0 pin, re-reviewed on 2026-12-03 at Core b4e0f9184d61c16f4230e10aceffd40baeadd4eb. The first fixed sdk/log for this advisory is v1.47.0 and requires log v1.47.0. The fresh fully patched graph resolves successfully, then the removed Value, KeyValue, StringValue and String APIs prevent Goravel mapper.go and handler.go from compiling. The fresh source scan emits a module-only finding for this exact scope. Its exception is based on the compile conflict, not a claim that consumers cannot reach it.",
      "expires": "2026-12-17",
      "evidence": [
        "https://pkg.go.dev/vuln/GO-2026-6974",
        "https://proxy.golang.org/go.opentelemetry.io/otel/sdk/log/@v/v1.47.0.mod",
        "https://github.com/goravel/framework/blob/v1.18.0/telemetry/instrumentation/log/handler.go",
        "docs/security/vuln-exceptions.md#compile-evidence",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/full-otel-get.status.json",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/full-otel-build.stderr",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/full-otel-build.status.json",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/full-otel-pins.json",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/govulncheck.json"
      ]
    },
    {
      "id": "GO-2026-6974",
      "module": "go.opentelemetry.io/otel/trace",
      "version": "v1.46.0",
      "reason": "Unfixable under the immutable Goravel v1.18.0 pin, re-reviewed on 2026-12-03 at Core b4e0f9184d61c16f4230e10aceffd40baeadd4eb. Fixed trace v1.47.0 requires otel v1.47.0, which requires log v1.47.0. Go module selection cannot retain log v0.20.0 alongside those requirements without a forbidden source replacement. The fresh fully patched graph resolves successfully, then Goravel mapper.go and handler.go fail to compile on removed Value, KeyValue, StringValue and String APIs. The fresh source scan reports symbol-level findings for this exact scope; acceptance is based on the compile conflict, not unreachability.",
      "expires": "2026-12-17",
      "evidence": [
        "https://pkg.go.dev/vuln/GO-2026-6974",
        "https://proxy.golang.org/go.opentelemetry.io/otel/trace/@v/v1.47.0.mod",
        "https://proxy.golang.org/go.opentelemetry.io/otel/@v/v1.47.0.mod",
        "https://github.com/goravel/framework/blob/v1.18.0/telemetry/instrumentation/log/mapper.go",
        "docs/security/vuln-exceptions.md#compile-evidence",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/full-otel-get.status.json",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/full-otel-build.stderr",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/full-otel-build.status.json",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/full-otel-pins.json",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/govulncheck.json"
      ]
    },
    {
      "id": "GO-2026-6975",
      "module": "go.opentelemetry.io/otel",
      "version": "v1.46.0",
      "reason": "Unfixable under the immutable Goravel v1.18.0 pin, re-reviewed on 2026-12-03 at Core b4e0f9184d61c16f4230e10aceffd40baeadd4eb. Fixed otel v1.47.0 requires log v1.47.0. The fresh fully patched graph resolves successfully, then the removed Value, KeyValue, StringValue and String APIs prevent Goravel mapper.go and handler.go from compiling. The fresh source scan finds affected imported packages but no called vulnerable symbol for this advisory. The exception rests on the proven compile conflict, not an unreachability claim.",
      "expires": "2026-12-17",
      "evidence": [
        "https://pkg.go.dev/vuln/GO-2026-6975",
        "https://proxy.golang.org/go.opentelemetry.io/otel/@v/v1.47.0.mod",
        "https://github.com/goravel/framework/blob/v1.18.0/telemetry/instrumentation/log/handler.go",
        "docs/security/vuln-exceptions.md#compile-evidence",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/full-otel-get.status.json",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/full-otel-build.stderr",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/full-otel-build.status.json",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/full-otel-pins.json",
        "https://github.com/gorazana/records/blob/0406308f4b6878ffa2ee01b3a3f42233cb3580f9/core/architecture/phase-a/security-2026-12-03/govulncheck.json"
      ]
    }
  ]
}
```
<!-- govulncheck-exceptions:end -->
