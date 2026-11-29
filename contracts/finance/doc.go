// Package finance holds the shared ports of the finance area: receivables, payables and the postings between finance modules.
//
// Contract  Binding key  Implemented by  Used by
// ReceivablesPosting  ReceivablesPostingBinding ("receivables.posting")  Receivables  Fees, Pipelines, other modules that raise charges
// PostingEvent  none (outbox payload, PostingEventVersion)  every posting module  Ledger (later), Data posting exports
//
// Every port here is a draft until the finance area spec is reviewed.
// In-memory fakes and the shared contract tests are in financetest.
// Planned later: the single-currency ExchangeRates default.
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
package finance
