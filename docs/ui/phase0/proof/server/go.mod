module github.com/gorazana/defender/docs/ui-react-phase0/proof/server

go 1.26.11

require github.com/ncruces/go-sqlite3 v0.25.0

require example.invalid/gorazana/ui-phase0-contract v0.0.0

require (
	github.com/ncruces/julianday v1.0.0 // indirect
	github.com/tetratelabs/wazero v1.9.0 // indirect
	golang.org/x/sys v0.31.0 // indirect
)

replace example.invalid/gorazana/ui-phase0-contract => ../contract
