package ui

import (
	"bytes"
	"encoding"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const maxJSONBytes = 1 << 20

var (
	simpleName      = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	propertyName    = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]*$`)
	jsonMarshaler   = reflect.TypeFor[json.Marshaler]()
	jsonUnmarshaler = reflect.TypeFor[json.Unmarshaler]()
	textMarshaler   = reflect.TypeFor[encoding.TextMarshaler]()
	textUnmarshaler = reflect.TypeFor[encoding.TextUnmarshaler]()
)

func invalid(path, format string, args ...any) error {
	return fmt.Errorf("%w at %s: %s", ErrInvalid, path, fmt.Sprintf(format, args...))
}
func qualified(name string) bool {
	parts := strings.Split(name, ".")
	if len(parts) < 2 {
		return false
	}
	for _, part := range parts {
		if !simpleName.MatchString(part) {
			return false
		}
	}
	return true
}
func safeProperty(name string) bool {
	return propertyName.MatchString(name) && name != "constructor" && name != "prototype" && name != "__proto__"
}
func indirect(t reflect.Type) reflect.Type {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t
}

type dtoField struct {
	Name     string
	Type     reflect.Type
	Index    int
	Optional bool
	Rules    optionRules
}
type optionRules struct {
	Enum      []string
	Pattern   string
	Minimum   *float64
	Maximum   *float64
	MinLength *int
	MaxLength *int
}

func fieldsOf(t reflect.Type) ([]dtoField, error) {
	t = indirect(t)
	if t == nil || t.Kind() != reflect.Struct {
		return nil, invalid("DTO", "expected a concrete struct")
	}
	var result []dtoField
	seen := map[string]bool{}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		tag := f.Tag.Get("json")
		parts := strings.Split(tag, ",")
		if parts[0] == "-" {
			continue
		}
		if f.Anonymous && parts[0] == "" {
			return nil, invalid(t.String(), "anonymous JSON field %s needs an explicit name", f.Name)
		}
		name := parts[0]
		if name == "" {
			name = f.Name
		}
		if !safeProperty(name) || seen[name] {
			return nil, invalid(t.String(), "invalid or duplicate JSON property %q", name)
		}
		seen[name] = true
		optional := false
		for _, option := range parts[1:] {
			if option == "omitempty" || option == "omitzero" {
				optional = true
			} else if option != "" {
				return nil, invalid(t.String(), "unsupported JSON field option %q", option)
			}
		}
		rules, err := parseRules(f.Tag.Get("ui"), f.Type)
		if err != nil {
			return nil, fmt.Errorf("%s.%s: %w", t.Name(), name, err)
		}
		result = append(result, dtoField{Name: name, Type: f.Type, Index: i, Optional: optional, Rules: rules})
	}
	return result, nil
}

type shape struct {
	Kind    string       `json:"kind"`
	Name    string       `json:"name,omitempty"`
	Length  int          `json:"length,omitempty"`
	Element *shape       `json:"element,omitempty"`
	Fields  []shapeField `json:"fields,omitempty"`
}
type shapeField struct {
	Name     string      `json:"name"`
	Shape    shape       `json:"shape"`
	Optional bool        `json:"optional"`
	Rules    optionRules `json:"rules"`
}

func describeShape(t reflect.Type, options bool, seen map[reflect.Type]bool) (shape, error) {
	if t == nil {
		return shape{}, invalid("DTO", "nil type")
	}
	if seen[t] {
		return shape{}, invalid(t.String(), "recursive DTOs need a bounded explicit representation")
	}
	for _, codec := range []reflect.Type{jsonMarshaler, jsonUnmarshaler, textMarshaler, textUnmarshaler} {
		if t.Implements(codec) || (t.Kind() != reflect.Pointer && reflect.PointerTo(t).Implements(codec)) {
			return shape{}, invalid(t.String(), "custom JSON or text codecs are not allowed in declared DTOs")
		}
	}
	s := shape{Kind: t.Kind().String()}
	if t.Name() != "" {
		s.Name = t.PkgPath() + "." + t.Name()
	}
	switch t.Kind() {
	case reflect.String, reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float64:
		return s, nil
	case reflect.Float32:
		return shape{}, invalid(t.String(), "float32 has a different JSON number range from JavaScript; use float64 or a semantic string")
	case reflect.Pointer, reflect.Slice, reflect.Array:
		if t.Kind() == reflect.Array {
			s.Length = t.Len()
		}
		if (t.Kind() == reflect.Slice || t.Kind() == reflect.Array) && t.Elem().Kind() == reflect.Uint8 {
			return shape{}, invalid(t.String(), "byte sequences have ambiguous JSON encoding")
		}
		seen[t] = true
		child, err := describeShape(t.Elem(), options, seen)
		delete(seen, t)
		if err != nil {
			return shape{}, err
		}
		s.Element = &child
		return s, nil
	case reflect.Struct:
		seen[t] = true
		defer delete(seen, t)
		fields, err := fieldsOf(t)
		if err != nil {
			return shape{}, err
		}
		for _, field := range fields {
			if options {
				switch strings.ToLower(field.Name) {
				case "style", "classname", "class", "html", "css", "token", "tokens", "component", "componentname", "dangerouslysetinnerhtml":
					return shape{}, invalid(t.String(), "option property %q violates kit styling ownership", field.Name)
				}
			}
			child, err := describeShape(field.Type, options, seen)
			if err != nil {
				return shape{}, err
			}
			s.Fields = append(s.Fields, shapeField{Name: field.Name, Shape: child, Optional: field.Optional, Rules: field.Rules})
		}
		return s, nil
	default:
		return shape{}, invalid(t.String(), "open or unsupported DTO type %s", t.Kind())
	}
}

func parseRules(tag string, t reflect.Type) (optionRules, error) {
	var rules optionRules
	if tag == "" {
		return rules, nil
	}
	kind := indirect(t).Kind()
	seen := map[string]bool{}
	for _, part := range strings.Split(tag, ";") {
		pair := strings.SplitN(part, "=", 2)
		if len(pair) != 2 || seen[pair[0]] {
			return rules, invalid("ui tag", "malformed or duplicate constraint")
		}
		seen[pair[0]] = true
		name, value := pair[0], pair[1]
		switch name {
		case "enum":
			if kind != reflect.String || value == "" {
				return rules, invalid("ui tag", "enum requires nonempty string values")
			}
			rules.Enum = strings.Split(value, "|")
			choices := map[string]bool{}
			for _, choice := range rules.Enum {
				if choice == "" || choices[choice] {
					return rules, invalid("ui tag", "duplicate or empty enum value")
				}
				choices[choice] = true
			}
		case "pattern":
			if kind != reflect.String || value == "" {
				return rules, invalid("ui tag", "pattern requires a string")
			}
			if err := ValidatePattern(value); err != nil {
				return rules, err
			}
			rules.Pattern = value
		case "min", "max":
			if !numericKind(kind) {
				return rules, invalid("ui tag", "numeric bound on a nonnumeric field")
			}
			n, err := strconv.ParseFloat(value, 64)
			if err != nil || math.IsInf(n, 0) || math.IsNaN(n) {
				return rules, invalid("ui tag", "invalid numeric bound")
			}
			if name == "min" {
				rules.Minimum = &n
			} else {
				rules.Maximum = &n
			}
		case "minlen", "maxlen":
			if kind != reflect.String && kind != reflect.Slice && kind != reflect.Array {
				return rules, invalid("ui tag", "length bound on unsupported field")
			}
			n, err := strconv.Atoi(value)
			if err != nil || n < 0 || n > maxJSONBytes {
				return rules, invalid("ui tag", "invalid length bound")
			}
			if name == "minlen" {
				rules.MinLength = &n
			} else {
				rules.MaxLength = &n
			}
		default:
			return rules, invalid("ui tag", "unsupported constraint %q", name)
		}
	}
	if rules.Minimum != nil && rules.Maximum != nil && *rules.Minimum > *rules.Maximum {
		return rules, invalid("ui tag", "reversed numeric bounds")
	}
	if rules.MinLength != nil && rules.MaxLength != nil && *rules.MinLength > *rules.MaxLength {
		return rules, invalid("ui tag", "reversed length bounds")
	}
	return rules, nil
}
func numericKind(k reflect.Kind) bool {
	return k >= reflect.Int && k <= reflect.Float64 && k != reflect.Uintptr
}

func validateValue(v reflect.Value) error {
	if !v.IsValid() {
		return invalid("value", "invalid value")
	}
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil
		}
		return validateValue(v.Elem())
	}
	switch v.Kind() {
	case reflect.Struct:
		fields, err := fieldsOf(v.Type())
		if err != nil {
			return err
		}
		for _, field := range fields {
			value := v.Field(field.Index)
			if field.Optional && (value.IsZero() || (value.Kind() == reflect.String || value.Kind() == reflect.Slice || value.Kind() == reflect.Array) && value.Len() == 0) {
				continue
			}
			if err := applyRules(value, field.Rules); err != nil {
				return fmt.Errorf("%s: %w", field.Name, err)
			}
			if err := validateValue(value); err != nil {
				return fmt.Errorf("%s: %w", field.Name, err)
			}
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			if err := validateValue(v.Index(i)); err != nil {
				return err
			}
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if n := v.Int(); n > int64(MaxCorrelation) || n < -int64(MaxCorrelation) {
			return invalid("integer", "outside JavaScript-safe range")
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if v.Uint() > MaxCorrelation {
			return invalid("integer", "outside JavaScript-safe range")
		}
	case reflect.Float32, reflect.Float64:
		if math.IsNaN(v.Float()) || math.IsInf(v.Float(), 0) {
			return invalid("number", "nonfinite number")
		}
	}
	return nil
}
func applyRules(v reflect.Value, r optionRules) error {
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	if len(r.Enum) > 0 {
		found := false
		for _, choice := range r.Enum {
			if v.String() == choice {
				found = true
			}
		}
		if !found {
			return invalid("option", "unknown enum value")
		}
	}
	if r.Pattern != "" {
		s := v.String()
		match := regexp.MustCompile(r.Pattern).FindStringIndex(s)
		if match == nil || match[0] != 0 || match[1] != len(s) {
			return invalid("option", "pattern mismatch")
		}
	}
	if r.Minimum != nil || r.Maximum != nil {
		var n float64
		switch v.Kind() {
		case reflect.Float32, reflect.Float64:
			n = v.Float()
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			n = float64(v.Int())
		default:
			n = float64(v.Uint())
		}
		if r.Minimum != nil && n < *r.Minimum || r.Maximum != nil && n > *r.Maximum {
			return invalid("option", "outside numeric bounds")
		}
	}
	if r.MinLength != nil || r.MaxLength != nil {
		n := v.Len()
		if v.Kind() == reflect.String {
			n = utf8.RuneCountInString(v.String())
		}
		if r.MinLength != nil && n < *r.MinLength || r.MaxLength != nil && n > *r.MaxLength {
			return invalid("option", "outside length bounds")
		}
	}
	return nil
}

// CheckJSON rejects duplicate keys before normal decoding can discard them.
// It also bounds complete input, nesting and token count, and rejects trailing
// documents and prototype-pollution names. It does not interpret data as HTML.
func CheckJSON(data []byte) error {
	if len(data) > maxJSONBytes || !utf8.Valid(data) {
		return invalid("JSON", "oversized or invalid UTF-8 input")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	tokens := 0
	var consume func(int) error
	consume = func(depth int) error {
		if depth > 64 {
			return invalid("JSON", "nesting limit exceeded")
		}
		tokens++
		if tokens > 65536 {
			return invalid("JSON", "token limit exceeded")
		}
		token, err := d.Token()
		if err != nil {
			return fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		delimiter, ok := token.(json.Delim)
		if !ok {
			return nil
		}
		switch delimiter {
		case '{':
			seen := map[string]bool{}
			for d.More() {
				key, err := d.Token()
				if err != nil {
					return invalid("JSON", "invalid object key")
				}
				name, ok := key.(string)
				if !ok || seen[name] || name == "__proto__" || name == "constructor" || name == "prototype" {
					return invalid("JSON", "duplicate or forbidden object key")
				}
				seen[name] = true
				if err := consume(depth + 1); err != nil {
					return err
				}
			}
			end, err := d.Token()
			if err != nil || end != json.Delim('}') {
				return invalid("JSON", "unclosed object")
			}
		case '[':
			for d.More() {
				if err := consume(depth + 1); err != nil {
					return err
				}
			}
			end, err := d.Token()
			if err != nil || end != json.Delim(']') {
				return invalid("JSON", "unclosed array")
			}
		default:
			return invalid("JSON", "unexpected delimiter")
		}
		return nil
	}
	if err := consume(0); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return invalid("JSON", "trailing input")
	}
	return nil
}
func strictDecode(data []byte, value any) error {
	if err := CheckJSON(data); err != nil {
		return err
	}
	t := reflect.TypeOf(value)
	if t == nil || t.Kind() != reflect.Pointer {
		return invalid("JSON", "decode destination must be a pointer")
	}
	if err := requireJSONShape(data, t.Elem(), "JSON"); err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(value); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	return nil
}

// Require exact spelling and all non-optional JSON members before decoding.
// encoding/json alone accepts missing booleans/numbers and case-insensitive
// field aliases, which would disagree with generated clients. Opaque options
// are checked against their selected concrete type by normalizeOptions.
func requireJSONShape(data []byte, t reflect.Type, path string) error {
	data = bytes.TrimSpace(data)
	if t == reflect.TypeFor[Options]() || t == reflect.TypeFor[json.RawMessage]() {
		return nil
	}
	if bytes.Equal(data, []byte("null")) {
		if t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice {
			return nil
		}
		return invalid(path, "null is not allowed")
	}
	if t.Kind() == reflect.Pointer {
		return requireJSONShape(data, t.Elem(), path)
	}
	switch t.Kind() {
	case reflect.Struct:
		var object map[string]json.RawMessage
		if err := json.Unmarshal(data, &object); err != nil || object == nil {
			return invalid(path, "expected an object")
		}
		fields, err := fieldsOf(t)
		if err != nil {
			return err
		}
		known := map[string]bool{}
		for _, field := range fields {
			known[field.Name] = true
			raw, ok := object[field.Name]
			if !ok {
				if !field.Optional {
					return invalid(path, "missing required member %q", field.Name)
				}
				continue
			}
			if err := requireJSONShape(raw, field.Type, path+"."+field.Name); err != nil {
				return err
			}
			if hasRules(field.Rules) {
				value := reflect.New(field.Type)
				if err := json.Unmarshal(raw, value.Interface()); err != nil {
					return invalid(path+"."+field.Name, "constraint value has wrong JSON type")
				}
				if err := applyRules(value.Elem(), field.Rules); err != nil {
					return fmt.Errorf("%s.%s: %w", path, field.Name, err)
				}
			}
		}
		for key := range object {
			if !known[key] {
				return invalid(path, "unknown member %q", key)
			}
		}
	case reflect.Slice, reflect.Array:
		var array []json.RawMessage
		if err := json.Unmarshal(data, &array); err != nil {
			return invalid(path, "expected an array")
		}
		if t.Kind() == reflect.Array && len(array) != t.Len() {
			return invalid(path, "array length differs from contract")
		}
		for i, raw := range array {
			if err := requireJSONShape(raw, t.Elem(), fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
	case reflect.Interface, reflect.Map:
		return invalid(path, "open JSON values are not declared DTOs")
	}
	return nil
}

func hasRules(r optionRules) bool {
	return len(r.Enum) > 0 || r.Pattern != "" || r.Minimum != nil || r.Maximum != nil || r.MinLength != nil || r.MaxLength != nil
}
