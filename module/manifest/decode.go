package manifest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Decode reads and validates exactly one schema-2 JSON document. It rejects
// unknown, repeated and incorrectly cased fields, including escaped aliases.
// On failure it returns no partial metadata and preserves reader error identity.
func Decode(reader io.Reader) (Manifest, error) {
	if reader == nil {
		return Manifest{}, fmt.Errorf("decode manifest: reader is nil")
	}
	// Read first so a source failure returned alongside the final bytes cannot
	// be hidden by json.Decoder completing the document from its buffer.
	input, err := io.ReadAll(reader)
	if err != nil {
		return Manifest{}, fmt.Errorf("read manifest: %w", err)
	}
	if !utf8.Valid(input) {
		return Manifest{}, fmt.Errorf("manifest must be valid UTF-8")
	}
	decoder := json.NewDecoder(bytes.NewReader(input))
	var raw json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		return Manifest{}, fmt.Errorf("decode manifest: %w", err)
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err != nil {
			return Manifest{}, fmt.Errorf("after manifest: %w", err)
		}
		return Manifest{}, fmt.Errorf("manifest must contain one JSON document")
	}
	shape := json.NewDecoder(bytes.NewReader(raw))
	shape.UseNumber()
	if err := wireValue(shape, reflect.TypeFor[Manifest](), "manifest", ""); err != nil {
		return Manifest{}, err
	}
	// JSON Schema treats 2, 2.0 and 2e0 as the same integer. Only schema's
	// spelling is normalized; RawMessage retains environment scalar precision.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return Manifest{}, fmt.Errorf("decode manifest: %w", err)
	}
	fields["schema"] = json.RawMessage("2")
	normalized, err := json.Marshal(fields)
	if err != nil {
		return Manifest{}, fmt.Errorf("decode manifest: %w", err)
	}
	var m Manifest
	if err := json.Unmarshal(normalized, &m); err != nil {
		return Manifest{}, fmt.Errorf("decode manifest: %w", err)
	}
	if err := Validate(m); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

// Inspect the tokens before ordinary unmarshalling, which accepts duplicates,
// case aliases and null-to-zero coercion. Field names and presence come from
// the same struct tags as JSON encoding and the generated schema.
func wireValue(decoder *json.Decoder, typ reflect.Type, path string, tag reflect.StructTag) error {
	if typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	token, err := decoder.Token()
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if typ == reflect.TypeFor[APIVersion]() {
		text, ok := token.(string)
		if !ok {
			return fmt.Errorf("%s must be a major.minor string", path)
		}
		if _, err := parseAPIVersion(text); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		return nil
	}
	if typ == reflect.TypeFor[json.RawMessage]() {
		switch token.(type) {
		case nil, string, bool, json.Number:
			return nil
		default:
			return fmt.Errorf("%s must be a scalar JSON default", path)
		}
	}
	switch typ.Kind() {
	case reflect.Struct:
		if token != json.Delim('{') {
			return fmt.Errorf("%s must be an object", path)
		}
		fields := make(map[string]reflect.StructField, typ.NumField())
		for i := range typ.NumField() {
			field := typ.Field(i)
			name, _ := jsonField(field)
			fields[name] = field
		}
		seen := make(map[string]bool, typ.NumField())
		for decoder.More() {
			key, err := decoder.Token()
			if err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
			name, ok := key.(string)
			if !ok {
				return fmt.Errorf("%s object key must be a string", path)
			}
			field, known := fields[name]
			if !known {
				return fmt.Errorf("%s.%s is an unknown field", path, name)
			}
			if seen[name] {
				return fmt.Errorf("%s.%s is a repeated field", path, name)
			}
			seen[name] = true
			if err := wireValue(decoder, field.Type, path+"."+name, field.Tag); err != nil {
				return err
			}
		}
		if _, err := decoder.Token(); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		for i := range typ.NumField() {
			name, optional := jsonField(typ.Field(i))
			if !optional && !seen[name] {
				return fmt.Errorf("%s.%s is required", path, name)
			}
		}
	case reflect.Map:
		if token != json.Delim('{') || typ.Key().Kind() != reflect.String {
			return fmt.Errorf("%s must be an object with string keys", path)
		}
		seen := map[string]bool{}
		for decoder.More() {
			key, err := decoder.Token()
			if err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
			name, ok := key.(string)
			if !ok {
				return fmt.Errorf("%s object key must be a string", path)
			}
			if seen[name] {
				return fmt.Errorf("%s[%q] is a repeated key", path, name)
			}
			seen[name] = true
			if err := wireValue(decoder, typ.Elem(), fmt.Sprintf("%s[%q]", path, name), ""); err != nil {
				return err
			}
		}
		if _, err := decoder.Token(); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	case reflect.Slice:
		if token != json.Delim('[') {
			return fmt.Errorf("%s must be an array", path)
		}
		for index := 0; decoder.More(); index++ {
			if err := wireValue(decoder, typ.Elem(), fmt.Sprintf("%s[%d]", path, index), ""); err != nil {
				return err
			}
		}
		if _, err := decoder.Token(); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	case reflect.String:
		value, ok := token.(string)
		if !ok || tag.Get("check") != "target-source" && strings.TrimSpace(value) == "" {
			return fmt.Errorf("%s must be a non-empty string", path)
		}
	case reflect.Int:
		value, ok := token.(json.Number)
		if !ok || !schemaTwo(value) {
			return fmt.Errorf("%s must be the integer 2", path)
		}
	case reflect.Bool:
		if _, ok := token.(bool); !ok {
			return fmt.Errorf("%s must be a boolean", path)
		}
	default:
		return fmt.Errorf("%s has unsupported manifest type %s", path, typ)
	}
	return nil
}

func schemaTwo(value json.Number) bool {
	// Discard overflow and underflow exponents before exact rational parsing;
	// their potentially enormous powers cannot equal the supported version.
	approx, err := strconv.ParseFloat(value.String(), 64)
	if err != nil || approx != 2 {
		return false
	}
	exact, ok := new(big.Rat).SetString(value.String())
	return ok && exact.Cmp(big.NewRat(2, 1)) == 0
}

func jsonField(field reflect.StructField) (name string, optional bool) {
	parts := strings.Split(field.Tag.Get("json"), ",")
	for _, option := range parts[1:] {
		optional = optional || option == "omitempty" || option == "omitzero"
	}
	return parts[0], optional
}
