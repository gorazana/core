# Architecture decision records

One short record per significant choice of the phase 1 review. Status of all records: **proposed**; the owner accepts or changes them in the review of this pull request. Gap ids refer to `../current-state.md`.

| ADR | Decision |
|---|---|
| [01](01-core-scope.md) | Core owns mechanisms, not subjects |
| [02](02-capabilities.md) | Versioned capabilities, owned by the consumer |
| [03](03-extension-points.md) | One generic extension-point mechanism |
| [04](04-manifest.md) | `module.json` v2 is the single declared source |
| [05](05-scope-and-tenancy.md) | Neutral tenant scope; tenancy optional; numeric ids |
| [06](06-security-ports.md) | Four realm-free security ports; open mode without identity |
| [07](07-subject-references.md) | One subject reference and type registry |
| [08](08-events.md) | Integration events on a transactional log with per-listener deliveries |
| [09](09-error-model.md) | One error type with kinds and stable codes |
| [10](10-goravel-native.md) | Goravel facilities first; core facades only for core additions |
| [11](11-data.md) | One streaming data mechanism for out and in |
| [12](12-observability.md) | Goravel telemetry, scope-carried correlation, health checks |
| [13](13-targets-and-sync.md) | Targets declare capabilities; sync is a package on the event log |
| [14](14-ui.md) | Standard UI vocabulary in core; kits own everything visual |
| [15](15-shell.md) | No workspace package: preferences are settings, the look is the kit, the shell is configured per product |
| [16](16-tooling.md) | One lifecycle engine |
| [17](17-stability.md) | Public surface snapshot; breaking changes batched into v1.0.0 (superseded by the owner's "No legacy" decision and ADR-19 rev. 2) |
| [18](18-units.md) | Tenant is the only isolation wall; organisations, departments and teams are units inside it |
| [19](19-phase-b-shapes.md) | Phase B shapes built directly in final form: `kernel/extension` in L0, `KeyRule`, final module API, runtime-error boundary, every point in its final package, A-1 peers and A-5 pairs |
| [20](20-step5-and-ports-rulings.md) | Rulings for step 5 and the ports: permission point name, boot-free store inspection, Version and purge, target data in the manifest, route rules, historical capability versions, event keys, settings types, H-5, request host, unit expansion |
| [21](21-provider-selection.md) | Provider selection: the provider is the unit of selection; `Registry.Providers(cfg)`, `module.Integration`; an inseparable provider is a boot error |
| [22](22-step5-rulings.md) | Step-5 rulings: `module.Range`, name grammar in `module/manifest`, `CheckManifests` and `CoreVersion`, flat first install, observed facts and `database.RetainedData`, owner-bound Configurer view, `module.SensitiveContext`, the generated bootstrap, C-6 engine catalogues, single-store inspection, `security.Availability`, linked publications, G-2 per release, and the remaining ledger items |
| [23](23-steps-14-15-17-rulings.md) | Steps 14, 15, 17: one folder per port with fake and contract test, core defaults that yield, `contracts/security`, pipeline tenant/identity/unit stages, open mode, catalogue SQL in defender, accounts and owner, `Tenants.Enter`, `database.Scoped`, core-owned scoped migrations, settings level chain and stores, small ports, lifecycle hooks, upgrade rules and release order; pages without React and JSON-only without a kit (18/20); one facades place and no `app/` folder (21) |
| [24](24-steps-8-9-10-11-rulings.md) | Steps 8, 9, 10, 11: release grouping (9+11 → v0.11.0; 10 and 8 → v0.12.0/v0.13.0), `jobs` on Goravel's database queue with `core_idempotency`, tick keys and `EachTenant` fan-out, `observe` logger/health/trusted proxies, `data` sources, targets, runs and CSV/NDJSON codecs, `events` publisher, relay and deliveries, and the contracts end state (one destination per file, ten port folders) |
