// Package catalogue checks declared package metadata and installation evidence.
package catalogue

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
)

// These helpers validate the independent lock, profile and index formats.
// Package declarations are decoded only by module/manifest.Decode.
func validateJSONValue(decoder *json.Decoder, typ reflect.Type, path string, allowEmptyString bool) error {
	// Optional pointer fields distinguish absent evidence from a captured
	// empty record. A present field must still satisfy its non-null shape.
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	token, err := decoder.Token()
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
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
		for i := 0; i < typ.NumField(); i++ {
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
			if err := validateJSONValue(decoder, field.Type, path+"."+name, field.Tag.Get("allowempty") == "true"); err != nil {
				return err
			}
		}
		if _, err := decoder.Token(); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		for i := 0; i < typ.NumField(); i++ {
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
			if err := validateJSONValue(decoder, typ.Elem(), fmt.Sprintf("%s[%q]", path, name), false); err != nil {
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
			if err := validateJSONValue(decoder, typ.Elem(), fmt.Sprintf("%s[%d]", path, index), false); err != nil {
				return err
			}
		}
		if _, err := decoder.Token(); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	case reflect.String:
		value, ok := token.(string)
		if !ok || (strings.TrimSpace(value) == "" && !(allowEmptyString && value == "")) {
			return fmt.Errorf("%s must be a non-empty string", path)
		}
	case reflect.Int, reflect.Uint, reflect.Uint64:
		if _, ok := token.(json.Number); !ok {
			return fmt.Errorf("%s must be an integer", path)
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

func jsonField(field reflect.StructField) (name string, optional bool) {
	parts := strings.Split(field.Tag.Get("json"), ",")
	for _, option := range parts[1:] {
		optional = optional || option == "omitempty" || option == "omitzero"
	}
	if parts[0] == "" {
		return field.Name, optional
	}
	return parts[0], optional
}
