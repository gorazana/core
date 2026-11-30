# Phase 0 import provenance

## Source and integrity

| Item | Value |
| --- | --- |
| Source repository | `gorazana/defender` |
| Source branch | `a1/ui-react-phase0` |
| Pinned source commit | `7daf225659bc5b1617ac23c5b23de537e09cd48c` |
| Source directory | `docs/ui-react-phase0/` |
| Destination | `gorazana/core/docs/ui/phase0/` |
| Original files | **95**, including binary screenshots |
| Original bytes | **1,404,520** |
| Import verification | Every file's bytes matched its manifest length and Git blob SHA-1 before documentation edits |

The [import manifest](import-manifest.json) records every source path,
destination path, byte count and blob SHA. Files were fetched at the pinned
commit, using base64 to preserve binary and text bytes. Git blob verification
hashes `blob <byte-length>\0` followed by the exact file bytes; it does not
normalize line endings or re-encode text.

The [original review](https://github.com/gorazana/defender/blob/7daf225659bc5b1617ac23c5b23de537e09cd48c/docs/ui-react-phase0/README.md)
and [original tree](https://github.com/gorazana/defender/tree/7daf225659bc5b1617ac23c5b23de537e09cd48c/docs/ui-react-phase0)
remain the immutable references for the pre-approval state. The original
Starter inventory is pinned separately to
`d1e7d9d1d755615f44a76e916f890f6414802610`; the source Core plan was pinned to
`a4247e69f41e46cfbc94a18b292ff4597340e894`.

## Deliberate documentation updates after verification

| Imported file | Change |
| --- | --- |
| `README.md` | Record explicit owner approval, link the current Core plan and new location, label CI observations as historical, and identify the accepted styling/DTO choices. Preserve measurements, rejected candidates and limitations. |
| `WORK-PLAN.md` | Add a historical-context banner. Preserve all original instructions, measurement thresholds and timing context below it. |

All other original files, including every file under **`proof/`** and
**`evidence/`**, remain byte-for-byte identical to the pinned import.
`OWNER-APPROVAL.md`, this provenance note, `REPRODUCING.md`, the import
manifest and the import validation record are new Core documentation.
The top-level `docs/ui-react-plan.md` is updated to the approved direction.

## Reading historical statements correctly

The unchanged prototype READMEs and design files describe the point in time
before owner approval. Their phrases such as “owner review only,” “no Core
edit,” “after approval” and the original Defender module/path names remain
historical provenance. They do not override [the recorded approval](OWNER-APPROVAL.md)
or [the current plan](../../ui-react-plan.md). The prototype remains isolated;
it is not the production Core implementation.

Some recorded commands name a previous workspace or tool directory. Those
paths are evidence of that execution, not portable installation locations.
Use [the relocated reproduction guide](REPRODUCING.md) and select an existing
matching toolchain when reproducing the proofs.

## Evidence retained without rewriting outcomes

- The phase 0 package CI reruns failed before tests because those runs
  received an empty token. They are historical run observations. This import
  neither reruns CI nor asserts current token or workflow status.
- The unmodified Radix Checkbox/Dialog/Overlay/Portal candidate failed the
  enforced strict CSP. Passing static Tailwind and the selected narrow kit
  adapter do not approve every Radix primitive.
- Direct generic tygo v0.2.21 generation with `fallback_type: never` failed
  TypeScript with TS2344 / `extends never`. The concrete DTO adapter was the
  passing experiment; the original failed artifacts and logs remain.
- Earlier browser bootstrap and performance attempts remain in the
  verification history. Their timings are not substituted into the final
  serial loopback comparison.

The imported results establish only the scopes described in their original
reports. Phase 1 and later production milestones require their own current
test evidence. Import integrity and inventory validation do not rerun the
historical browser, performance or hosted CI gates.
