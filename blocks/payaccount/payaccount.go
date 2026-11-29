package payaccount

import (
	"regexp"
	"strings"
	"unicode"
)

// Limits of an account.
const (
	MethodCash        = "cash"
	MaxMethodLength   = 16
	MaxProviderLength = 80
	MinNumberLength   = 5
	MaxNumberLength   = 34
)

var methodPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,23}$`)

// Problem names the field of an account that breaks the rule and why:
// method/invalid, provider/too_long, number/invalid (5 to 34 letters and
// digits once spaces and punctuation are removed) or number/not_allowed
// (cash has no number).
type Problem struct{ Field, Code string }

func (p Problem) Error() string { return "payaccount: " + p.Field + " " + p.Code }

// Reason is the stable "<field>_<code>" form of the problem.
func (p Problem) Reason() string { return p.Field + "_" + p.Code }

// Normal keeps the letters and digits of a number, in upper case.
func Normal(number string) string {
	var b strings.Builder
	for _, r := range number {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToUpper(r))
		}
	}
	return b.String()
}

// Check validates an account and returns its normalised number. The
// method is compared trimmed and in lower case, the provider trimmed.
func Check(method, provider, number string) (string, error) {
	method = strings.ToLower(strings.TrimSpace(method))
	n := Normal(number)
	switch {
	case !methodPattern.MatchString(method) || len(method) > MaxMethodLength:
		return "", Problem{"method", "invalid"}
	case len(strings.TrimSpace(provider)) > MaxProviderLength:
		return "", Problem{"provider", "too_long"}
	case method != MethodCash && (len(n) < MinNumberLength || len(n) > MaxNumberLength):
		return "", Problem{"number", "invalid"}
	case method == MethodCash && n != "":
		return "", Problem{"number", "not_allowed"}
	}
	return n, nil
}
