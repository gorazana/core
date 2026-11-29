// Package financetest holds in-memory fakes of the finance ports and the
// contract tests every real adapter must pass. Consumers use the fakes in
// their unit tests; an adapter's own tests call the Contract functions.
//
// Contract  Binding key  Implemented by  Used by
// Receivables (fake of ReceivablesPosting)  none (test support)  this package  tests of Fees, Pipelines and Receivables
// ReceivablesPostingContract  none (test support)  this package  the receivables adapter's tests
//
// Draft until the finance area spec is reviewed, like the ports it fakes.
//
// Dependency rule: this package imports only the standard library (testing
// included), core/blocks/... and core/contracts/<area> packages. It never
// imports Goravel, Gin, GORM, database/sql, net/http, the flat
// core/contracts package, or any other core or module package.
// tests/architecture enforces this, transitively.
package financetest
