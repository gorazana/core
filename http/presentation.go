package http

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// ModuleLabel names a module for people (UX-W1-05): its "<module>.app_name"
// catalogue text, else the key as a sentence. Never show the bare key.
func ModuleLabel(ctx context.Context, module string) string {
	key := module + ".app_name"
	if label, ok := Lookup(ctx, key, nil); ok {
		return label
	}
	return Sentence(strings.ReplaceAll(module, "_", " "))
}

// placeholder matches a catalogue parameter with its leading separator.
var placeholder = regexp.MustCompile(`\s*[:–—-]?\s*\{[a-zA-Z_][a-zA-Z0-9_]*\}`)

// WithoutPlaceholders turns a message template into a label (UX-W1-05):
// "Report ready: {report}" becomes "Report ready", for lists of templates
// such as notification preferences.
func WithoutPlaceholders(text string) string {
	return strings.Trim(placeholder.ReplaceAllString(text, ""), " :–—-")
}

// Humanise names a machine key for people when its catalogue has no text
// (UX-W1-05): "privacy.request.created" becomes "Privacy · Request created"
// (the module's name, then the rest as a sentence).
func Humanise(ctx context.Context, key string) string {
	module, rest, found := strings.Cut(key, ".")
	if !found || rest == "" {
		return Sentence(strings.NewReplacer("_", " ", "-", " ").Replace(key))
	}
	return ModuleLabel(ctx, module) + " · " + Sentence(strings.NewReplacer(".", " ", "_", " ", "-", " ").Replace(rest))
}

// Sentence capitalizes the first letter, for status words and descriptions.
func Sentence(text string) string {
	for i, r := range text {
		return string(unicode.ToUpper(r)) + text[i+len(string(r)):]
	}
	return text
}

// Initials returns up to two letters for an avatar.
func Initials(name string) string {
	var letters []rune
	for _, word := range strings.Fields(name) {
		for _, r := range word {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				letters = append(letters, unicode.ToUpper(r))
				break
			}
		}
		if len(letters) == 2 {
			break
		}
	}
	if len(letters) == 0 {
		return "?"
	}
	return string(letters)
}

// Ago describes t relative to now in short, plain language.
func Ago(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "Just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	case d < 24*time.Hour:
		hours := int(d.Hours())
		if hours == 1 {
			return "1 hour ago"
		}
		return fmt.Sprintf("%d hours ago", hours)
	case d < 48*time.Hour:
		return "Yesterday"
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%d days ago", int(d.Hours()/24))
	default:
		return t.UTC().Format("2 Jan 2006")
	}
}
