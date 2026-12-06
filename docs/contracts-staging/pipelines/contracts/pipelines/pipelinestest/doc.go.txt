// Package pipelinestest holds an in-memory conversion target registry, a
// fake target and the contract test every registered target must pass.
//
// Contract  Binding key  Implemented by  Used by
// Registry (fake ConversionTargets)  none (test support)  this package  tests of Pipelines
// Target (fake ConversionTarget)  none (test support)  this package  tests of Pipelines
// ConversionTargetContract  none (test support)  this package  the tests of every module that registers a target
//
// Draft until the pipelines spec is reviewed, like the ports it fakes.
//
// Dependency rule: this package imports only the standard library (testing
// included), core/blocks/... and core/contracts/<area> packages. It never
// imports Goravel, Gin, GORM, database/sql, net/http, the flat
// core/contracts package, or any other core or module package.
// tests/architecture enforces this, transitively.
package pipelinestest
