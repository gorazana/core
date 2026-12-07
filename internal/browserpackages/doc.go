// Package browserpackages writes the generated tests/browser/packages_test.go
// that lists each installed package's browser test support (ADR-23 R59.6). A
// package ships it as the Go package <module>/testing/browsertest exporting
// exactly
//
//	func Configure(b foundation.ApplicationBuilder) foundation.ApplicationBuilder
//	func Seed(t *testing.T, app foundation.Application)
//
// Layer: tooling
package browserpackages
