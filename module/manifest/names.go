package manifest

import (
	"fmt"
	"maps"
	"regexp"
)

const (
	keyPattern   = `^[a-z][a-z0-9_]{1,31}$`
	groupPattern = `^[a-z][a-z0-9_]{0,31}$`
)

var (
	keyCheck   = regexp.MustCompile(keyPattern)
	groupCheck = regexp.MustCompile(groupPattern)
)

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

// Names is the rule set exported for Node module discovery.
type Names struct {
	Key             string            `json:"key"`
	Group           string            `json:"group"`
	Reserved        map[string]string `json:"reserved"`
	KeyOnlyReserved map[string]string `json:"keyOnlyReserved"`
}

// NameRules returns an independent copy of the key and group naming rules.
func NameRules() Names {
	return Names{
		Key: keyPattern, Group: groupPattern,
		Reserved: maps.Clone(reservedNameReasons), KeyOnlyReserved: maps.Clone(reservedKeyReasons),
	}
}

// CheckKey checks a 2–32 character module key without changing it. Reserved
// names, including core, cannot be package keys or directory names.
func CheckKey(key string) error {
	if !keyCheck.MatchString(key) {
		return fmt.Errorf("key %q is invalid: use 2-32 lowercase letters, digits and \"_\", beginning with a letter", key)
	}
	reason := reservedNameReasons[key]
	if reason == "" {
		reason = reservedKeyReasons[key]
	}
	if reason != "" {
		return fmt.Errorf("key %q is reserved: it is %s", key, reason)
	}
	return nil
}

// CheckGroup checks a non-empty group directory name. An absent group is
// handled by the caller; a group has 1–32 characters and is not reserved.
func CheckGroup(group string) error {
	if !groupCheck.MatchString(group) {
		return fmt.Errorf("group %q is invalid: use 1-32 lowercase letters, digits and \"_\", beginning with a letter", group)
	}
	if reason := reservedNameReasons[group]; reason != "" {
		return fmt.Errorf("group %q is reserved: it is %s", group, reason)
	}
	return nil
}

func validateManifestKey(m Manifest) error {
	if m.Package == CorePackage {
		if m.Key != "core" {
			return fmt.Errorf("package %q must use key %q", CorePackage, "core")
		}
		return nil
	}
	return CheckKey(m.Key)
}
