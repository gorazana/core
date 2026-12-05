package module

import (
	"cmp"
	"strconv"
	"strings"

	"github.com/gorazana/core/kernel/errs"
)

// StarterVersion is the compatibility version of the current starter source.
// The 1.0.0 candidate supersedes the untagged 0.1.0 candidate (RELEASE.md).
// This does not assert that a release tag has been published; provenance uses
// the actual source revision recorded in modules.lock.json.
const StarterVersion = "1.0.0"

// Version is a semantic package version without a v prefix or build metadata.
type Version struct {
	Major, Minor, Patch int
	Pre                 string // Empty for a release.
}

const invalidVersionCode = "core.module.invalid_version"

// ParseVersion reads a canonical SemVer 2.0 package version. Core components
// must fit in an int; prerelease numeric identifiers have no integer-size limit.
// Invalid input returns an Invalid error with code core.module.invalid_version.
func ParseVersion(s string) (Version, error) {
	core, pre, hasPre := strings.Cut(s, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 || strings.Contains(s, "+") || (hasPre && !validVersionPrerelease(pre)) {
		return Version{}, errs.New(errs.Invalid, invalidVersionCode, "")
	}
	var numbers [3]int
	for i, part := range parts {
		if !numericVersionIdentifier(part) || (len(part) > 1 && part[0] == '0') {
			return Version{}, errs.New(errs.Invalid, invalidVersionCode, "")
		}
		number, err := strconv.Atoi(part)
		if err != nil {
			return Version{}, errs.Wrap(err, errs.Invalid, invalidVersionCode)
		}
		numbers[i] = number
	}
	return Version{Major: numbers[0], Minor: numbers[1], Patch: numbers[2], Pre: pre}, nil
}

// Compare returns -1, 0, or 1 according to semantic-version precedence.
func (v Version) Compare(other Version) int {
	if result := cmp.Compare(v.Major, other.Major); result != 0 {
		return result
	}
	if result := cmp.Compare(v.Minor, other.Minor); result != 0 {
		return result
	}
	if result := cmp.Compare(v.Patch, other.Patch); result != 0 {
		return result
	}
	if v.Pre == other.Pre {
		return 0
	}
	if v.Pre == "" {
		return 1
	}
	if other.Pre == "" {
		return -1
	}
	left, right := strings.Split(v.Pre, "."), strings.Split(other.Pre, ".")
	for i := 0; i < len(left) && i < len(right); i++ {
		if left[i] == right[i] {
			continue
		}
		leftNumeric, rightNumeric := numericVersionIdentifier(left[i]), numericVersionIdentifier(right[i])
		if leftNumeric && rightNumeric {
			if result := cmp.Compare(len(left[i]), len(right[i])); result != 0 {
				return result
			}
		} else if leftNumeric {
			return -1
		} else if rightNumeric {
			return 1
		}
		return strings.Compare(left[i], right[i])
	}
	return cmp.Compare(len(left), len(right))
}

// String returns the package version without a v prefix or build metadata.
func (v Version) String() string {
	text := strconv.Itoa(v.Major) + "." + strconv.Itoa(v.Minor) + "." + strconv.Itoa(v.Patch)
	if v.Pre != "" {
		text += "-" + v.Pre
	}
	return text
}

func numericVersionIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func validVersionPrerelease(pre string) bool {
	for _, identifier := range strings.Split(pre, ".") {
		if identifier == "" || (len(identifier) > 1 && identifier[0] == '0' && numericVersionIdentifier(identifier)) {
			return false
		}
		for i := 0; i < len(identifier); i++ {
			c := identifier[i]
			if c != '-' && (c < '0' || c > '9') && (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') {
				return false
			}
		}
	}
	return true
}
