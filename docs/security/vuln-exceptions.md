# Temporary vulnerability exceptions

Reviewed: 2026-12-01. Owner authority: [P-A continuation decisions](../architecture/owner-decisions.md#p-a-continuation-decisions-2026-12-01), merged in core commit `0d24c2db5d14e48baaf099a8385d478d9d7f61c0`.

These exceptions accept known vulnerabilities that cannot be fixed while the published, unmodified Goravel modules remain exactly **v1.18.0**. They do not declare the affected code safe or unreachable. No framework fork, source replacement, `replace` directive, advisory wildcard or module-wide exemption is authorized.

Every exception expires at **2026-12-15 00:00 UTC**. CI must fail from that instant. Remove an exception as soon as its exact finding disappears; an expiry extension or a framework migration requires a new owner decision. A new advisory, module or version is outside this list.

The [immutable evidence index](https://github.com/gorazana/records/blob/5f781c5192eef7a5ce539e61e86bbfaf46b3a24e/core/architecture/phase-a/security-2026-12-01/README.md) preserves the exact module graphs, compiler outcomes, scan, endpoint probes and telemetry result events used below. Those prerequisite commands ran against core `df67fb79977a2df5be03bb57c117822d227dd3f0` with the archived modified module files; the records do not claim a later integration head was tested.

## Compatible dependency updates

Go remains exactly **1.26.11**. All seven Goravel modules remain **v1.18.0**. OTel tracing and metrics APIs, SDKs and exporters advance from **v1.44.0 to v1.46.0**; the logging API, SDK and exporters remain **v0.20.0**. pgx advances from **v5.7.2 to v5.9.2**, gRPC to **v1.83.2** and `golang.org/x/net` to **v0.62.0**. Their required transitive updates are recorded in `go.mod` and `go.sum`.

The completed source scan no longer reports [GO-2026-6505](https://pkg.go.dev/vuln/GO-2026-6505), [GO-2026-6443](https://pkg.go.dev/vuln/GO-2026-6443), [GO-2026-6866](https://pkg.go.dev/vuln/GO-2026-6866) or [GO-2026-6860](https://pkg.go.dev/vuln/GO-2026-6860). The remaining four advisories produce six exact module/version scopes:

| Advisory | Exact module | Version | Highest finding level | First fixed version |
| --- | --- | --- | --- | --- |
| GO-2026-6508 | `go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc` | v0.20.0 | Symbol | v0.21.0 |
| GO-2026-6615 | `go.opentelemetry.io/otel/sdk/log` | v0.20.0 | Symbol | v0.21.0 |
| GO-2026-6974 | `go.opentelemetry.io/otel/sdk` | v1.46.0 | Symbol | v1.47.0 |
| GO-2026-6974 | `go.opentelemetry.io/otel/sdk/log` | v0.20.0 | Module | v1.47.0 |
| GO-2026-6974 | `go.opentelemetry.io/otel/trace` | v1.46.0 | Symbol | v1.47.0 |
| GO-2026-6975 | `go.opentelemetry.io/otel` | v1.46.0 | Package | v1.47.0 |

The raw stream contains **6 module, 13 package and 32 symbol findings**. Multiple findings can belong to one exact scope. The gate checks every finding, including module-only scopes. The plain report groups these as three called advisories and one additional advisory in imported packages; that grouping must not hide the module-only `sdk/log` scope for GO-2026-6974.

## Compile evidence

Two isolated alternate module graphs were resolved without changing Goravel source or the committed compatible graph:

1. The fully patched OTel generation (`otel`, `sdk`, `trace`, `log` and `sdk/log` v1.47.0, logging exporters v0.23.0) resolves successfully, but `go build github.com/goravel/framework/telemetry/instrumentation/log` fails.
2. The minimum fixes for GO-2026-6508 and GO-2026-6615 (`log`, `sdk/log` and `otlploggrpc` v0.21.0, retaining the compatible tracing/metrics generation) also resolve successfully and fail the same build.

Both failures report removed APIs from the immutable framework source:

```text
telemetry/instrumentation/log/mapper.go:41:29: undefined: otellog.Value
telemetry/instrumentation/log/handler.go:72:25: undefined: otellog.StringValue
telemetry/instrumentation/log/handler.go:77:26: undefined: otellog.KeyValue
telemetry/instrumentation/log/handler.go:80:33: undefined: otellog.String
```

The [Goravel mapper](https://github.com/goravel/framework/blob/v1.18.0/telemetry/instrumentation/log/mapper.go) and [handler](https://github.com/goravel/framework/blob/v1.18.0/telemetry/instrumentation/log/handler.go) call these APIs directly. SDK v1.47.0 and trace v1.47.0 require root OTel v1.47.0, whose module graph now requires log v1.47.0. Independently raising the tracing SDK to the fixed version therefore also selects the incompatible logging API. The exact upstream module manifests are recorded per exception below.

The preserved evidence includes [full graph resolution](https://github.com/gorazana/records/blob/5f781c5192eef7a5ce539e61e86bbfaf46b3a24e/core/architecture/phase-a/security-2026-12-01/full-otel-get.log), [full graph compiler failure](https://github.com/gorazana/records/blob/5f781c5192eef7a5ce539e61e86bbfaf46b3a24e/core/architecture/phase-a/security-2026-12-01/full-otel-log-build.log), [minimum fixed graph resolution](https://github.com/gorazana/records/blob/5f781c5192eef7a5ce539e61e86bbfaf46b3a24e/core/architecture/phase-a/security-2026-12-01/minimum-fixed-log-get.log), [minimum fixed graph compiler failure](https://github.com/gorazana/records/blob/5f781c5192eef7a5ce539e61e86bbfaf46b3a24e/core/architecture/phase-a/security-2026-12-01/minimum-fixed-log-build.stderr) and their adjacent command/status JSON files. These are compiler failures after successful resolution, not missing-checksum or disk-space failures.

## Verification

Local verification used the official checksum-verified Go 1.26.11 toolchain and `govulncheck` v1.10.0:

| Check | Result |
| --- | --- |
| `go mod tidy` on the compatible graph | PASS, exit 0 |
| Build immutable Goravel log instrumentation | PASS, exit 0 |
| `go build -buildvcs=false ./...` | PASS, exit 0 |
| All five `github.com/goravel/framework/telemetry/...` packages | PASS, 304 test/subtest pass events, exit 0 |
| Source scan `govulncheck -json ./...` | Completed, exit 0; six exact finding scopes remain |
| Convert that same JSON with `govulncheck -mode=convert -show=verbose,traces` | Exit 3; known vulnerabilities remain as listed |

`-buildvcs=false` was necessary only because this local isolated worktree cannot obtain VCS stamping through the environment's Git adapter. No repository build default was changed. Upstream telemetry tests ran against a copied module file with the same `go.mod` bytes, allowing test-only checksums in the external copy. The host's `OTEL_RESOURCE_ATTRIBUTES`, `OTEL_TRACES_SAMPLER` and `OTEL_TRACES_SAMPLER_ARG` were removed only from that subprocess because they changed the tests' expected resource values and sampled away 99% of test spans. The archive preserves all [non-output test result events](https://github.com/gorazana/records/blob/5f781c5192eef7a5ce539e61e86bbfaf46b3a24e/core/architecture/phase-a/security-2026-12-01/telemetry-tests-clean-env.results.jsonl) from the passing run and its original full-log hash. Host resource output and inherited environment values are excluded from the public record; no upstream tests or source were modified.

The [raw scan](https://github.com/gorazana/records/blob/5f781c5192eef7a5ce539e61e86bbfaf46b3a24e/core/architecture/phase-a/security-2026-12-01/govulncheck.json) and [converted full report](https://github.com/gorazana/records/blob/5f781c5192eef7a5ce539e61e86bbfaf46b3a24e/core/architecture/phase-a/security-2026-12-01/govulncheck.txt) have their exit codes recorded in the adjacent `.status.json` files. The plain report was converted from the captured JSON rather than produced by a second scan. Final integration still requires the normal core test and CI gates; these local results do not claim those later gates have passed.

## HTTP exporter compatibility

The patched tracing/metrics SDK changes how `WithEndpointURL` treats a scheme-bearing URL with no path. A localhost exporter probe sent real trace and metric payloads before and after the update:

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

The gate must match the exact `(id, module, version)` tuple, validate the expiry and reject unused exceptions. The reasons below record the exact-pin incompatibility rather than a blanket waiver for OpenTelemetry.

<!-- govulncheck-exceptions:start -->
```json
{
  "schema_version": 1,
  "exceptions": [
    {
      "id": "GO-2026-6508",
      "module": "go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc",
      "version": "v0.20.0",
      "reason": "Unfixable under the immutable Goravel v1.18.0 pin. The first fixed exporter, v0.21.0, requires log and sdk/log v0.21.0. log v0.21.0 removes the Value, KeyValue and StringValue APIs used by Goravel mapper.go and handler.go; the minimum-fixed-version build fails with undefined symbols. This accepts a known reachable finding, not an unreachability claim.",
      "expires": "2026-12-15",
      "evidence": [
        "https://pkg.go.dev/vuln/GO-2026-6508",
        "https://proxy.golang.org/go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc/@v/v0.21.0.mod",
        "https://github.com/goravel/framework/blob/v1.18.0/telemetry/instrumentation/log/handler.go",
        "docs/security/vuln-exceptions.md#compile-evidence",
        "https://github.com/gorazana/records/blob/5f781c5192eef7a5ce539e61e86bbfaf46b3a24e/core/architecture/phase-a/security-2026-12-01/minimum-fixed-log-build.stderr"
      ]
    },
    {
      "id": "GO-2026-6615",
      "module": "go.opentelemetry.io/otel/sdk/log",
      "version": "v0.20.0",
      "reason": "Unfixable under the immutable Goravel v1.18.0 pin. The first fixed sdk/log, v0.21.0, requires log v0.21.0, which removes the Value, KeyValue and StringValue APIs used by Goravel mapper.go and handler.go. The minimum-fixed-version build fails with undefined symbols. This accepts a known reachable finding, not an unreachability claim.",
      "expires": "2026-12-15",
      "evidence": [
        "https://pkg.go.dev/vuln/GO-2026-6615",
        "https://proxy.golang.org/go.opentelemetry.io/otel/sdk/log/@v/v0.21.0.mod",
        "https://github.com/goravel/framework/blob/v1.18.0/telemetry/instrumentation/log/mapper.go",
        "docs/security/vuln-exceptions.md#compile-evidence",
        "https://github.com/gorazana/records/blob/5f781c5192eef7a5ce539e61e86bbfaf46b3a24e/core/architecture/phase-a/security-2026-12-01/minimum-fixed-log-build.stderr"
      ]
    },
    {
      "id": "GO-2026-6974",
      "module": "go.opentelemetry.io/otel/sdk",
      "version": "v1.46.0",
      "reason": "Unfixable under the immutable Goravel v1.18.0 pin. The fixed SDK v1.47.0 requires otel and log v1.47.0; that logging API removes the Value, KeyValue and StringValue APIs used by Goravel mapper.go and handler.go. The fully patched build fails with undefined symbols. Keeping sdk v1.46.0 independently fixes GO-2026-6505. This accepts a known reachable finding.",
      "expires": "2026-12-15",
      "evidence": [
        "https://pkg.go.dev/vuln/GO-2026-6974",
        "https://proxy.golang.org/go.opentelemetry.io/otel/sdk/@v/v1.47.0.mod",
        "https://proxy.golang.org/go.opentelemetry.io/otel/@v/v1.47.0.mod",
        "https://github.com/goravel/framework/blob/v1.18.0/telemetry/instrumentation/log/mapper.go",
        "docs/security/vuln-exceptions.md#compile-evidence",
        "https://github.com/gorazana/records/blob/5f781c5192eef7a5ce539e61e86bbfaf46b3a24e/core/architecture/phase-a/security-2026-12-01/full-otel-log-build.log"
      ]
    },
    {
      "id": "GO-2026-6974",
      "module": "go.opentelemetry.io/otel/sdk/log",
      "version": "v0.20.0",
      "reason": "Unfixable under the immutable Goravel v1.18.0 pin. The first fixed sdk/log for this advisory is v1.47.0 and requires log v1.47.0, whose removed Value, KeyValue and StringValue APIs prevent Goravel mapper.go and handler.go from compiling. The current source scan emits a module-level finding for this exact scope; its exception is based on the compile conflict, not a claim that future consumers cannot reach it.",
      "expires": "2026-12-15",
      "evidence": [
        "https://pkg.go.dev/vuln/GO-2026-6974",
        "https://proxy.golang.org/go.opentelemetry.io/otel/sdk/log/@v/v1.47.0.mod",
        "https://github.com/goravel/framework/blob/v1.18.0/telemetry/instrumentation/log/handler.go",
        "docs/security/vuln-exceptions.md#compile-evidence",
        "https://github.com/gorazana/records/blob/5f781c5192eef7a5ce539e61e86bbfaf46b3a24e/core/architecture/phase-a/security-2026-12-01/full-otel-log-build.log"
      ]
    },
    {
      "id": "GO-2026-6974",
      "module": "go.opentelemetry.io/otel/trace",
      "version": "v1.46.0",
      "reason": "Unfixable under the immutable Goravel v1.18.0 pin. Fixed trace v1.47.0 requires otel v1.47.0, which requires log v1.47.0. That logging API removes Value, KeyValue and StringValue used by Goravel mapper.go and handler.go. Go module selection cannot retain log v0.20.0 alongside those requirements without a forbidden source replacement. The fully patched build fails with undefined symbols. This accepts a known reachable finding.",
      "expires": "2026-12-15",
      "evidence": [
        "https://pkg.go.dev/vuln/GO-2026-6974",
        "https://proxy.golang.org/go.opentelemetry.io/otel/trace/@v/v1.47.0.mod",
        "https://proxy.golang.org/go.opentelemetry.io/otel/@v/v1.47.0.mod",
        "https://github.com/goravel/framework/blob/v1.18.0/telemetry/instrumentation/log/mapper.go",
        "docs/security/vuln-exceptions.md#compile-evidence",
        "https://github.com/gorazana/records/blob/5f781c5192eef7a5ce539e61e86bbfaf46b3a24e/core/architecture/phase-a/security-2026-12-01/full-otel-log-build.log"
      ]
    },
    {
      "id": "GO-2026-6975",
      "module": "go.opentelemetry.io/otel",
      "version": "v1.46.0",
      "reason": "Unfixable under the immutable Goravel v1.18.0 pin. Fixed otel v1.47.0 requires log v1.47.0, whose removed Value, KeyValue and StringValue APIs prevent Goravel mapper.go and handler.go from compiling. The source scan finds affected imported packages but no called vulnerable symbol for this advisory; the exception rests on the proven compile conflict, not an unreachability claim.",
      "expires": "2026-12-15",
      "evidence": [
        "https://pkg.go.dev/vuln/GO-2026-6975",
        "https://proxy.golang.org/go.opentelemetry.io/otel/@v/v1.47.0.mod",
        "https://github.com/goravel/framework/blob/v1.18.0/telemetry/instrumentation/log/handler.go",
        "docs/security/vuln-exceptions.md#compile-evidence",
        "https://github.com/gorazana/records/blob/5f781c5192eef7a5ce539e61e86bbfaf46b3a24e/core/architecture/phase-a/security-2026-12-01/full-otel-log-build.log"
      ]
    }
  ]
}
```
<!-- govulncheck-exceptions:end -->
