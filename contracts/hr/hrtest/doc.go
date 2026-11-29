// Package hrtest holds in-memory fakes of the hr ports and the contract
// tests every real adapter must pass.
//
// Contract  Binding key  Implemented by  Used by
// Workforce (fake)  none (test support)  this package  tests of Payroll, Payables and People
// WorkforceContract  none (test support)  this package  the people adapter's tests
// FlatRules (fake PayrollRules)  none (test support)  this package  tests of Payroll
//
// Draft until the hr area spec is reviewed, like the ports it fakes.
//
// Dependency rule: this package imports only the standard library (testing
// included), core/blocks/... and core/contracts/<area> packages. It never
// imports Goravel, Gin, GORM, database/sql, net/http, the flat
// core/contracts package, or any other core or module package.
// tests/architecture enforces this, transitively.
package hrtest
