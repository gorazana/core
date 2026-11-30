# Gorazana described UI: phase 0 contract draft

**Status: owner review only. Stop before production implementation.**

This directory is an isolated design prototype. It imports no Gorazana or UI framework code, changes no Core files, installs no dependencies and supplies no production HTTP handler, authorization implementation, renderer or installer. The original `gorazana/core/docs/ui-react-plan.md` is unchanged.

The binding owner rule is stronger than the original plan: **the kit owns every field, column, filter, action, widget and page renderer, together with every style and token. A module describes a page.** A new type is a registered kit plugin built solely from kit parts and tokens. Special pages follow the same boundary; module-owned JSX, CSS, classes, inline styles, token overrides and raw HTML are not extension points.

## Files

| File | Review purpose |
| --- | --- |
| `DESIGN.md` | Ownership, data/authorization/cache boundaries, compatibility and open decisions |
| `contract.go` | Concrete Go draft for the description and JSON DTOs |
| `registry.go` | Kit type catalogue fixture, client/server parity assertion and version-window rule |
| `validate.go` | Small validation spike for the highest-risk contract invariants |
| `examples.go` | List, edit form, detail, public login and the benchmark schema |
| `contract_test.go` | Meaningful boundary assertions; these do not replace a production test suite |
| `cmd/fixtures/main.go` | Reproducible JSON emitter using the draft types |

The Go directive follows the inspected Core baseline, `go 1.26.11`; this module uses only the standard library. Do not install a different toolchain or run `go get` for this draft.

## Reproduce with the existing project toolchain

```sh
gofmt -w contract.go registry.go validate.go examples.go contract_test.go cmd/fixtures/main.go
GOTOOLCHAIN=local go test ./...
GOTOOLCHAIN=local go vet ./...
GOTOOLCHAIN=local go run ./cmd/fixtures > examples.json
GOTOOLCHAIN=local go run ./cmd/fixtures -benchmark > benchmark-schema.json
```

The tests establish that valid examples resolve, emitted schema references match their responses, literal model slots resolve to the serialized DTO objects/collections, record controls join through an explicit `member_key` binding, unregistered/mismatched field types fail, bindings cannot invent input properties, every action has a registered permission or explicit endpoint-bound public policy, server declarations cannot accidentally become JSON schemas, arbitrary style/HTML keys fail decoding, control revocation has an explicit empty snapshot, plugin contract drift fails and the latest-two schema window excludes version zero and unsupported versions.

They **do not** establish tygo output, runtime policy enforcement, page rendering, browser accessibility, strict CSP, SQL performance or a completed integration. Root-owned phase 0 proofs report those separately. The prototype validator deliberately does not exhaustively validate every option, constraint, data source, dependency or bound.

## Benchmark fixture

`BenchmarkSchema()` validates its resource and emits the actual draft schema used by the separate mechanism proof. The page is `bench.records.list`, with cursor paging and a default page size of 50. Its three columns use `kit.column.text@1`, `kit.column.status@1`, `kit.column.text@1`, in name/status/email order. Status labels are `records.active` and `records.paused`, with kit semantic meanings `success` and `warning`.

The synthetic data source supplies integer IDs from 1 through 1,000,000. The benchmark declares that field as `integer`, has no record actions and does not declare `Resource.Key`. It does not change the production proposal to use opaque string record keys. Its schema is built once, carries no user or tenant data, and is suitable only for testing the description/data separation mechanism.

The benchmark's `modelSlots` explicitly maps `bench.records.row` to the top-level `data.rows` array. `ListData[R]` is unchanged. An unused described query model is omitted; typed cursor/columns/status metadata used by the proof may remain auxiliary transport data. Member examples have explicit `rows`, `record`, `input` and `query` mappings as appropriate, and the emitter now includes matching responses for all four schemas.

## Owner decisions

Review the wire shape and ownership boundary, the explicit public-policy alternative for anonymous auth, immutable startup schemas with fresh control snapshots, the latest-two compatibility window, and the typed kit-plugin generation approach. The final exported Core API and tygo aggregation remain implementation design work after approval; this draft is not a proposed direct copy into `core/ui`.

`DESIGN.md` also chooses the compound-page direction: kit-owned list accessory regions, actions opening existing form/detail descriptors in a kit drawer, and versioned named action slots for workspace plugins. Those extensions are precise design proposals, not implemented draft type coverage. Phase 1 requires compiling examples before relying on them for conversion.
