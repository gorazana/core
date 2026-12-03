// Package facts holds the shared ports of the rule-facts capability: modules that publish typed facts about their records, and the consumers that evaluate conditions over them.
//
// Contract  Binding key  Implemented by  Used by
// RuleFacts  (none: core/module RuleFacts)    fact owners (receivables, participants, assessment, …)  pipelines; later fees, assistance, workflow guards
//
// Facts are read by many modules and published by many, across areas
// (finance, services, hr, engagement), so the port lives in its own
// capability area rather than in one consumer's. Providers are registered
// through the core/module RuleFacts registry, not under a binding key,
// because there is one provider per owning module. The fact and condition
// types are the core/blocks/rules building block; see
// docs/architecture/rules-and-fields.md.
//
// Rules (docs/architecture/core.md, "Contracts"):
//   - One file per implementing owner, named after it (for example
//     receivables.go), each opening with this table for its own ports.
//     RuleFacts has many owners, so it sits in rule_facts.go.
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
package facts
