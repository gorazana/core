package brand

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/gorazana/core/resources/brand/styles"
)

const (
	TokenSetting = "core.branding.tokens"
	MaxDocument  = 65536
)

var ErrTokens = errors.New("invalid brand tokens")

// ValueError identifies a declared token whose value needs correction.
type ValueError struct{ Key string }

func (e *ValueError) Error() string { return "invalid brand token value: " + e.Key }
func (e *ValueError) Unwrap() error { return ErrTokens }

// Document is one realm's revisioned appearance, with source defaults below it.
type Document struct {
	Palette string            `json:"palette"`
	Tokens  map[string]string `json:"tokens"`
}

// Token describes an editable source declaration and its bounded value grammar.
type Token struct {
	Key     string   `json:"key"`
	Name    string   `json:"name"`
	Group   string   `json:"group"`
	Kind    string   `json:"kind"`
	Default string   `json:"default"`
	Options []string `json:"options"`
}

var (
	hexValue         = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	numericValue     = regexp.MustCompile(`^-?(?:[0-9]+(?:\.[0-9]+)?|\.[0-9]+)$`)
	lengthValue      = regexp.MustCompile(`^(-?(?:[0-9]+(?:\.[0-9]+)?|\.[0-9]+))(px|rem|em|ch|vw|vh|%)?$`)
	lengthExpression = regexp.MustCompile(`^(\S+(?:px|rem|em|ch|vw|vh|%))\s+[+-]\s+(\S+(?:px|rem|em|ch|vw|vh|%))$`)
	timeValue        = regexp.MustCompile(`^((?:[0-9]+(?:\.[0-9]+)?|\.[0-9]+))(ms|s)$`)
	rgbValue         = regexp.MustCompile(`^rgb\(\s*([0-9]{1,3})\s+([0-9]{1,3})\s+([0-9]{1,3})(?:\s*/\s*([0-9.]+))?\s*\)$`)
	channelsValue    = regexp.MustCompile(`^([0-9]{1,3})\s+([0-9]{1,3})\s+([0-9]{1,3})$`)
	shadowColour     = regexp.MustCompile(`rgb\([^()]*\)`)
)

// Catalog includes every declared mode, scale and density token. Aliases and
// forced-colour system mappings retain their source-defined relationships.
func Catalog() []Token {
	load()
	out := []Token{}
	add := func(prefix, group string, values map[string]string) {
		for name, value := range values {
			kind := tokenKind(name, value)
			options := []string{}
			if kind == "font" {
				options = []string{value, "system-ui, sans-serif", "Georgia, serif", "ui-monospace, monospace"}
			}
			out = append(out, Token{Key: prefix + "." + name, Name: name, Group: group, Kind: kind, Default: value, Options: options})
		}
	}
	for _, mode := range []string{"light", "dark"} {
		add("modes."+mode, mode, modes[mode])
	}
	add("scales", "scales", scales)
	for _, name := range []string{"compact", "standard", "comfortable"} {
		add("density."+name, name, density[name])
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

func tokenKind(name, value string) string {
	switch {
	case strings.HasPrefix(name, "font-"):
		return "font"
	case hexValue.MatchString(value):
		return "colour"
	case strings.HasPrefix(value, "rgb(") || value == "transparent":
		return "alpha"
	case name == "shadow-rgb":
		return "channels"
	case strings.HasPrefix(name, "shadow-"):
		return "shadow"
	case strings.HasPrefix(name, "duration-") || strings.HasPrefix(name, "delay-"):
		return "duration"
	case strings.HasPrefix(name, "ease-"):
		return "easing"
	case strings.Contains(name, "filter"):
		return "filter"
	case strings.Contains(name, "ratio"):
		return "ratio"
	case strings.HasPrefix(name, "z-") || strings.HasPrefix(name, "weight-"):
		return "integer"
	case numericValue.MatchString(value) && value != "0":
		return "number"
	default:
		return "length"
	}
}

func baseValue(token Token, paletteName string) string {
	parts := strings.Split(token.Key, ".")
	if parts[0] == "modes" {
		if value := palettes[paletteName][parts[1]][parts[2]]; value != "" {
			return value
		}
	}
	return token.Default
}

// Defaults projects a palette onto the canonical source declarations.
func Defaults(paletteName string) map[string]string {
	load()
	out := map[string]string{}
	for _, token := range Catalog() {
		out[token.Key] = baseValue(token, paletteName)
	}
	return out
}

func Parse(raw string) (Document, error) {
	load()
	document := Document{Palette: Default(), Tokens: map[string]string{}}
	if len(raw) > MaxDocument {
		return document, fmt.Errorf("%w: document size", ErrTokens)
	}
	if strings.TrimSpace(raw) == "" {
		return document, nil
	}
	if !strings.HasPrefix(strings.TrimSpace(raw), "{") {
		return document, fmt.Errorf("%w: object required", ErrTokens)
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&document); err != nil {
		return document, fmt.Errorf("%w: document", ErrTokens)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return document, fmt.Errorf("%w: trailing data", ErrTokens)
	}
	if document.Palette == "" {
		document.Palette = Default()
	}
	if !Valid(document.Palette) {
		return document, fmt.Errorf("%w: palette", ErrTokens)
	}
	if document.Tokens == nil {
		document.Tokens = map[string]string{}
	}
	declarations := map[string]Token{}
	for _, token := range Catalog() {
		declarations[token.Key] = token
	}
	for key, value := range document.Tokens {
		token, ok := declarations[key]
		if !ok {
			return document, fmt.Errorf("%w: unknown token %s", ErrTokens, key)
		}
		value = strings.TrimSpace(value)
		if len(value) > 512 || !validValue(token, value) {
			return document, &ValueError{Key: key}
		}
		if token.Kind == "colour" {
			value = strings.ToLower(value)
		}
		document.Tokens[key] = value
	}
	return document, nil
}

// normalise validates a bounded document and produces the canonical read form.
// Setting validation discards that form, leaving the stored text unchanged.
func normalise(raw string) (string, error) {
	document, err := Parse(raw)
	if err != nil {
		return "", err
	}
	for _, check := range DocumentChecks(document) {
		if !check.Pass {
			return "", fmt.Errorf("%w: contrast %s %s/%s", ErrTokens, check.Mode, check.Foreground, check.Background)
		}
	}
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}
	defaults := Defaults(document.Palette)
	for key, value := range document.Tokens {
		if value == defaults[key] {
			delete(document.Tokens, key)
		}
	}
	encoded, err := json.Marshal(document)
	return string(encoded), err
}

func validValue(token Token, value string) bool {
	if value == token.Default {
		return true
	}
	switch token.Kind {
	case "font":
		for _, option := range token.Options {
			if value == option {
				return true
			}
		}
		return false
	case "colour":
		return hexValue.MatchString(value)
	case "alpha":
		return value == "transparent" || validRGB(value)
	case "channels":
		return validChannels(channelsValue.FindStringSubmatch(value))
	case "duration":
		parts := timeValue.FindStringSubmatch(value)
		if parts == nil {
			return false
		}
		number, _ := strconv.ParseFloat(parts[1], 64)
		if parts[2] == "s" {
			number *= 1000
		}
		return number <= 60000
	case "number", "integer":
		if !numericValue.MatchString(value) {
			return false
		}
		number, _ := strconv.ParseFloat(value, 64)
		if token.Kind == "integer" {
			if strings.HasPrefix(token.Name, "weight-") {
				return number >= 1 && number <= 1000 && number == math.Trunc(number)
			}
			return number >= 0 && number <= 10000 && number == float64(int(number))
		}
		maximum := 10.0
		if strings.Contains(token.Name, "opacity") {
			maximum = 1
		}
		return number >= 0 && number <= maximum
	case "length":
		if strings.HasPrefix(value, "clamp(") {
			if !strings.HasSuffix(value, ")") {
				return false
			}
			parts := strings.Split(strings.TrimSuffix(strings.TrimPrefix(value, "clamp("), ")"), ",")
			if len(parts) != 3 {
				return false
			}
			if !validLength(token, strings.TrimSpace(parts[0])) || !validLength(token, strings.TrimSpace(parts[2])) {
				return false
			}
			preferred := strings.TrimSpace(parts[1])
			if validLength(token, preferred) {
				return true
			}
			// One additive operation keeps source-style responsive expressions
			// bounded by two validated lengths and literal clamp endpoints.
			terms := lengthExpression.FindStringSubmatch(preferred)
			return terms != nil && validLength(token, terms[1]) && validLength(token, terms[2])
		}
		return validLength(token, value)
	case "ratio":
		parts := strings.Split(value, "/")
		if len(parts) != 2 {
			return false
		}
		for _, part := range parts {
			n, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
			if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n <= 0 || n > 100 {
				return false
			}
		}
		return true
	case "easing":
		if value == "linear" || value == "ease" || value == "ease-in" || value == "ease-out" || value == "ease-in-out" {
			return true
		}
		if !strings.HasPrefix(value, "cubic-bezier(") || !strings.HasSuffix(value, ")") {
			return false
		}
		parts := strings.Split(strings.TrimSuffix(strings.TrimPrefix(value, "cubic-bezier("), ")"), ",")
		if len(parts) != 4 {
			return false
		}
		for i, part := range parts {
			n, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
			if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n < -2 || n > 2 || ((i == 0 || i == 2) && (n < 0 || n > 1)) {
				return false
			}
		}
		return true
	case "filter":
		return value == "none" || value == "invert(0)" || value == "invert(1)"
	case "shadow":
		return value == "none" || validShadow(value, strings.HasPrefix(token.Default, "drop-shadow("))
	}
	return false
}

func validChannels(parts []string) bool {
	if len(parts) < 4 {
		return false
	}
	for _, part := range parts[1:4] {
		n, err := strconv.Atoi(part)
		if err != nil || n > 255 {
			return false
		}
	}
	return true
}

func validRGB(value string) bool {
	parts := rgbValue.FindStringSubmatch(value)
	if !validChannels(parts) {
		return false
	}
	if parts[4] == "" {
		return true
	}
	n, err := strconv.ParseFloat(parts[4], 64)
	return err == nil && n >= 0 && n <= 1
}

func validLength(token Token, value string) bool {
	parts := lengthValue.FindStringSubmatch(value)
	if parts == nil {
		return false
	}
	number, _ := strconv.ParseFloat(parts[1], 64)
	if parts[2] == "" && number != 0 {
		return false
	}
	minimum := 0.0
	if strings.HasPrefix(token.Name, "tracking-") {
		minimum = -1
	}
	maximum := 256.0
	if parts[2] == "px" {
		maximum = 4096
	}
	if token.Name == "radius-pill" {
		maximum = 10000
	}
	return number >= minimum && number <= maximum
}

func validShadow(value string, filter bool) bool {
	if filter {
		if !strings.HasPrefix(value, "drop-shadow(") || !strings.HasSuffix(value, ")") {
			return false
		}
		value = strings.TrimSuffix(strings.TrimPrefix(value, "drop-shadow("), ")")
	}
	if strings.Contains(value, "@") {
		return false
	}
	for _, colour := range shadowColour.FindAllString(value, -1) {
		if !validRGB(colour) {
			return false
		}
	}
	value = shadowColour.ReplaceAllString(value, "@colour")
	layers := strings.Split(value, ",")
	if filter && len(layers) != 1 {
		return false
	}
	for _, layer := range layers {
		parts := strings.Fields(strings.TrimSpace(layer))
		if len(parts) > 0 && parts[0] == "inset" {
			if filter {
				return false
			}
			parts = parts[1:]
		}
		if len(parts) > 0 && (parts[len(parts)-1] == "@colour" || hexValue.MatchString(parts[len(parts)-1])) {
			parts = parts[:len(parts)-1]
		}
		if len(parts) < 2 || len(parts) > 4 {
			return false
		}
		if filter && len(parts) > 3 {
			return false
		}
		for i, part := range parts {
			length := lengthValue.FindStringSubmatch(part)
			if length == nil {
				return false
			}
			number, _ := strconv.ParseFloat(length[1], 64)
			if length[2] == "%" || (length[2] == "" && number != 0) || math.Abs(number) > 4096 || (i == 2 && number < 0) {
				return false
			}
		}
	}
	return true
}

// Fingerprint is a cache-busting identity for a validated appearance document.
func Fingerprint(raw string) string {
	hash := sha256.New()
	_, _ = hash.Write(styles.Tokens)
	_, _ = hash.Write([]byte(raw))
	return fmt.Sprintf("%x", hash.Sum(nil))[:24]
}
