// Package pipelines holds the shared ports of the pipelines capability: entries that move through stages and convert into records owned by other modules.
//
// Contract  Binding key  Implemented by  Used by
// ConversionTarget  none (registered)  the module that owns the record  Pipelines
// ConversionTargets  none (core/module.ConversionTargets, read with ConversionTargetReader)  core/module registry  Pipelines
//
// Every port here is a draft until the pipelines spec is reviewed. The
// rule facts registry (RuleFacts, C3) waits for owner decision D3.
// In-memory fakes and the shared contract test are in pipelinestest.
//
// Rules (docs/architecture/core.md, "Contracts"):
//   - One file per implementing owner, named after it (for example
//     receivables.go), each opening with this table for its own ports.
//   - Binding keys are "<owner module>.<port>" and unique across every
//     core/contracts package; a port that a module may lack is optional and
//     its consumers degrade when it is not bound.
//   - Ports take context.Context and plain values: no framework types, no
//     ORM records, no HTTP contexts.
//
// Dependency rule: this package imports only the standard library,
// core/blocks/... and other core/contracts/<area> packages.
// It never imports Goravel, Gin, GORM, database/sql, net/http, the flat
// core/contracts package, or any other core or module package.
// tests/architecture enforces this, transitively.
package pipelines
