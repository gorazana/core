# ADR-18: Tenant is the only isolation wall; organisations, departments and teams are units

Status: proposed. Added after owner review of D-3.

## Context
An earlier draft renamed the isolation boundary from tenant to organisation and proposed renaming `tenant_id` columns to `organisation_id`. Real structures are deeper:

```
tenant: XYZ group                         <- isolation: one store, one tenant_id
├── organisation XYZ1 (school)
│   ├── department: science
│   └── department: admissions
├── organisation XYZ2 (school)
│   └── department: science
├── organisation: central office
├── team: senior leadership (members from XYZ1, XYZ2, central office)
└── team: maths teachers (members from every school)
```

Departments belong to one organisation. Teams cut across organisations. A person can belong to several. Calling the isolation boundary "organisation" would merge two different levels and leave no place for the structure inside it.

## Options
1. Core models tenant → organisation → department → team as fixed levels.
2. Core knows only the tenant (isolation) and an open notion of **unit**: a node of whatever structure a provider defines. Kinds, nesting and membership belong to a package.
3. Core knows only the tenant; every module invents its own structure.

## Decision
Option 2.
- **Tenant** is the only hard wall. Its key is `tenant_id`; no column is renamed. Without the tenancy package there is one tenant.
- **Unit** is a soft partition inside a tenant, referenced as a subject reference string (`directory.organisation:12`). Core never names a kind.
- A small optional port `units.directory` (find, membership, containment, working unit) is provided by the structure owner, normally the directory package. Without it the tenant is the only unit.
- Permissions may be granted on a unit; `Permissions.Where` gives the units for list filters; `subject.Type.UnitOf` gives a record's unit for record checks.
- Records that belong to one unit carry a `unit` column (`database.InUnit`); tenant-wide records (people, shared catalogues) do not.
- The structure owner inserts settings levels (organisation, department …) and contributes a unit switcher to the shell.

## Consequences
- The XYZ model works inside one tenant: shared directory, cross-organisation teams, group reports with `Unit = ""`.
- A group that needs legal or physical separation per company makes each company a tenant instead. Group consolidation then becomes an installation-level report that walks tenants (scenario 3, variant B).
- Option 1 is rejected: campuses, regions, branches, cost centres and project teams would each need a core change. Option 3 is rejected: permissions and settings could not respect the structure consistently.
- `Permissions` gains one method (`Where`); identity providers implement unit-scoped grants or answer "whole tenant".
- No data migration is needed for the isolation column.
