# React installer contract fixture

Source: gorazana/ui-react release `v0.2.1` at `1458b0386555aa820ef76649cd2d4c35fc2ca018`. The Go catalogue, renderer-contract inputs, templates, package metadata, message sources and Help content are unchanged from the preceding `387161ca6267d1759d67487db1d89c58106ece22` (`v0.2.0`) fixture. The only installer change in 387161c..1458b03 is the recorded Core token-source provenance in `install/manifest.base.json`: `tokens` now names Core commit `086bdb7d46243e0d8d95efbfc52491d011617e44` (Core PR #178, softer light theme) with `resources/brand/styles/source/tokens.source.json` sha256 `6dd085a91328bc89877bde0dcfdd835c1bd596b764f58b07bd7991236b6b455f` instead of `784c7511e1cb3638c576a001c7e727b19a134fb8`/`4273913fc368ed00a84faffb83d235f5160418406a83556761d76b9a98b7c877`; the rest of v0.2.1 (launcher backdrop and Overview button, text size and focus outline, softer light theme) changes kit styles and components, not the installer contract. aa7bc52..387161c changed only the kit and described-module `go.mod`/`go.sum` (Core `v0.8.0`), one fixture test and kit CI, so applications whose lock records `aa7bc52f5d3d0de323050cd37b2fba4c0257da8c` keep verifying against that commit's installer manifest (the earlier token provenance). The earlier `e2122ccec4b2510a9660dc8097f05ba18ce1b2d3` and fd82cf5..aa7bc52 comparisons also found no installer, renderer contract, template or application content changes. Hosted actual Git installation must verify the prepared digest, not merely this fixture.

This candidate supports Core `^0.8.0`. Its protocol build `0.2.0` and client
contract digest are unchanged from the previous candidate.

The base manifest, validation and Vite modules, client manifest, package metadata,
and all three templates were compared byte for byte with that exact published
candidate. The two message source files below were also verified unchanged at
that source. The selected full Go origin resolves publicly to the
release `v0.2.1` with Go 1.26.11. `dist/install.json`
is materialized from its base and shipped client manifest using the same published
installer schema-1 rule, executed with the published `materializeInstallManifest`
helper and validation under Node 22.23.5: add the client contract digest to the
installer and each plugin. This installer envelope version is independent of
the schema-2 package manifests read by its copied Vite discovery module.
This fixture tests the real manifest and binding validation contract; it is not a
prepared production renderer package or evidence of a remote Git installation.

Contract: https://github.com/gorazana/ui-react/blob/1458b0386555aa820ef76649cd2d4c35fc2ca018/docs/phase4/C1-HANDOFF.md

## Generated host message-store regression

`react/messages/messages.ts` and `react/messages/product.ts` are byte-exact copies
of the accepted candidate's source paths below, with no local adaptations:

| Source | SHA-256 |
| --- | --- |
| `src/lib/messages.ts` | `0da2a695df14a43437d86c85f78a0a71a9d0e7d465409a9965bb19eab5388149` |
| `src/lib/product.ts` | `b9a13410b8b818b14ec081484010cecae409cf195b666d36557b35e15ce929a0` |

`TestGeneratedHostSynchronizesBothMessageStores` verifies these hashes, generates
the actual application and host, and runs `host-i18n.mjs` with current Core's
message modules and page resolver plus the separate pinned kit store. Only
React/Inertia mounting and unrelated transport dependencies are substituted.
The test reads both real global `t()` stores and the generated host translator
before initial mounting and described/special child rendering. It covers locale,
product and back navigation, missing/null resets, fallback product labels and
document language without a network dependency. This is a generated-code
behavior regression, not a replacement for real npm/pnpm browser acceptance.

# Application ownership fixture

`react/application-lock.json` models the complete application lock shape for
the pinned candidate. Its 92 file hashes are deterministic placeholders
(`sha256("fixture content for " + path + "\n")`) for transaction tests, and
its Go version `v0.2.1` matches the release's
public Go origin. This synthetic lock is not an installation proof or a lock
to copy into an application. Tests replace the hashes for files whose
before/after bytes they exercise.

## Step-5 integration boundary

The installer candidate requires Core `^0.8.0`; the synthetic installer fixtures
model that target version and preserve the incompatible-version controls. This
is not evidence that Core v0.8.0 has been released. The generated host uses
application-scoped UI configuration and the finalized registry route catalogue.
Its real bootstrap and versioned compilation legs still require the composed
Core target and the final published UI dependency pin; the existing v0.7.0
compiled fixture leg remains visibly pending and is not claimed to support
these new APIs.
