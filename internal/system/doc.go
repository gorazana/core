// Package system is the only production constructor of the System actor
// (ADR-23 R59.7.4, R59.10). Core's command entry (console.Artisan), the
// core.identity stage's open mode and, from ADR-24, the schedule, jobs and
// listener runners obtain System here; no other core non-test file and no
// module constructs it (architecture rules D-11 and P-11).
//
// Layer: L3
package system
