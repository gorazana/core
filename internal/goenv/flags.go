// Package goenv protects application operations that own their Go module files.
package goenv

import (
	"fmt"
	"os"
	"strings"
)

// ManagedFlags validates the effective value reported by go env GOFLAGS, then
// returns a value to pin on every child, including Go commands nested in npm.
func ManagedFlags(effective, operation string) (string, error) {
	flags := strings.TrimSpace(effective)
	for _, flag := range []string{"-modfile", "-overlay"} {
		if strings.Contains(flags, flag) || strings.Contains(os.Getenv("GOFLAGS"), flag) {
			return "", fmt.Errorf("GOFLAGS %s redirects source outside the managed application; remove that flag before %s", flag, operation)
		}
	}
	if flags == "" {
		return " ", nil
	} // An empty environment value would reload go env -w.
	return flags, nil
}
