package packageownership

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"strings"
)

func decode(raw []byte) (State, error) {
	var state State
	decoder := json.NewDecoder(bytes.NewReader(raw))
	var document json.RawMessage
	if err := decoder.Decode(&document); err != nil {
		return state, fmt.Errorf("read %s: %w", Path, err)
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != io.EOF {
		return state, fmt.Errorf("%s must contain one JSON document", Path)
	}
	shape := json.NewDecoder(bytes.NewReader(document))
	if err := checkObjectKeys(shape, reflect.TypeFor[State](), Path); err != nil {
		return state, err
	}
	if err := json.Unmarshal(document, &state); err != nil {
		return state, fmt.Errorf("read %s: %w", Path, err)
	}
	return state, nil
}

// Inspect decoded keys before ordinary unmarshalling can accept a case alias
// or overwrite an earlier map entry. The wire field names come from State and
// Record themselves, so there is no separate ownership-field inventory.
func checkObjectKeys(decoder *json.Decoder, typ reflect.Type, location string) error {
	if typ.Kind() != reflect.Struct && typ.Kind() != reflect.Map {
		var value json.RawMessage
		return decoder.Decode(&value)
	}
	start, err := decoder.Token()
	if err != nil {
		return fmt.Errorf("%s: %w", location, err)
	}
	// Preserve the existing optional targetFiles:null representation. Required
	// values (including files and sourceFiles) are checked after decoding.
	if start == nil {
		return nil
	}
	if start != json.Delim('{') {
		return fmt.Errorf("%s must be an object", location)
	}
	fields := map[string]reflect.Type{}
	if typ.Kind() == reflect.Struct {
		for i := range typ.NumField() {
			field := typ.Field(i)
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			fields[name] = field.Type
		}
	}
	seen := map[string]bool{}
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return fmt.Errorf("%s: %w", location, err)
		}
		name, ok := key.(string)
		if !ok {
			return fmt.Errorf("%s object key must be a string", location)
		}
		if seen[name] {
			return fmt.Errorf("%s repeats field %q", location, name)
		}
		seen[name] = true
		var element reflect.Type
		if typ.Kind() == reflect.Struct {
			var known bool
			element, known = fields[name]
			if !known {
				return fmt.Errorf("%s has unknown field %q", location, name)
			}
		} else {
			element = typ.Elem()
		}
		if err := checkObjectKeys(decoder, element, fmt.Sprintf("%s[%q]", location, name)); err != nil {
			return err
		}
	}
	_, err = decoder.Token()
	return err
}
