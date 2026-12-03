package providers

import _ "embed"

// moduleManifest is the published static authority for Core's package identity,
// capabilities and retained tables. Source tooling reads the same JSON file.
//
//go:embed module.json
var moduleManifest []byte
