package goenv

import "testing"

func TestSupportedGoIsAMinimum(t *testing.T) {
	for value, want := range map[string]bool{
		"go1.26.11":                      true,
		"go1.26.11 X:nocoverageredesign": true,
		"go1.26.12":                      true,
		"go1.27.0":                       true,
		"go1.27rc1":                      true,
		"go1.30":                         true,
		"go1.26.10":                      false,
		"go1.26":                         false,
		"go1.25.9":                       false,
		"go1.26.11\n":                    true,
		"devel go1.27-abcdef":            false,
		"go2.0.0":                        false,
		"1.26.11":                        false,
		"":                               false,
	} {
		if got := SupportedGo(value); got != want {
			t.Errorf("SupportedGo(%q) = %v, want %v", value, got, want)
		}
	}
}
