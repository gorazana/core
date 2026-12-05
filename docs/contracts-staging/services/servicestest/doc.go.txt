// Package servicestest holds in-memory fakes of the services ports and the
// contract tests every real adapter must pass.
//
// Contract  Binding key  Implemented by  Used by
// Participants (fake)  none (test support)  this package  tests of Fees and Reports
// ParticipantsContract  none (test support)  this package  the participants adapter's tests
// Fees (fake FeeCharges and FeeDeposits)  none (test support)  this package  tests of charging modules and Pipelines
// FeeChargesContract  none (test support)  this package  the fees adapter's tests
//
// Draft until the services area spec is reviewed, like the ports it fakes.
//
// Dependency rule: this package imports only the standard library (testing
// included), core/blocks/... and core/contracts/<area> packages. It never
// imports Goravel, Gin, GORM, database/sql, net/http, the flat
// core/contracts package, or any other core or module package.
// tests/architecture enforces this, transitively.
package servicestest
