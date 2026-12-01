# ADR-05: Neutral organisation scope; tenancy optional; numeric ids

## Context
Core's database layer, manifest, registry, facades, stubs and three of five "neutral" security bindings use tenant and landlord words. Scoped storage fails without the tenancy binding (`facades/tenant.go:50`). Identity and correlation travel in separate, private context values; there are six actor structs. Gaps: G-008, G-074 … G-079, G-133.

## Options
A. Keep tenancy as a kernel module every app installs.
B. Core defines a neutral scope (`organisation`, `actor`, `correlation`, `locale`) and a built-in single-store resolver; tenancy becomes the package that replaces the resolver.
C. Remove scoping from core entirely; tenancy wraps the ORM itself.

Ids: (i) keep numeric; (ii) opaque strings.

## Decision
Option B with numeric ids.
- `kernel/scope.Scope` is the only context value core defines for who, where and why.
- `database.Scoped(ctx)` asks `tenancy.stores`; when no package provides it, core's single store answers (default connection, one organisation from configuration).
- Core says "organisation" and "installation". Tenancy keeps its own vocabulary inside its package.
- Ids stay numeric (`OrganisationID`, `ActorID` as named `uint64` types). An external identity provider keeps its own subject-to-account table, which it needs anyway for local grants.
- Actor kind is a field, not an id range.

## Consequences
- The same package code runs in a single-user SQLite app and in a multi-database group.
- Option C is rejected: every module would depend on tenancy to store anything scoped.
- Opaque string ids are rejected for v1: they would change every table and every signature for a benefit the mapping table already gives.
- The physical column is one constant. Renaming existing `tenant_id` columns to `organisation_id` at v1.0.0 is owner decision D-3 (recommended: rename, with a generated migration, while installed bases are small).
- defender, tenancy and native change with core at this step (`migration-plan.md`, step 5).
