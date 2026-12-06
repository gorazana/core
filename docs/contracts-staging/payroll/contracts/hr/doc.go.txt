// Package hr holds the shared ports of the HR area: the worker register and payroll.
//
// Contract  Binding key  Implemented by  Used by
// Workforce  WorkforceBinding ("people.workforce")  People  Payroll, Payables, other modules
// PayrollRules  none (registered by country)  payroll_<country> packs, Payroll ("" fallback)  Payroll
// PayrollPacks  none (core/module.PayrollPacks, read with PayrollPackReader)  core/module registry  Payroll
//
// Events: payroll.voucher.issued (payroll_vouchers.go) and
// people.worker.pay_declared (people.go), each with its payload type.
//
// Every port here is a draft until the hr area spec is reviewed.
// In-memory fakes and the shared contract tests are in hrtest.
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
package hr
