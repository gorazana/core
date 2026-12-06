package packagemanager

import (
	"strings"

	"golang.org/x/mod/semver"
)

// MinimumNode is the oldest Node.js release the CLI accepts on PATH. Newer
// majors are accepted; a kit may declare a stricter engines minimum.
const MinimumNode = "v22.0.0"

// SupportedNode reports whether node --version output is at least minimum.
func SupportedNode(output, minimum string) bool {
	v := strings.TrimSpace(output)
	return semver.IsValid(v) && semver.Compare(v, minimum) >= 0
}
