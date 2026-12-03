package module

import (
	"cmp"
	"strconv"
	"strings"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module/manifest"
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

// Range is a parsed manifest core or capability requirement range. Its zero
// value matches no version. Parsed values are immutable and safe to share.
type Range struct {
	text         string
	alternatives [][]rangeTerm
}

type rangeTerm struct {
	operator  string
	version   Version
	precision int
	// Manifest range bounds are not limited to int-sized components. A larger
	// bound is held at MaxInt with this bit so comparison cannot overflow.
	large [3]bool
}

// ParseRange accepts the manifest range grammar, retaining the original text.
// Invalid input returns an Invalid error with code core.module.invalid_range.
func ParseRange(s string) (Range, error) {
	r := Range{text: s}
	for _, alternative := range strings.Split(s, "||") {
		var terms []rangeTerm
		for _, text := range strings.FieldsFunc(alternative, func(c rune) bool {
			return c == ' ' || c == '\t' || c == '\r' || c == '\n'
		}) {
			term, ok := parseRangeTerm(text)
			if !ok {
				return Range{}, errs.New(errs.Invalid, "core.module.invalid_range", "core.module.invalid_range")
			}
			terms = append(terms, term)
		}
		if len(terms) == 0 {
			return Range{}, errs.New(errs.Invalid, "core.module.invalid_range", "core.module.invalid_range")
		}
		r.alternatives = append(r.alternatives, terms)
	}
	return r, nil
}

// String returns the exact text given to ParseRange.
func (r Range) String() string { return r.text }

// Allows reports whether the range permits a semantic package or core version.
// A prerelease needs a matching alternative naming that same prerelease tuple.
func (r Range) Allows(v Version) bool { return r.allows(v, false) }

// AllowsAPI evaluates Major.Minor.0. A caret keeps the same interface major,
// including major zero, with the term as its minimum supported revision.
func (r Range) AllowsAPI(v manifest.APIVersion) bool {
	return r.allows(Version{Major: v.Major, Minor: v.Minor}, true)
}

func (r Range) allows(v Version, api bool) bool {
	if v.Major < 0 || v.Minor < 0 || v.Patch < 0 || (v.Pre != "" && !validVersionPrerelease(v.Pre)) {
		return false
	}
	for _, alternative := range r.alternatives {
		matches, prerelease := true, v.Pre == ""
		for _, term := range alternative {
			if !term.matches(v, api) {
				matches = false
				break
			}
			prerelease = prerelease || (term.version.Pre != "" && term.large == [3]bool{} &&
				v.Major == term.version.Major && v.Minor == term.version.Minor && v.Patch == term.version.Patch)
		}
		if matches && prerelease {
			return true
		}
	}
	return false
}

func parseRangeTerm(text string) (rangeTerm, bool) {
	term := rangeTerm{operator: "="}
	for _, operator := range []string{">=", "<=", ">", "<", "^", "~", "="} {
		if strings.HasPrefix(text, operator) {
			term.operator, text = operator, strings.TrimPrefix(text, operator)
			break
		}
	}
	text = strings.TrimPrefix(text, "v")
	text, build, hasBuild := strings.Cut(text, "+")
	core, pre, hasPre := strings.Cut(text, "-")
	parts := strings.Split(core, ".")
	term.precision = len(parts)
	if term.precision > 3 || ((hasPre || hasBuild) && term.precision != 3) ||
		(hasPre && !validVersionPrerelease(pre)) || (hasBuild && !validRangeBuild(build)) {
		return rangeTerm{}, false
	}
	var numbers [3]int
	for i, part := range parts {
		if !numericVersionIdentifier(part) || (len(part) > 1 && part[0] == '0') {
			return rangeTerm{}, false
		}
		number, err := strconv.Atoi(part)
		if err != nil {
			number, term.large[i] = int(^uint(0)>>1), true
		}
		numbers[i] = number
	}
	term.version = Version{Major: numbers[0], Minor: numbers[1], Patch: numbers[2], Pre: pre}
	return term, true
}

func validRangeBuild(build string) bool {
	for _, identifier := range strings.Split(build, ".") {
		if identifier == "" {
			return false
		}
		for i := range len(identifier) {
			c := identifier[i]
			if c != '-' && (c < '0' || c > '9') && (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') {
				return false
			}
		}
	}
	return true
}

func (term rangeTerm) compare(v Version) int {
	values := [3]int{v.Major, v.Minor, v.Patch}
	bounds := [3]int{term.version.Major, term.version.Minor, term.version.Patch}
	for i, value := range values {
		if value != bounds[i] {
			break
		}
		if term.large[i] {
			return -1
		}
	}
	return v.Compare(term.version)
}

func (term rangeTerm) matches(v Version, api bool) bool {
	comparison := term.compare(v)
	want := term.version
	switch term.operator {
	case ">=":
		return comparison >= 0
	case "<=":
		return comparison <= 0
	case ">":
		return comparison > 0
	case "<":
		return comparison < 0
	case "^":
		if comparison < 0 || v.Major != want.Major {
			return false
		}
		if api || want.Major != 0 || term.precision == 1 {
			return true
		}
		if v.Minor != want.Minor {
			return false
		}
		return want.Minor != 0 || term.precision == 2 || v.Patch == want.Patch
	case "~":
		return comparison >= 0 && v.Major == want.Major && (term.precision == 1 || v.Minor == want.Minor)
	default:
		return comparison == 0
	}
}
