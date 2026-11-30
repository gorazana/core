# Reproducing the relocated phase 0 proofs

The current repository location is **`docs/ui/phase0/`**. The nested proof
modules and their relative replacements remain unchanged, so their source
does not import production Core. The original source names and recorded
absolute paths remain historical evidence; this guide supplies portable
entry points for the imported tree.

## Inspect the import without changing it

From the Core repository root:

```sh
python3 docs/ui/phase0/inventory/verify.py
```

This checks the captured 257-file inventory against its captured path list.
To additionally compare a real Starter Git checkout at the pinned source
commit, pass `--source /absolute/path/to/enterprise-starter`.

`import-manifest.json` records original SHA-1 blob identities and lengths.
`README.md` and `WORK-PLAN.md` were deliberately updated after import; the
other 93 original files should still match their source hashes. The new
import validation record distinguishes these cases.

## Run experiments in a disposable copy

The original verifier writes screenshots and raw samples into `evidence/`.
Use a separate copy so a new experiment does not overwrite the historical
record:

```sh
PHASE0_COPY=$(mktemp -d "${TMPDIR:-/tmp}/gorazana-phase0.XXXXXX")
cp -R docs/ui/phase0 "$PHASE0_COPY/phase0"
cd "$PHASE0_COPY/phase0/proof"
```

Use Go **1.26.11**, Node **22 or newer** (the historical run used Node
24.22.3), and the browser proof's pinned lockfile. Select the real Go binary
on `PATH` and verify `GOTOOLCHAIN=local go version`. Follow
[proof/README.md](proof/README.md) from this copied `proof` directory to run
contract tests/vet, regenerate fixtures, install/build browser dependencies,
build the server, and launch the verifier. Its relative `contract`,
`browser`, `server` and `../contract` references are still valid here.

For environments where commands cannot share a process/network namespace,
run `npm run verify:isolated` from the copied `proof/browser` directory. It
starts the already-built proof server and verifier together and cleans up
its server. Select a compatible Playwright browser using the variables
documented in the proof guide. Do not adopt flags that disable web security.

## Reproduce the code-generation comparison

Run from the copied `proof/codegen` directory after browser dependencies are
available. Replace the historical absolute tool paths in the original
[codegen guide](proof/codegen/README.md) with explicit existing locations:

```sh
PHASE0_GO_BIN=/absolute/path/to/go1.26.11/bin
PHASE0_TYGO_BIN=/absolute/path/to/isolated/tygo-v0.2.21/bin
export PATH="$PHASE0_GO_BIN:$PATH"
export GOTOOLCHAIN=local GOWORK=off
```

The original guide contains the pinned tygo installation command if that
exact binary is absent. Its positive concrete-adapter commands must pass
strict TypeScript, malformed-plugin checks and the complete JSON round trip.
The separate generic command is an **expected negative experiment**: it
must fail with TS2344 and the `never` constraint. Report those outcomes
separately; never suppress or relabel the generic failure as a pass.

Preserve any new run with its environment, versions, commands, exit codes
and raw samples outside this imported historical evidence. A reproduction
does not substitute for production phase 1 integration gates in
[the Core plan](../../ui-react-plan.md).
