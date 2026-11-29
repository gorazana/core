package database

import (
	"regexp"
	"strings"
)

// columnTypeShape is the closed shape of a stored column type as an engine's
// catalogue prints it: up to four plain words (bigint, character varying,
// unsigned big int), an optional numeric modifier, an optional time-zone
// phrase and an optional array suffix. Examples: character varying(255),
// timestamp(0) without time zone, numeric(10,2), text[].
var columnTypeShape = regexp.MustCompile(`^[a-z][a-z0-9_]*( [a-z][a-z0-9_]*){0,3}(\([0-9]{1,5}(,[0-9]{1,5})?\))?( with time zone| without time zone)?(\[\])?$`)

// columnTypeWords are column-definition keywords. A type made only of plain
// words could otherwise spell a constraint (bigint references users).
var columnTypeWords = map[string]bool{"references": true, "check": true, "generated": true, "default": true, "collate": true, "primary": true,
	"unique": true, "constraint": true, "not": true, "null": true, "as": true, "key": true, "foreign": true, "on": true, "stored": true,
	"always": true, "identity": true, "autoincrement": true}

var (
	columnTypeSpaces   = regexp.MustCompile(`\s+`)
	columnTypeModifier = regexp.MustCompile(`\s*([(),])\s*`)
)

// NormalizeColumnType writes a catalogue type in one spelling: lower case,
// single spaces, and no space around the modifier's parentheses and comma.
// SQLite returns declared types verbatim, so "NUMERIC(10, 2)" and
// "VARCHAR (80)" are real catalogue output.
func NormalizeColumnType(kind string) string {
	kind = columnTypeSpaces.ReplaceAllString(strings.ToLower(strings.TrimSpace(kind)), " ")
	kind = columnTypeModifier.ReplaceAllString(kind, "$1")
	// The time-zone phrase follows the modifier after one space.
	return strings.ReplaceAll(strings.ReplaceAll(kind, ")with", ") with"), ")without", ") without")
}

// ValidColumnType reports whether a type name read from a store's catalogue
// or from a backup may be written into a CREATE TABLE: after normalising it
// has the closed shape above and no constraint keyword, so it cannot carry a
// second column, a constraint or an expression. The empty type is SQLite's
// untyped column. Tenancy records and recreates the columns of a removed
// module's tables with it; Backup validates what an archive records.
func ValidColumnType(kind string) bool {
	kind = NormalizeColumnType(kind)
	if kind == "" {
		return true
	}
	if len(kind) > 128 || !columnTypeShape.MatchString(kind) {
		return false
	}
	base, _, _ := strings.Cut(strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(kind, "[]"), " with time zone"), " without time zone"), "(")
	for _, word := range strings.Fields(base) {
		if columnTypeWords[word] {
			return false
		}
	}
	return true
}
