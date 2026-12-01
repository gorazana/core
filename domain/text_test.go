package domain

import "testing"

func TestCleanNameRemovesInvisibleAndControlCharacters(t *testing.T) {
	for input, want := range map[string]string{
		"  Ada   Lovelace ":                  "Ada Lovelace",
		"Admin\u202eintsrator":               "Adminintsrator",
		"Zero\u200bWidth\u2066Isolate\u2069": "ZeroWidthIsolate",
		"Tab\tand\nnewline":                  "Tab and newline",
		"Bell\u0007":                         "Bell",
		"Ünïcödé 名前":                         "Ünïcödé 名前",
		"\u200b ":                            "",
	} {
		if got := CleanName(input); got != want {
			t.Errorf("CleanName(%q) = %q, want %q", input, got, want)
		}
	}
}
