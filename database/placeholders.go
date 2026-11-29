package database

import (
	"strconv"
	"strings"
)

// PostgresPlaceholders rewrites each `?` bind marker as $1, $2, … for
// PostgreSQL. Question marks inside single-quoted literals or double-quoted
// identifiers are left alone (doubled quotes stay inside the token).
// Pass values as bound parameters; never build literals into SQL.
func PostgresPlaceholders(query string) string {
	var out strings.Builder
	out.Grow(len(query) + 8)
	n := 0
	var quote rune
	for _, c := range query {
		switch {
		case quote != 0:
			if c == quote {
				quote = 0 // a doubled quote closes then reopens the token
			}
		case c == '\'' || c == '"':
			quote = c
		case c == '?':
			n++
			out.WriteByte('$')
			out.WriteString(strconv.Itoa(n))
			continue
		}
		out.WriteRune(c)
	}
	return out.String()
}
