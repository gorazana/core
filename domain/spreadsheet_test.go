package domain

import "testing"

func TestSpreadsheetSafe(t *testing.T) {
	for value, want := range map[string]string{
		"=1+1": "'=1+1", "+1": "'+1", "-1": "'-1", "@A1": "'@A1", "|x": "'|x", "%x": "'%x",
		" =1": "' =1", "\n=1": "'\n=1", "\r\n=1": "'\r\n=1", "\tplain": "'\tplain", "\rplain": "'\rplain",
		"plain": "plain", " plain": " plain", "": "", "   ": "   ", "a=1": "a=1",
	} {
		if got := SpreadsheetSafe(value); got != want {
			t.Errorf("SpreadsheetSafe(%q) = %q, want %q", value, got, want)
		}
	}
}
