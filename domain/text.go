package domain

import (
	"strings"
	"unicode"
)

// CleanName normalises a human-entered display name: control and format
// characters (zero-width, bidirectional overrides and isolates) are removed so
// a name cannot visually impersonate another, whitespace runs collapse to one
// space, and the ends are trimmed.
func CleanName(value string) string {
	var out strings.Builder
	space := false
	for _, r := range value {
		switch {
		case unicode.IsSpace(r):
			space = out.Len() > 0
			continue
		case unicode.In(r, unicode.Cc, unicode.Cf):
			continue
		}
		if space {
			out.WriteByte(' ')
			space = false
		}
		out.WriteRune(r)
	}
	return out.String()
}
