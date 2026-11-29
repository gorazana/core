// Package services holds the shared ports of the services area: participants and the charges raised for them.
//
// Contract  Binding key  Implemented by  Used by
// Participants  ParticipantsBinding ("participants.records")  Participants  Fees, Reports, other modules
// FeeCharges  FeeChargesBinding ("fees.charges")  Fees  modules that charge one-off fees
// FeeDeposits  FeeDepositsBinding ("fees.deposits")  Fees  Pipelines, intake (decision D6)
//
// Every port here is a draft until the services area spec is reviewed.
// In-memory fakes and the shared contract tests are in servicestest.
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
package services
