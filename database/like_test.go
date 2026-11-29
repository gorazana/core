package database

import "testing"

func TestLikePatternEscapesWildcards(t *testing.T) {
	for input, want := range map[string]string{"Ab": "%ab%", "50%": `%50\%%`, "a_b": `%a\_b%`, `c:\x`: `%c:\\x%`} {
		if got := LikePattern(input); got != want {
			t.Errorf("LikePattern(%q) = %q, want %q", input, got, want)
		}
	}
}
