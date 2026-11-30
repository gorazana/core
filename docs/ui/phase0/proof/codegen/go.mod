module example.invalid/gorazana/ui-phase0-codegen

go 1.26.11

require example.invalid/gorazana/ui-phase0-contract v0.0.0

// The root-owned proof layout is proof/codegen beside proof/contract.
replace example.invalid/gorazana/ui-phase0-contract => ../contract
