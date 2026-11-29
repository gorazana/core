// Package labels is a shared building block: per-organisation words for generic nouns.
//
// Type  Used by
// Key, ParseKey: Localisation's LabelResolver, modules that declare label settings (core/contracts.LabelSetting)
// Forms, PluralCategory: LabelResolver results, modules that pick a form by count
// Value, Parse, Normalise: the "<module>.labels.<noun>" tenant setting (Settings stores the canonical text)
// Apply, Humanise: Localisation (the {noun} and {nouns} placeholders, the last-resort word)
//
// A label key "<module>.labels.<noun>" is both a tenant setting and the
// catalogue prefix of its default forms ("<key>.one", "<key>.other"). The
// setting lists forms by locale: "en: Pupil | Pupils; fr: Élève | Élèves",
// or "Pupil | Pupils" for every language. The first version knows the one
// and other forms (English: one for 1; French: one for 0 and 1); French
// gender and elision come later. The resolver that reads an organisation's
// labels is the Localisation port LabelResolver in core/contracts.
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
package labels
