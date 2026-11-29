package domain

import "testing"

func TestCleanNameRemovesInvisibleAndControlCharacters(t *testing.T) {
	for input, want := range map[string]string{
		"  Ada   Lovelace ":   "Ada Lovelace",
		"Admin‮intsrator":     "Adminintsrator",
		"Zero​Width⁦Isolate⁩": "ZeroWidthIsolate",
		"Tab\tand\nnewline":   "Tab and newline",
		"Bell\u0007":          "Bell",
		"Ünïcödé 名前":          "Ünïcödé 名前",
		"​ ":                  "",
	} {
		if got := CleanName(input); got != want {
			t.Errorf("CleanName(%q) = %q, want %q", input, got, want)
		}
	}
}
