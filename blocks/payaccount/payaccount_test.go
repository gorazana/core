package payaccount

import (
	"errors"
	"strings"
	"testing"
)

func TestCheck(t *testing.T) {
	for _, c := range []struct {
		method, provider, number, want, problem string
	}{
		{"bank_transfer", "Example Bank", "10005 00001 01234567890 23", "10005000010123456789023", ""},
		{" Mobile_Money ", "", "670-001-234", "670001234", ""},
		{"cash", "", "", "", ""},
		{"cash", "", "12345", "", "number_not_allowed"},
		{"bank_transfer", "", "12", "", "number_invalid"},
		{"bank_transfer", "", strings.Repeat("1", 35), "", "number_invalid"},
		{"bank_transfer", strings.Repeat("p", 81), "123456", "", "provider_too_long"},
		{"bank transfer", "", "123456", "", "method_invalid"},
		{"", "", "123456", "", "method_invalid"},
	} {
		got, err := Check(c.method, c.provider, c.number)
		var problem Problem
		switch {
		case c.problem == "" && (err != nil || got != c.want):
			t.Errorf("Check(%q, %q) = %q, %v", c.method, c.number, got, err)
		case c.problem != "" && (!errors.As(err, &problem) || problem.Reason() != c.problem):
			t.Errorf("Check(%q, %q, %q) = %v, want %s", c.method, c.provider, c.number, err, c.problem)
		}
	}
}
