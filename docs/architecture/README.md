# Architecture review, phase 1

Investigation only. No code was changed. Core audited at `c0e0b88` (v0.6.0).

Read in this order:

| File | Content |
|---|---|
| [current-state.md](current-state.md) | Map of the core as it is, the contracts inventory, and the gap list (id, evidence, severity, fix) |
| [recommendations.md](recommendations.md) | Prioritised recommendations, work packages, top ten, decisions for the owner |
| [target-architecture.md](target-architecture.md) | Target layers, every core contract and extension point with Go shapes and module-side examples, what moves out, what is deleted |
| [proposed-structure.md](proposed-structure.md) | Folder tree before and after, public surface per package, naming rules, mapping of every current file |
| [scenarios.md](scenarios.md) | Ten scenarios walked through: current result and target result |
| [migration-plan.md](migration-plan.md) | Ordered, reversible steps; companion changes; the v1.0.0 batch and `upgrade-package` |
| [architecture-tests.md](architecture-tests.md) | Rules to enforce automatically |
| [implementation-prompts.md](implementation-prompts.md) | Ready-to-paste prompts for the implementation lanes, one per work package |
| [adr/](adr/README.md) | Seventeen decision records |
