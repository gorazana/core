package readsource

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"time"

	"github.com/gorazana/core/contracts"
)

var integerLiteral = regexp.MustCompile(`^-?(0|[1-9][0-9]*)$`)
var decimalLiteral = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?$`)

// ValidateValue checks a bounded literal against its declared wire type. It
// never fetches references/media, evaluates expressions or applies defaults.
func ValidateValue(t contracts.DataType, value contracts.DataValue, nullable bool) error {
	if len(value) == 0 || len(value) > 1<<20 || !json.Valid(value) {
		return fmt.Errorf("invalid or oversized data literal")
	}
	return validateValue(t, value, nullable, 0)
}
func validateValue(t contracts.DataType, v contracts.DataValue, nullable bool, depth int) error {
	if depth > 16 {
		return fmt.Errorf("literal nesting exceeds limit")
	}
	if bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
		if nullable {
			return nil
		}
		return fmt.Errorf("null is not allowed")
	}
	if len(t.Options) > 0 {
		match := false
		for _, option := range t.Options {
			if equalScalarOption(t.Kind, v, option.Value) {
				match = true
				break
			}
		}
		if !match {
			return fmt.Errorf("value is not an allowed option")
		}
	}
	switch t.Kind {
	case contracts.DataBooleanKind:
		var b bool
		if err := json.Unmarshal(v, &b); err != nil {
			return err
		}
	case contracts.DataObjectKind:
		var object map[string]contracts.DataValue
		if err := json.Unmarshal(v, &object); err != nil || object == nil {
			return fmt.Errorf("expected object")
		}
		known := map[string]bool{}
		for _, f := range t.Properties {
			known[f.Key] = true
			child, ok := object[f.Key]
			if !ok {
				if f.Required {
					return fmt.Errorf("required field %q is missing", f.Key)
				}
				continue
			}
			if err := validateValue(f.Type, child, f.Nullable, depth+1); err != nil {
				return err
			}
		}
		for key := range object {
			if !known[key] {
				return fmt.Errorf("unknown object field %q", key)
			}
		}
	case contracts.DataCollectionKind:
		if t.Items == nil {
			return fmt.Errorf("missing item schema")
		}
		var items []contracts.DataValue
		if err := json.Unmarshal(v, &items); err != nil || items == nil || len(items) > 10000 {
			return fmt.Errorf("invalid/oversized collection")
		}
		for _, item := range items {
			if err := validateValue(*t.Items, item, false, depth+1); err != nil {
				return err
			}
		}
	default:
		var text string
		if err := json.Unmarshal(v, &text); err != nil {
			return err
		}
		switch t.Kind {
		case contracts.DataStringKind, contracts.DataMediaKind, contracts.DataReferenceKind:
		case contracts.DataIntegerKind:
			if !integerLiteral.MatchString(text) {
				return fmt.Errorf("invalid integer")
			}
		case contracts.DataDecimalKind:
			if !decimalLiteral.MatchString(text) {
				return fmt.Errorf("invalid decimal")
			}
		case contracts.DataDateKind:
			if _, err := time.Parse("2006-01-02", text); err != nil {
				return err
			}
		case contracts.DataTimeKind:
			if _, err := time.Parse("15:04:05", text); err != nil {
				return err
			}
		case contracts.DataDateTimeKind:
			if _, err := time.Parse(time.RFC3339Nano, text); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unknown data kind %q", t.Kind)
		}
	}
	return nil
}

// Compare decoded scalar values, not their JSON spelling. Decimal/integer wire
// strings retain exact semantics ("1" differs from "1.0"); escape variants of
// the same string compare equal. No numeric or boolean coercion is performed.
func equalScalarOption(kind string, left, right contracts.DataValue) bool {
	if bytes.Equal(bytes.TrimSpace(left), []byte("null")) || bytes.Equal(bytes.TrimSpace(right), []byte("null")) {
		return false
	}
	if kind == contracts.DataBooleanKind {
		var a, b bool
		return json.Unmarshal(left, &a) == nil && json.Unmarshal(right, &b) == nil && a == b
	}
	var a, b string
	return json.Unmarshal(left, &a) == nil && json.Unmarshal(right, &b) == nil && a == b
}
