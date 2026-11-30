package module

import (
	"fmt"
	"maps"
	"regexp"
)

//go:generate go run ./internal/exportnames -out ../stubs/scripts/module-names.json

// NamePattern is shared by module keys and group directory names.
const NamePattern = `^[a-z][a-z0-9_]{0,31}$`

var namePattern = regexp.MustCompile(NamePattern)

var reservedNameReasons = map[string]string{
	"core": "a repository root", "bootstrap": "a repository root", "config": "a repository root",
	"modules": "a repository root", "tests": "a repository root", "examples": "the reserved examples group",
	"app": "a framework config root", "auth": "a framework config root", "database": "a framework config root",
	"http": "a framework config root", "session": "a framework config root", "cache": "a framework config root",
	"queue": "a framework config root", "mail": "a framework config root", "logging": "a framework config root",
	"filesystems": "a framework config root", "hashing": "a framework config root", "cors": "a framework config root",
	"inertia": "a framework config root", "jwt": "a framework config root", "grpc": "a framework config root",
	"telemetry": "a framework config root", "ai": "a framework config root",
	"workspace": "a core name", "security": "a core name", "public": "a core name",
	"tenant": "a core name", "member": "a core name", "ui": "a core name", "target": "a core name",
	"types": "an npm scope", "vitejs": "an npm scope", "testing_library": "an npm scope",
	"inertiajs": "an npm scope", "eslint": "an npm scope",
	"break": "a Go keyword", "default": "a Go keyword", "func": "a Go keyword", "interface": "a Go keyword",
	"select": "a Go keyword", "case": "a Go keyword", "defer": "a Go keyword", "go": "a Go keyword",
	"map": "a Go keyword", "struct": "a Go keyword", "chan": "a Go keyword", "else": "a Go keyword",
	"goto": "a Go keyword", "package": "a Go keyword", "switch": "a Go keyword", "const": "a Go keyword",
	"fallthrough": "a Go keyword", "if": "a Go keyword", "range": "a Go keyword", "type": "a Go keyword",
	"continue": "a Go keyword", "for": "a Go keyword", "import": "a Go keyword", "return": "a Go keyword",
	"var": "a Go keyword",
}

// platform remains an allowed group; api remains an allowed key.
var reservedKeyReasons = map[string]string{"platform": "a core name"}

// ReservedNames is a copy of the names reserved for both keys and groups.
// Modifying it does not change validation.
// Deprecated: use ValidateKey or ValidateGroup to include format and role rules.
var ReservedNames = func() map[string]bool {
	names := make(map[string]bool, len(reservedNameReasons))
	for name := range reservedNameReasons {
		names[name] = true
	}
	return names
}()

// NamingRules is the portable rule set consumed by Node module discovery.
type NamingRules struct {
	Pattern         string            `json:"pattern"`
	Reserved        map[string]string `json:"reserved"`
	KeyOnlyReserved map[string]string `json:"keyOnlyReserved"`
}

// NameRules returns an independent snapshot for export and parity checks.
func NameRules() NamingRules {
	return NamingRules{
		Pattern: NamePattern, Reserved: maps.Clone(reservedNameReasons), KeyOnlyReserved: maps.Clone(reservedKeyReasons),
	}
}

// ValidateKey checks a module key without changing it. Layout clashes are
// checked separately by discovery and scaffolding against installed modules.
func ValidateKey(key string) error { return validateName("key", key) }

// ValidateGroup checks a non-empty group name. Callers that support legacy
// flat modules handle their empty group separately; examples stay opt-in.
func ValidateGroup(group string) error { return validateName("group", group) }

func validateName(role, name string) error {
	if !namePattern.MatchString(name) {
		return fmt.Errorf("%s %q is invalid: use lowercase letters, digits and \"_\", begin with a letter, at most 32", role, name)
	}
	reason := reservedNameReasons[name]
	if reason == "" && role == "key" {
		reason = reservedKeyReasons[name]
	}
	if reason != "" {
		return fmt.Errorf("%s %q is reserved: it is %s", role, name, reason)
	}
	return nil
}
