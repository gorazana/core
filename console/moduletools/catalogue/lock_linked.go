package catalogue

import (
	"path/filepath"
	"strings"
	"unicode"
)

// Filesystem identity is checked where the link is consumed. The lock itself
// keeps an unambiguous checkout path, including parent-relative paths. Slash
// spelling remains portable when a Windows application records it by hand.
func linkedSourcePath(name string) bool {
	native := filepath.FromSlash(name)
	return name != "" && strings.TrimSpace(name) == name && strings.IndexFunc(name, unicode.IsControl) < 0 &&
		!strings.HasSuffix(name, "/") && !strings.HasSuffix(name, `\`) && filepath.Clean(native) == native &&
		(filepath.IsAbs(native) || (filepath.VolumeName(native) == "" && !strings.HasPrefix(native, string(filepath.Separator))))
}
