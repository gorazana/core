# Simulated module-major fixture

This nested module is used only by
`cmd/gorazana.TestGeneratedPackageMigratesToSimulatedMajor`. It exposes the API
used by the current installation-realm `new-package --installation` scaffold at a synthetic `/v2` import
path, backed by the actual Core implementation. The test installs explicit local
replacements for both module paths, rewrites the generated package, and runs real
build, vet and test commands against that source.

The fixture follows the current scaffold when a breaking Core step changes its
imports or declarations. It does not preserve a historical Core API, restore
removed names, or represent a released v2. Historical schema-1 upgrade inputs
remain separate under `cmd/gorazana/testdata/upgrades/schema1`.

The declarations here are deliberately limited to those needed by the generated
package. Keeping real aliases to the current implementation makes a missing
symbol or incompatible signature fail the migration test instead of accepting
an independent mock implementation. These aliases are test fixtures only; no
production package imports them.
