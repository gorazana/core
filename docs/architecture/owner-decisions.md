# Owner decisions (binding for every lane)

Date: 2026-12-01. These override anything in this folder that says otherwise.
Every lane reads this file before each step.

## Decisions D-1 … D-13

- D-1 … D-8 and D-10 … D-13: approved as recommended in the PR summary.
- D-9: jobs, settings, audit, files, notifications, search, licensing and directory will all
  become gorazana packages, moved from the starter one by one. Until a package is public, its
  contracts live in `docs/contracts-staging/<package>/`.

## Release rule: do everything now, stay on 0.x

1. **All phases A–F are done now**, including phase F: removing deprecated names and aliases,
   freezing the public surface, the CLI in its own Go module (D-7), the four security ports
   replacing the old `security.*` bindings (D-5), and the complete `gorazana upgrade-package`
   rules. Nothing is postponed.
2. **No v1.x.y tag.** Every step is released as a **v0.MINOR.PATCH** tag (always three numbers:
   `v0.7.0`, `v0.7.1`, `v0.8.0`, …; never `v0.7`). Where this folder says "v1.0.0", read
   "the 0.x release that performs phase F". Breaking changes are allowed only in that release
   (and must ship with `upgrade-package` rules and updated companions: defender, tenancy,
   native, ui-react).
3. The **1.x line** starts only when real products are built and run in production on the
   core; 1.x is for fixes and additions found in actual use and after production.
4. Companion packages follow the same tag format (`vX.Y.Z`) and stay green at every core step.
