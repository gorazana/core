package modulelayout

import "strings"

// TargetPathsOverlap reports case-insensitive equal or ancestor target paths.
func TargetPathsOverlap(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}
