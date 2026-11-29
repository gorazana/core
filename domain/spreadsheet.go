package domain

import "strings"

// SpreadsheetSafe stops spreadsheet formula injection in exported text: a
// value whose first visible character starts a formula (= + - @ | %), or
// that begins with a control character (tab, CR, LF), is prefixed with an
// apostrophe so a spreadsheet reads it as text. It is the one rule shared by
// core/http.CSVSafe and module CSV/XLSX exports.
func SpreadsheetSafe(value string) string {
	trimmed := strings.TrimLeft(value, " \t\r\n")
	if value != "" && (strings.ContainsRune("\t\r\n", rune(value[0])) || (trimmed != "" && strings.ContainsRune("=+-@|%", rune(trimmed[0])))) {
		return "'" + value
	}
	return value
}
