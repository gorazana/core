package goenv

import (
	"go/version"
	"strings"
)

// MinimumGo is the oldest Go toolchain the CLI accepts on PATH. Generated
// applications still declare the exact go 1.26.11 directive; a newer Go 1
// toolchain builds them unchanged.
const MinimumGo = "go1.26.11"

// SupportedGo reports whether a go env GOVERSION value names a Go 1 toolchain
// at or after MinimumGo. Experiment suffixes ("go1.26.11 X:...") are ignored;
// development builds are rejected because their version cannot be compared.
func SupportedGo(goversion string) bool {
	v, _, _ := strings.Cut(strings.TrimSpace(goversion), " ")
	return strings.HasPrefix(v, "go1.") && version.IsValid(v) && version.Compare(v, MinimumGo) >= 0
}
