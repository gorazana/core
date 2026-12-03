package modulelayout

import (
	"fmt"
	"io/fs"
	"strings"
	"unicode"
)

func relativeTargetPath(name string) bool {
	return name != "." && fs.ValidPath(name) && !strings.ContainsAny(name, `\:`) && strings.IndexFunc(name, unicode.IsControl) < 0
}

// ValidateTargetDestination limits target publication to additive application
// locations. Core composition, dependencies, environment and runtime data are
// managed separately and cannot be claimed by a package template.
func ValidateTargetDestination(name string) error {
	if !relativeTargetPath(name) {
		return fmt.Errorf("target destination %q must be a clean relative file path", name)
	}
	for _, part := range strings.Split(name, "/") {
		if strings.HasPrefix(part, ".") {
			return fmt.Errorf("target destination %q cannot contain hidden path components", name)
		}
	}
	first, rest, nested := strings.Cut(name, "/")
	if nested && rest != "" {
		switch first {
		case "cmd", "config", "internal", "build", "docs":
			return nil
		}
	}
	if !nested && (name == "NATIVE.md" || name == "wails.json" || strings.HasPrefix(name, "Taskfile.") && strings.HasSuffix(name, ".yml")) {
		return nil
	}
	return fmt.Errorf("target destination %q is not an additive target application file", name)
}

// TargetPathsOverlap reports case-insensitive equal or ancestor target paths.
func TargetPathsOverlap(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}
