package setup

import (
	"errors"
	"net"
	"net/mail"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The validators return errors whose text is shown under the question, so
// they say what a valid answer looks like.

var hostPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*$`)

// ValidName checks a product name (the same rule as --name).
func ValidName(s string) error {
	if strings.TrimSpace(s) == "" || strings.ContainsAny(s, "\"\\\n\r`") || len(s) > 60 {
		return errors.New(text("v.name"))
	}
	return nil
}

// ValidSlug checks a slug (the same rule as --slug).
func ValidSlug(s string) error {
	if !slugPattern.MatchString(s) {
		return errors.New(text("v.slug"))
	}
	return nil
}

// ValidModule checks a Go module path (the same rule as --module).
func ValidModule(s string) error {
	if !modulePattern.MatchString(s) {
		return errors.New(text("v.module"))
	}
	return nil
}

// ValidLabel checks a tenant label (the same rule as --tenant-label).
func ValidLabel(s string) error {
	if !labelPattern.MatchString(s) {
		return errors.New(text("v.label"))
	}
	return nil
}

// ValidURL checks an absolute http(s) URL without a path, query or credentials.
func ValidURL(s string) error {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || ValidHost(u.Hostname()) != nil {
		return errors.New(text("v.url"))
	}
	return nil
}

// ValidHost checks one host name or IP address (no port).
func ValidHost(s string) error {
	s = strings.TrimSpace(s)
	if net.ParseIP(s) != nil || (len(s) <= 253 && hostPattern.MatchString(s)) {
		return nil
	}
	return errors.New(text("v.host"))
}

// ValidDomains checks a comma-separated list of host names.
func ValidDomains(s string) error {
	list := SplitList(s)
	if len(list) == 0 {
		return errors.New(text("v.domains"))
	}
	for _, d := range list {
		if ValidHost(d) != nil {
			return errors.New(text("v.domains"))
		}
	}
	return nil
}

// ValidPort checks a TCP port.
func ValidPort(s string) error {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 1 || n > 65535 {
		return errors.New(text("v.port"))
	}
	return nil
}

// ValidIdentifier checks a PostgreSQL database or role name.
func ValidIdentifier(s string) error {
	if len(s) > 63 {
		return errors.New(text("v.identifier.long", len(s)))
	}
	if !regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_$-]{0,62}$`).MatchString(s) {
		return errors.New(text("v.identifier"))
	}
	return nil
}

// ValidPath checks a relative or absolute file path without control characters.
func ValidPath(s string) error {
	if strings.TrimSpace(s) == "" || strings.IndexFunc(s, unicode.IsControl) >= 0 || strings.ContainsAny(s, "\"'`$") {
		return errors.New(text("v.path"))
	}
	return nil
}

// ValidPersonName matches the account name rule (required, at most 100).
func ValidPersonName(s string) error {
	if strings.TrimSpace(s) == "" || utf8.RuneCountInString(s) > 100 || strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return errors.New(text("v.person"))
	}
	return nil
}

// ValidEmail matches the account e-mail rule: one plain address, at most 254.
func ValidEmail(s string) error {
	parsed, err := mail.ParseAddress(s)
	if err != nil || parsed.Address != s || len(s) > 254 || !strings.Contains(s[strings.LastIndex(s, "@"):], ".") {
		return errors.New(text("v.email"))
	}
	return nil
}

// ValidPassword is the rule Access enforces for every account password
// (core/contracts.ErrInvalidTenantOwner, requests "min:8", bcrypt's 72-byte
// limit): at least eight characters and at most 72 bytes.
func ValidPassword(s string) error {
	if utf8.RuneCountInString(s) < 8 || len(s) > 72 {
		return errors.New(text("v.password"))
	}
	return nil
}

// ValidOptional accepts an empty answer or one that passes check.
func ValidOptional(check func(string) error) func(string) error {
	return func(s string) error {
		if strings.TrimSpace(s) == "" {
			return nil
		}
		return check(s)
	}
}

// SplitList splits a comma-separated list, trimming and dropping blanks.
func SplitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.ToLower(strings.TrimSpace(part)); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// Slugify derives a slug from a product or tenant name.
func Slugify(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case r < utf8.RuneSelf && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			if b.Len() == 0 && unicode.IsDigit(r) {
				continue
			}
			b.WriteRune(r)
			dash = false
		case b.Len() > 0 && !dash:
			b.WriteByte('-')
			dash = true
		}
	}
	s := strings.Trim(b.String(), "-")
	if len(s) > 41 {
		s = strings.Trim(s[:41], "-")
	}
	return s
}
