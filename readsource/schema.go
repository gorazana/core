package readsource

import (
	"fmt"
	"github.com/gorazana/core/contracts"
)

// ValidateSchema validates finite schema metadata independently of registration.
// allowMedia permits declarations, not access to actual media.
func ValidateSchema(schema contracts.DataSchema, allowMedia bool) error {
	if schema.ID == "" || len(schema.ID) > 160 || schema.Version < 1 || schema.Labels["en"] == "" {
		return fmt.Errorf("invalid schema identity")
	}
	ids := map[string]bool{}
	var fields func([]contracts.DataField, int) error
	var typ func(contracts.DataType, int) error
	typ = func(t contracts.DataType, depth int) error {
		if depth > 16 {
			return fmt.Errorf("schema nesting exceeds limit")
		}
		if t.Kind != contracts.DataObjectKind && len(t.Properties) > 0 {
			return fmt.Errorf("properties require object")
		}
		if t.Kind != contracts.DataCollectionKind && t.Items != nil {
			return fmt.Errorf("items require collection")
		}
		if t.Kind != contracts.DataReferenceKind && t.Reference != nil {
			return fmt.Errorf("reference target requires reference kind")
		}
		if len(t.Options) > 0 {
			switch t.Kind {
			case contracts.DataStringKind, contracts.DataBooleanKind, contracts.DataIntegerKind, contracts.DataDecimalKind, contracts.DataDateKind, contracts.DataTimeKind, contracts.DataDateTimeKind:
			default:
				return fmt.Errorf("allowed values require scalar kind")
			}
			for _, o := range t.Options {
				base := t
				base.Options = nil
				if ValidateValue(base, o.Value, false) != nil {
					return fmt.Errorf("invalid allowed value")
				}
			}
		}
		switch t.Kind {
		case contracts.DataStringKind, contracts.DataBooleanKind, contracts.DataIntegerKind, contracts.DataDecimalKind, contracts.DataDateKind, contracts.DataTimeKind, contracts.DataDateTimeKind:
		case contracts.DataMediaKind:
			if !allowMedia {
				return fmt.Errorf("media requires SourceMedia")
			}
		case contracts.DataReferenceKind:
			if t.Reference == nil || t.Reference.SourceID == "" || t.Reference.SchemaID == "" || t.Reference.SchemaVersion < 1 {
				return fmt.Errorf("invalid reference")
			}
		case contracts.DataObjectKind:
			return fields(t.Properties, depth+1)
		case contracts.DataCollectionKind:
			if t.Items == nil {
				return fmt.Errorf("collection missing item type")
			}
			return typ(*t.Items, depth+1)
		default:
			return fmt.Errorf("unknown data kind %q", t.Kind)
		}
		return nil
	}
	fields = func(list []contracts.DataField, depth int) error {
		keys := map[string]bool{}
		for _, f := range list {
			if len(ids) >= 1000 || f.ID == "" || f.Key == "" || ids[f.ID] || keys[f.Key] || f.Labels["en"] == "" {
				return fmt.Errorf("invalid/duplicate field %q", f.ID)
			}
			ids[f.ID] = true
			keys[f.Key] = true
			if f.Required && len(f.Default) > 0 {
				return fmt.Errorf("required field cannot have a default")
			}
			for _, v := range []contracts.DataValue{f.Default, f.Sample} {
				if len(v) > 0 && ValidateValue(f.Type, v, f.Nullable) != nil {
					return fmt.Errorf("invalid literal for field %q", f.ID)
				}
			}
			if err := typ(f.Type, depth); err != nil {
				return err
			}
		}
		return nil
	}
	if err := fields(schema.Fields, 0); err != nil {
		return err
	}

	return nil
}
