package manifest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	numberPattern = `(0|[1-9][0-9]*)`
	preIdentifier = `(0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*)`
	preSuffix     = `(-` + preIdentifier + `(\.` + preIdentifier + `)*)?`
	versionSuffix = preSuffix + `(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?`
	rangeVersion  = `v?` + numberPattern + `(\.` + numberPattern + `(\.` + numberPattern + versionSuffix + `)?)?`
	rangeTerm     = `(>=|<=|>|<|\^|~|=)?` + rangeVersion
	rangeGroup    = rangeTerm + `([ \t\r\n]+` + rangeTerm + `)*`
	rangePattern  = `^[ \t\r\n]*` + rangeGroup + `([ \t\r\n]*\|\|[ \t\r\n]*` + rangeGroup + `)*[ \t\r\n]*$`
	// This schema pattern expresses fs.ValidPath plus the relative path rules.
	pathPattern = `^(?!\.{1,2}(?:/|$))(?![\s\S]*/\.{1,2}(?:/|$))[^/\\:\u0000-\u001f\u007f-\u009f]+(?:/[^/\\:\u0000-\u001f\u007f-\u009f]+)*$`
)

var (
	semanticNumber        = integerPattern()
	fullVersion           = semanticNumber + `\.` + semanticNumber + `\.` + semanticNumber + preSuffix
	capabilityCheck       = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)
	interfaceVersionCheck = regexp.MustCompile(`^` + semanticNumber + `\.` + semanticNumber + `$`)
	versionCheck          = regexp.MustCompile(`^` + fullVersion + `$`)
	rangeCheck            = regexp.MustCompile(rangePattern)
	environmentCheck      = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
	kitCheck              = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
)

// Validate reports all independent value errors in deterministic field order.
// It reads no files, environment, providers or configuration and never changes m.
// Optional declarations may be omitted. Explicit empty declarations stay empty;
// duplicate names are rejected even when the other declaration fields differ.
func Validate(m Manifest) error {
	problems := validateValue(reflect.ValueOf(m), "manifest", reflect.StructTag(""))
	return errors.Join(append(problems, validateTarget(m)...)...)
}

func validateValue(value reflect.Value, path string, tag reflect.StructTag) []error {
	var problems []error
	if value.Type() == reflect.TypeFor[APIVersion]() {
		if err := value.Interface().(APIVersion).validate(); err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", path, err))
		}
		return problems
	}
	if value.Type() == reflect.TypeFor[json.RawMessage]() {
		if err := validateDefault(value.Bytes()); err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", path, err))
		}
		return problems
	}
	switch value.Kind() {
	case reflect.Pointer:
		if value.IsNil() {
			return []error{fmt.Errorf("%s must be an object, not null", path)}
		}
		return validateValue(value.Elem(), path, tag)
	case reflect.Struct:
		typ := value.Type()
		for i := range typ.NumField() {
			field := typ.Field(i)
			name, optional := jsonField(field)
			item := value.Field(i)
			if optional && item.IsZero() {
				continue
			}
			if typ == reflect.TypeFor[Manifest]() && name == "key" {
				if err := validateManifestKey(value.Interface().(Manifest)); err != nil {
					problems = append(problems, fmt.Errorf("%s.%s: %w", path, name, err))
				}
				continue
			}
			problems = append(problems, validateValue(item, path+"."+name, field.Tag)...)
		}
	case reflect.Slice:
		if value.IsNil() {
			return []error{fmt.Errorf("%s must be an array, not null", path)}
		}
		seen := make(map[string]bool, value.Len())
		for i := range value.Len() {
			item := value.Index(i)
			if unique := tag.Get("unique"); unique != "" {
				key := item.String()
				if unique != "true" {
					key = item.FieldByName(unique).String()
				}
				if seen[key] {
					problems = append(problems, fmt.Errorf("%s[%d] repeats %q", path, i, key))
				}
				seen[key] = true
			}
			itemTag := reflect.StructTag(fmt.Sprintf("check:%q", tag.Get("items")))
			problems = append(problems, validateValue(item, fmt.Sprintf("%s[%d]", path, i), itemTag)...)
		}
	case reflect.Map:
		if value.IsNil() {
			return []error{fmt.Errorf("%s must be an object, not null", path)}
		}
		keys := value.MapKeys()
		slices.SortFunc(keys, func(a, b reflect.Value) int { return strings.Compare(a.String(), b.String()) })
		for _, key := range keys {
			name := key.String()
			if err := validateString(name, tag.Get("keys")); err != nil {
				problems = append(problems, fmt.Errorf("%s[%q]: %w", path, name, err))
			}
			problems = append(problems, validateValue(value.MapIndex(key), fmt.Sprintf("%s[%q]", path, name), reflect.StructTag(`unique:"true"`))...)
		}
	case reflect.String:
		if err := validateString(value.String(), tag.Get("check")); err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", path, err))
		}
	case reflect.Int:
		if value.Int() != 2 {
			problems = append(problems, fmt.Errorf("%s must be 2", path))
		}
	}
	return problems
}

func validateString(value, check string) error {
	if !utf8.ValidString(value) {
		return fmt.Errorf("must be valid UTF-8")
	}
	if check != "target-source" && strings.TrimSpace(value) == "" {
		return fmt.Errorf("must be a non-empty string")
	}
	if check == "target-destination" {
		return validateTargetDestination(value)
	}
	if check == "path" || check == "target-source" {
		if value == "." || !fs.ValidPath(value) || strings.ContainsAny(value, `\:`) || strings.IndexFunc(value, unicode.IsControl) >= 0 {
			return fmt.Errorf("must be a slash-separated file path relative to the module root")
		}
		return nil
	}
	if pattern := checkPattern(check); pattern != nil && !pattern.MatchString(value) {
		return fmt.Errorf("invalid %s", check)
	}
	return nil
}

func checkPattern(check string) *regexp.Regexp {
	switch check {
	case "key":
		return keyCheck
	case "capability":
		return capabilityCheck
	case "interface-version":
		return interfaceVersionCheck
	case "version":
		return versionCheck
	case "range":
		return rangeCheck
	case "environment":
		return environmentCheck
	case "kit", "target-mode":
		return kitCheck
	case "target-capability":
		return targetCapabilityCheck
	default:
		return nil
	}
}

func validateDefault(raw []byte) error {
	if !utf8.Valid(raw) {
		return fmt.Errorf("scalar JSON default must be valid UTF-8")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	token, err := decoder.Token()
	if err != nil {
		return fmt.Errorf("invalid scalar JSON default: %w", err)
	}
	switch token.(type) {
	case nil, string, bool, json.Number:
	default:
		return fmt.Errorf("must be a scalar JSON default")
	}
	if _, err := decoder.Token(); err != io.EOF {
		if err != nil {
			return fmt.Errorf("invalid scalar JSON default: %w", err)
		}
		return fmt.Errorf("must contain one scalar JSON default")
	}
	return nil
}
