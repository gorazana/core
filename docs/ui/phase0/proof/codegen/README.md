# Phase 0 tygo / separate phone-option experiment

**Throwaway proof only. No production generator, Core edit or public API change.** The ready contract directory is unchanged. This directory lives at `proof/codegen` beside `proof/contract`; the local `replace` in `go.mod` matches that layout.

The remote host became unavailable, so execution used an isolated local installation of **tygo v0.2.21** into `phase0-runtime/bin`, with **Go 1.26.11**. The experiment used the already installed **TypeScript 5.9.3** compiler and **Node 24.22.3**. No production dependency, ready-contract source or Core file was changed. The pinned tool installation is the only additional codegen tool dependency; no further npm install or downloading `npx` command is needed once the sibling browser proof dependencies are present.

## Actual result

The local run on **2026-11-29 UTC** completed with these distinct outcomes. Full commands, diagnostics, tool build information and exit codes are in `../../evidence/codegen-verification.txt`.

| Gate | Observed result |
| --- | --- |
| Direct imported `DataResponse[MemberListData]` with `fallback_type: never` | **FAIL, reproduced:** TS2344; generated generic constraint is `extends never` |
| Concrete four-field response adapter with the same strict fallback | **PASS:** tygo generation and strict TypeScript compilation |
| Separately packaged phone option and explicit type narrowing | **PASS:** typed options retained; no `any` option escape |
| Strict phone/text runtime decoder | **PASS:** 11 malformed plugin cases rejected |
| Original generic Go response versus concrete adapter JSON | **PASS:** byte-for-byte equality before emitting the fixture |
| Go → Node → Go fixture round trip | **PASS:** strict decode and complete value equality |
| Ready contract files | **UNCHANGED:** identical before/after tree SHA256 |

The direct generic surface is an actual limitation of this configuration, not a passing result. The concrete adapter demonstrates a bounded way to carry the same wire values without weakening option types.

## What this checks

1. Generate TypeScript for the current draft's actual DTOs and preserve the direct generic failure as a separate reproducible gate.
2. Generate `PhoneOptions` from a separate `plugin/phone` package, with no Core dependency.
3. Generate a small concrete wire adapter containing that imported option. The JSON matches the draft's existing illustrative `phone` arm and is validated against the draft without editing it.
4. Compile literal type-reference hints, an explicit phone/text type guard, negative option examples and assertions that the concrete adapter retains every generated source response field while substituting its concrete data DTO.
5. Decode phone/text JSON with a small strict runtime decoder; reject unknown types/versions, extra option arms, raw HTML keys, style/class options and malformed region values.
6. Round-trip the actual Go fixture through Node and back into a strict Go decoder; compare the complete values, including the real draft schema/data/model-slot/record-key fixtures.

`fallback_type: never` remains in both configs. Additional TypeScript assertions detect `any`/`never` in the phone option and reject untyped adapter data. The runtime test also rejects an `any` token in the generated phone/wire source after removing comments. No failed type check was suppressed and no fallback was broadened.

## Exact commands for the root-owned proof checkout

Run from `proof/codegen`, separate from any timed browser/performance run. These are the local tool locations used for the recorded execution; another checkout can select equivalent existing tool paths.

```sh
PHASE0_GO_BIN=/workspace/scratch/bbb60484aa65/phase0-runtime/golang.org/toolchain@v0.0.1-go1.26.11.linux-amd64/bin
PHASE0_TYGO_BIN=/workspace/scratch/bbb60484aa65/phase0-runtime/bin
export PATH="$PHASE0_GO_BIN:$PATH"
export GOTOOLCHAIN=local GOWORK=off

# Only if this exact isolated tool binary is absent; pin the version.
if [ ! -x "$PHASE0_TYGO_BIN/tygo" ]; then
  GOBIN="$PHASE0_TYGO_BIN" go install github.com/gzuidhof/tygo@v0.2.21
fi

gofmt -w plugin/phone/options.go wire/proof.go wire/generic_probe.go wire/fixture.go cmd/roundtrip/main.go
GOPROXY=off GOSUMDB=off go run ./cmd/roundtrip > proof.json
GOPROXY=off GOSUMDB=off "$PHASE0_TYGO_BIN/tygo" --config tygo.yaml generate
node ../browser/node_modules/typescript/bin/tsc -p tsconfig.json
node test-runtime.cjs
GOPROXY=off GOSUMDB=off go run ./cmd/roundtrip -verify proof.roundtrip.json
```

To reproduce the deliberately retained **direct generic failure**, run this separate gate. The compiler must exit nonzero with TS2344 stating that `MemberListData` does not satisfy the `never` constraint. Do not treat that command as a successful compilation.

```sh
GOPROXY=off GOSUMDB=off "$PHASE0_TYGO_BIN/tygo" --config tygo-generic.yaml generate
node ../browser/node_modules/typescript/bin/tsc -p tsconfig.generic.json
```

The generated artifacts are `ts/generated/draft.ts`, `phone.ts`, `wire.ts`, `build/`, `proof.json`, `proof.roundtrip.json` and the separate `failed-generic/` output. The source `wire/generic_probe.go` is intentionally included only in the failed-generic TypeScript generation; it remains ordinary compilable Go. The TypeScript compiler is already installed in the sibling browser proof. A missing compiler elsewhere requires locating an existing one rather than downloading unpinned dependencies.

## Interpretation and limits

The direct imported-generic probe has **no `tstype` override**. The generated imported reference is correct, but tygo v0.2.21 writes the Go identifier `any` using `FallbackType` directly. With the strict fallback, this becomes `DataResponse<D extends never>` and `ListData<R extends never>`. The `ast.Ident` branch bypasses `type_mappings`, so adding an `any` mapping would not repair the source of this error. This was confirmed in the installed module source and reproduced by the separate negative gate.

The verified response adapter has exactly four concrete fields: `schemaRef`, `data`, `controls`, `fieldErrors`. Go checks that its JSON is identical to the actual generic response. TypeScript retains every generated source response key through a mapped-type assertion, replacing only the data type parameter with `MemberListData`. The fixture then survives a strict full-value round trip. This is a throwaway adapter experiment, not a new production API or a claim that the direct generic gate works.

The phone/text literal `TypeRef` hints and type guard are deliberately explicit. Tygo generation alone does not infer an exhaustive registry union or prove the relationship between an arbitrary type ID and an option arm. This proves a small concrete adapter can carry a separately packaged typed option; it does **not** prove open-world plugin aggregation. The experiment uses the draft's already-declared phone arm when checking JSON compatibility. It does not show that a runtime plugin can extend a compiled Go struct.

The runtime decoder validates the two field variants in this experiment. It is not a complete client decoder for every page, option, action or data value. The actual page/response JSON is checked for matching schema references, resolvable model slots, column properties and record-control joins, then strictly decoded and compared by Go. No renderer, authorization integration, CSP or production performance claim follows from this proof.

## Primary references inspected

- [tygo v0.2.21 README](https://github.com/gzuidhof/tygo/blob/v0.2.21/README.md), blob `f1e7b2cdfa0fea7acf8ffd906da11dd85a841a98`: CLI/config, imported type mappings, literal `tstype`/`tygo:emit` hints and generic support.
- [tygo v0.2.21 config.go](https://github.com/gzuidhof/tygo/blob/v0.2.21/tygo/config.go), blob `1fab3da30a2e901ca50b737670aeae679a70430f`: `output_path`, `exclude_files`, `fallback_type`, `frontmatter`, `type_mappings` and default fallback behavior.
- [tygo v0.2.21 write.go](https://github.com/gzuidhof/tygo/blob/v0.2.21/tygo/write.go): the `ast.Ident` handling of `any` and the separate selector-type mapping branch; inspected from the installed pinned module source during failure diagnosis.

The source/config assertions were checked against the installed version's tag. Actual generation, compiler diagnostics, the successful concrete adapter and runtime results are recorded separately in the evidence file. All invoked subprocesses exited; this experiment started no server or background job.
