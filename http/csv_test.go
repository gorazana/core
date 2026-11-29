package http

import "testing"

func TestCSVSafeNeutralisesFormulas(t *testing.T) {
	for value, want := range map[string]string{
		"Ada":          "Ada",
		"=1+1":         "'=1+1",
		"  =HYPERLINK": "'  =HYPERLINK",
		"\n@SUM(A1)":   "'\n@SUM(A1)",
		"+44 20":       "'+44 20",
		"-5":           "'-5",
		"|cmd":         "'|cmd",
		"\tx":          "'\tx",
		"a=b":          "a=b",
		"":             "",
	} {
		if got := CSVSafe(value); got != want {
			t.Errorf("CSVSafe(%q) = %q, want %q", value, got, want)
		}
	}
}
