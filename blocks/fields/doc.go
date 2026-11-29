// Package fields is a shared building block: custom fields and form layouts.
//
// Type  Used by
// Form      core/fieldstore (stored per record type), core/http (public signed-link forms), pipelines (application and offer forms)
// Field     the same; @core/components FieldEditor and FormRenderer render the same JSON shape
// Target    core/module CustomFields (record types that carry custom fields: worker, learner, …)
// Values    core/fieldstore, consumers
//
// A Form is a versioned JSON document: typed fields (text, email, phone,
// number, date, choice, yes/no) with validation, who may see them
// (respondent, staff, restricted), conditional visibility (ShowWhen, a
// core/blocks/rules group over earlier answers) and sections that give the
// layout and order. Clean validates submitted answers for one audience.
// Answers are stored by the consuming module's tables through
// core/fieldstore and rendered by @core/components
// (docs/architecture/rules-and-fields.md).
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
package fields
