// Package money is a shared building block: amounts of money.
//
// Type  Used by
// Money: finance, hr and services ports (core/contracts/<area>), catalogue billing
// Currency, Lookup, Known: any module that validates a currency code
// Rounding: Parse/ParseRound, MulRatio, RoundToIncrement
//
// Money is an integer number of minor units of one ISO 4217 currency
// (exponent table in currency.go: XAF and XOF 0, NGN, GHS, KES, USD, EUR and
// GBP 2, KWD 3, the full active list). Parse and Decimal are exact; rounding
// is explicit (HalfUp, HalfEven, HalfDown, Down, Up, Floor, Ceiling);
// Allocate and Split lose no minor unit; arithmetic and comparison refuse
// mixed currencies (ErrCurrencyMismatch). JSON is {"minor":1500,"currency":"XAF"}.
// Storage is two columns (amount_minor, currency) through Minor, Currency and
// FromMinor, so no database driver type is imported here. The page-side twin
// is core/resources/js/lib/money.ts (same table, checked by money_test).
// The currency of an amount comes from its organisation: there is no
// product-wide currency.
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
package money
