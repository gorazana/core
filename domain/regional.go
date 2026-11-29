package domain

import (
	"regexp"
	"time"
)

var localeTag = regexp.MustCompile(`^[a-z]{2,3}(-[A-Z]{2}|-[A-Z][a-z]{3})?$`)

// ValidLocale accepts canonical IDs such as "en", "fr", "pt-BR", "zh-Hant".
func ValidLocale(code string) bool { return localeTag.MatchString(code) }

// ValidTimeZone accepts IANA zone names known to the runtime.
func ValidTimeZone(zone string) bool {
	if zone == "" || zone == "Local" || len(zone) > 64 {
		return false
	}
	_, err := time.LoadLocation(zone)
	return err == nil
}

// DateFormats are the supported date styles.
var DateFormats = []string{"short", "medium", "long"}
