// Package tenancy defines the neutral contracts implemented by the scoped-store
// owner: where a tenant's data lives (Stores), which tenants exist and how a
// unit of tenant work enters one (Tenants), and the purge of a module's scoped
// rows (StorePurges). Core binds a single-store default for Stores and Tenants
// (ADR-23 R38, R45); a package that provides them replaces it.
//
// Layer: L1
package tenancy
