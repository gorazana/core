// Package payaccount is a shared building block: the one rule for a
// worker's payment account.
//
// Type  Used by
// Check, Problem: People (declared accounts, the staff import's hand-over) and Payroll (payment accounts)
// Normal: Payroll (masking and comparing stored numbers)
//
// People never announces to Payroll an account that Payroll's own rule
// refuses: both check the method code, the provider (at most 80
// characters) and the number (5 to 34 letters and digits once spaces and
// punctuation are removed; none for cash) with Check. Whether the method is
// one of the organisation's payment methods is answered by the owner of
// that list, not here.
//
// A building block is plain Go types and pure functions shared by core,
// base and catalogue modules. It has no binding key, no container
// registration, no storage and no I/O.
//
// Dependency rule: this package imports only the standard library and
// other core/blocks packages. It never imports Goravel, Gin, GORM,
// database/sql, net/http or any core/contracts, core runtime or module
// package. tests/architecture enforces this, transitively.
package payaccount
