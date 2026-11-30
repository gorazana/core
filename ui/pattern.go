package ui

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ValidatePattern accepts a deliberately small common subset of Go regexp
// and JavaScript RegExp with the Unicode flag. Both runtimes must additionally
// require a match to cover the entire value; this function does not add flags
// or rewrite the expression.
//
// The subset permits literal characters, anchors, plain capturing groups,
// alternation, repetitions, and character classes with scalar ranges. Escapes
// are limited to d/D/w/W, t/n/r/f/v, and escaped regexp metacharacters. An
// escaped hyphen is permitted only inside a class. Literal dots must be
// escaped or placed in a class; a wildcard must use an explicit class instead.
// There are no inline flags, special groups, whitespace/Unicode/POSIX classes,
// hexadecimal/octal escapes, backreferences, or identity escapes.
func ValidatePattern(pattern string) error {
	if pattern == "" || !utf8.ValidString(pattern) {
		return invalid("pattern", "a nonempty UTF-8 expression is required")
	}
	bareAnchor := false
	for i := 0; i < len(pattern); {
		if bareAnchor && strings.ContainsRune("*+?{", rune(pattern[i])) {
			return invalid("pattern", "bare anchors cannot be quantified")
		}
		bareAnchor = false
		switch pattern[i] {
		case '^', '$':
			bareAnchor = true
			i++
		case '\\':
			next, _, err := portableEscape(pattern, i, false)
			if err != nil {
				return err
			}
			i = next
		case '[':
			next, err := portableClass(pattern, i)
			if err != nil {
				return err
			}
			i = next
		case ']':
			return invalid("pattern", "literal closing bracket must be escaped")
		case '.':
			return invalid("pattern", "wildcard dot has different newline semantics; use an explicit character class")
		case '(':
			if i+1 < len(pattern) && pattern[i+1] == '?' {
				return invalid("pattern", "only plain capturing groups are supported")
			}
			i++
		case '{':
			next, err := portableRepetition(pattern, i)
			if err != nil {
				return err
			}
			i = next
		case '}':
			return invalid("pattern", "literal closing brace must be escaped")
		default:
			r, size := utf8.DecodeRuneInString(pattern[i:])
			if unicode.IsControl(r) {
				return invalid("pattern", "literal control characters must use a supported escape")
			}
			i += size
		}
	}
	if _, err := regexp.Compile(pattern); err != nil {
		return invalid("pattern", "invalid portable expression: %v", err)
	}
	return nil
}

type patternAtom uint8

const (
	scalarAtom patternAtom = iota
	setAtom
	hyphenAtom
)

func portableEscape(pattern string, index int, inClass bool) (int, patternAtom, error) {
	if index+1 >= len(pattern) {
		return 0, 0, invalid("pattern", "incomplete escape")
	}
	escaped := pattern[index+1]
	switch escaped {
	case 'd', 'D', 'w', 'W':
		return index + 2, setAtom, nil
	case 't', 'n', 'r', 'f', 'v':
		return index + 2, scalarAtom, nil
	case '-':
		if inClass {
			return index + 2, scalarAtom, nil
		}
	default:
		if strings.ContainsRune(`\^$.*+?()[]{}|/`, rune(escaped)) {
			return index + 2, scalarAtom, nil
		}
	}
	return 0, 0, invalid("pattern", "escape \\%c is outside the portable subset", escaped)
}

func portableClass(pattern string, start int) (int, error) {
	i := start + 1
	if i < len(pattern) && pattern[i] == '^' {
		i++
	}
	var atoms []patternAtom
	for i < len(pattern) {
		switch pattern[i] {
		case ']':
			if len(atoms) == 0 {
				return 0, invalid("pattern", "empty classes and unescaped leading closing brackets are unsupported")
			}
			if err := portableRanges(atoms); err != nil {
				return 0, err
			}
			return i + 1, nil
		case '[':
			return 0, invalid("pattern", "literal opening brackets in classes must be escaped")
		case '\\':
			next, kind, err := portableEscape(pattern, i, true)
			if err != nil {
				return 0, err
			}
			atoms = append(atoms, kind)
			i = next
		case '-':
			atoms = append(atoms, hyphenAtom)
			i++
		default:
			r, size := utf8.DecodeRuneInString(pattern[i:])
			if unicode.IsControl(r) {
				return 0, invalid("pattern", "literal control characters must use a supported escape")
			}
			atoms = append(atoms, scalarAtom)
			i += size
		}
	}
	return 0, invalid("pattern", "unclosed character class")
}

func portableRanges(atoms []patternAtom) error {
	for i := 0; i < len(atoms); {
		if atoms[i] == hyphenAtom {
			if i != 0 && i != len(atoms)-1 {
				return invalid("pattern", "literal interior hyphens must be escaped")
			}
			i++
			continue
		}
		if i+2 < len(atoms) && atoms[i+1] == hyphenAtom {
			if atoms[i] != scalarAtom || atoms[i+2] != scalarAtom {
				return invalid("pattern", "range endpoints must be single characters")
			}
			i += 3
			continue
		}
		i++
	}
	return nil
}

func portableRepetition(pattern string, start int) (int, error) {
	i := start + 1
	readCount := func(required bool) error {
		begin := i
		for i < len(pattern) && pattern[i] >= '0' && pattern[i] <= '9' {
			i++
		}
		if required && begin == i || i-begin > 1 && pattern[begin] == '0' {
			return invalid("pattern", "repetition counts must use canonical decimal integers")
		}
		return nil
	}
	if err := readCount(true); err != nil {
		return 0, err
	}
	if i < len(pattern) && pattern[i] == ',' {
		i++
		if err := readCount(false); err != nil {
			return 0, err
		}
	}
	if i >= len(pattern) || pattern[i] != '}' {
		return 0, invalid("pattern", "literal opening braces must be escaped")
	}
	return i + 1, nil
}
