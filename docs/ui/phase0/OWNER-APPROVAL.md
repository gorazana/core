# Phase 0 owner approval

Recorded in Core on 2026-11-30 from the owner's explicit project instruction.
Approval covers decisions 1–4 in the Defender phase 0 review at commit
`7daf225659bc5b1617ac23c5b23de537e09cd48c`.

> Owner approves phase 0 decisions 1–4 as written: strict kit/plugin ownership including the 7 special workspaces as kit plugins; cached schemas + concrete typed DTOs; compiled Tailwind over the canonical tokens + adapted shadcn with per-primitive CSP checks; keep the current look on React 19 / Inertia 3.

## Binding decisions

| # | Approved decision | Implementation consequence |
| --- | --- | --- |
| 1 | Strict kit/plugin ownership and the 250-standard / 7-special source classification | The kit owns every field, column, filter, action, widget, renderer, style and token. Modules describe pages. New types are registered kit plugins built from kit parts and tokens, including all seven special workspaces. No module React/CSS escape hatch. |
| 2 | Cached startup schemas, separate authorized data/controls and concrete typed DTOs | Validate registrations before serving requests. Derive/check bindings against actual DTO JSON. Generate concrete wire contracts, aggregate separately typed plugins, implement real compatibility adapters and reject stale context responses. |
| 3 | Compiled Tailwind over canonical tokens, adapted shadcn and per-primitive CSP verification | Keep the canonical token source and strict CSP. Adopt each primitive only after its real states pass. Preserve the rejected stock Radix modal result and use compatible kit adapters where required. |
| 4 | Current look on React 19 / Inertia 3 | Preserve the visual direction. The historical proof pins React 19.3.1 / Inertia 3.11.0; it is not a dependency-update mandate. |

The seven workspace plugins are scheduling designer, timetable designer,
task board, CMS editor, document-template designer, report builder and
branding editor. The inventory's read-oriented calendar, hierarchy and Gantt
views stay standard compositions.

## Authorized phase 1 and review boundary

The owner requested the updated Core plan and this phase 0 import, then a
neutral Go `ui` package, startup schema registration/validation, concrete wire
DTO generation and integration with Core routes, policies and Inertia. The
requested acceptance cases include compound pages/drawers, plugin
aggregation, a genuine previous-version adapter and rejection of responses
from an old identity or tenant.

Work belongs on **`a1/ui-phase1`**. Use local gates and report pass/fail per
item with commit SHAs, push the branch, and **stop at the end of phase 1 for
review. Do not merge to Core main.** The [current plan](../../ui-react-plan.md)
lists the executable acceptance criteria and later phases.

This approval accepts the architecture with the proof's documented limits.
It does not turn historical failed candidates into passes, establish
production renderer readiness or claim that the seven workspace plugins
have already been built.
