package upgradepkg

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

// jsonValue keeps source offsets before any conversion, including decoded
// object keys so escaped aliases cannot hide duplicate fields.
type jsonValue struct {
	start, end int
	value      json.Token
	fields     map[string]*jsonValue
	order      []string
	items      []*jsonValue
}

func parseManifestJSON(raw []byte) (*jsonValue, error) {
	if !utf8.Valid(raw) {
		return nil, fmt.Errorf("manifest must be valid UTF-8")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	root, err := readManifestJSON(d, raw, 0)
	if err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		if err != nil {
			return nil, fmt.Errorf("after manifest: %w", err)
		}
		return nil, fmt.Errorf("manifest must contain one JSON document")
	}
	if root.fields == nil {
		return nil, fmt.Errorf("manifest must be an object")
	}
	return root, nil
}

func readManifestJSON(d *json.Decoder, raw []byte, depth int) (*jsonValue, error) {
	if depth > 128 {
		return nil, fmt.Errorf("manifest exceeds the supported JSON nesting depth")
	}
	start := int(d.InputOffset())
	for start < len(raw) && strings.ContainsRune(" \t\r\n,:", rune(raw[start])) {
		start++
	}
	value, err := d.Token()
	if err != nil {
		return nil, fmt.Errorf("decode manifest: %w", err)
	}
	node := &jsonValue{start: start, value: value}
	switch value {
	case json.Delim('{'):
		node.fields = map[string]*jsonValue{}
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return nil, err
			}
			name, ok := key.(string)
			if !ok {
				return nil, fmt.Errorf("manifest object key must be a string")
			}
			if _, found := node.fields[name]; found {
				return nil, fmt.Errorf("manifest repeats field %q", name)
			}
			child, err := readManifestJSON(d, raw, depth+1)
			if err != nil {
				return nil, err
			}
			node.fields[name] = child
			node.order = append(node.order, name)
		}
		if _, err := d.Token(); err != nil {
			return nil, err
		}
	case json.Delim('['):
		node.items = []*jsonValue{}
		for d.More() {
			child, err := readManifestJSON(d, raw, depth+1)
			if err != nil {
				return nil, err
			}
			node.items = append(node.items, child)
		}
		if _, err := d.Token(); err != nil {
			return nil, err
		}
	}
	node.end = int(d.InputOffset())
	return node, nil
}

func (node *jsonValue) at(names ...string) *jsonValue {
	for _, name := range names {
		if node == nil {
			return nil
		}
		node = node.fields[name]
	}
	return node
}

func manifestSchema(root *jsonValue) (string, error) {
	node := root.at("schema")
	if node == nil {
		return "", fmt.Errorf("manifest.schema is required")
	}
	number, ok := node.value.(json.Number)
	if !ok {
		return "", fmt.Errorf("manifest.schema must be an integer")
	}
	// Bound exponent work before exact parsing; no JSON number is converted
	// through float64 into the manifest's preserved environment defaults.
	approx, err := strconv.ParseFloat(number.String(), 64)
	if err != nil || approx < 0 || approx > 1e9 {
		return "", fmt.Errorf("manifest.schema must be a supported nonnegative integer")
	}
	exact, ok := new(big.Rat).SetString(number.String())
	if !ok || !exact.IsInt() {
		return "", fmt.Errorf("manifest.schema must be an integer")
	}
	return exact.Num().String(), nil
}

func validateHistoricalShape(node *jsonValue, typ reflect.Type, path string) error {
	if typ == reflect.TypeFor[json.RawMessage]() {
		if node.fields != nil || node.items != nil {
			return fmt.Errorf("%s must be a scalar JSON default", path)
		}
		return nil
	}
	switch typ.Kind() {
	case reflect.Struct:
		if node.fields == nil {
			return fmt.Errorf("%s must be an object", path)
		}
		fields := map[string]reflect.StructField{}
		for i := range typ.NumField() {
			field := typ.Field(i)
			name, _ := manifestJSONField(field)
			fields[name] = field
		}
		for _, name := range node.order {
			field, ok := fields[name]
			if !ok {
				return fmt.Errorf("%s.%s is an unknown field", path, name)
			}
			if err := validateHistoricalShape(node.fields[name], field.Type, path+"."+name); err != nil {
				return err
			}
		}
		for i := range typ.NumField() {
			name, optional := manifestJSONField(typ.Field(i))
			if !optional && node.fields[name] == nil {
				return fmt.Errorf("%s.%s is required", path, name)
			}
		}
	case reflect.Map:
		if node.fields == nil {
			return fmt.Errorf("%s must be an object", path)
		}
		for _, name := range node.order {
			if err := validateHistoricalShape(node.fields[name], typ.Elem(), fmt.Sprintf("%s[%q]", path, name)); err != nil {
				return err
			}
		}
	case reflect.Slice:
		if node.items == nil {
			return fmt.Errorf("%s must be an array", path)
		}
		seen := map[string]bool{}
		for i, child := range node.items {
			if err := validateHistoricalShape(child, typ.Elem(), fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
			if value, ok := child.value.(string); ok {
				if seen[value] {
					return fmt.Errorf("%s repeats %q", path, value)
				}
				seen[value] = true
			}
		}
	case reflect.String:
		if value, ok := node.value.(string); !ok || strings.TrimSpace(value) == "" {
			return fmt.Errorf("%s must be a non-empty string", path)
		}
	case reflect.Int:
		if value, ok := node.value.(json.Number); !ok {
			return fmt.Errorf("%s must be an integer", path)
		} else if _, err := strconv.Atoi(value.String()); err != nil {
			return fmt.Errorf("%s must be an integer", path)
		}
	case reflect.Bool:
		if _, ok := node.value.(bool); !ok {
			return fmt.Errorf("%s must be a boolean", path)
		}
	default:
		return fmt.Errorf("%s has unsupported wire type %s", path, typ)
	}
	return nil
}

func manifestJSONField(field reflect.StructField) (string, bool) {
	parts := strings.Split(field.Tag.Get("json"), ",")
	return parts[0], len(parts) > 1
}
