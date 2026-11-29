// Package rules is a shared building block: conditions over named facts.
//
// Type  Used by
// Fact       modules registering facts (core/module RuleFacts), core/blocks/fields
// Registry   core/module (the boot-time fact catalogue), consumers validating conditions
// Rule       pipelines (stage and offer conditions), core/blocks/fields (ShowWhen)
// Facts      core/contracts/facts RuleFacts providers
// Evaluate   pipelines, core/module RuleFactReader, core/blocks/fields
//
// A fact is a typed, named value about a subject ("receivables.item.paid"
// about a pipelines entry). A Rule is a versioned JSON document of AND/OR
// groups of conditions using the operators eq, ne, gt, gte, lt, lte, in,
// present and absent (the value operators of Workflow guards). Evaluate
// returns met, unmet or unknown with one reason per condition; Validate
// checks a rule against the registered facts. Consumers store their own
// versioned conditions (docs/architecture/rules-and-fields.md).
//
// A building block is plain Go types and pure functions shared by core,
// base and catalogue modules. It has no binding key, no container
// registration, no storage and no I/O; a module that needs storage keeps it
// in its own tables, and a capability that another module implements is a
// port in core/contracts instead (docs/architecture/core.md).
//
// Dependency rule: this package imports only the standard library and
// other core/blocks packages. It never imports Goravel, Gin, GORM,
// database/sql, net/http or any core/contracts, core runtime or module
// package. tests/architecture enforces this, transitively.
package rules
