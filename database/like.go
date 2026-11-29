package database

import "strings"

// LikeEscape is the ESCAPE clause that pairs with LikePattern. SQLite and
// PostgreSQL (standard_conforming_strings) both read '\' literally here.
const LikeEscape = `ESCAPE '\'`

// LikePattern lower-cases user input, escapes LIKE wildcards and wraps it for
// a contains match. Always use it with LikeEscape and LOWER(column).
func LikePattern(value string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.ToLower(value)) + "%"
}
