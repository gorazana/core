package manifest

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// Schema generates a draft-2020-12 JSON Schema from Manifest's Go declaration
// and validation tags. Callers own the returned bytes. Duplicate wire keys and
// duplicate declaration names additionally require Decode's validation.
func Schema() ([]byte, error) {
	schema, err := schemaType(reflect.TypeFor[Manifest](), reflect.StructTag(""))
	if err != nil {
		return nil, err
	}
	schema["$schema"] = "https://json-schema.org/draft/2020-12/schema"
	schema["title"] = "Module manifest, schema 2"
	schema["$comment"] = "Generated from module/manifest.Manifest. Decode also rejects duplicate JSON keys, duplicate capability, environment or target mode names whose other fields differ, and overlapping target destinations. Provider selection, ownership, repository identity and file existence are checked by their consumers, never by this parser."
	schema["if"] = schemaObject{"properties": schemaObject{"kind": schemaObject{"const": "target"}}, "required": []string{"kind"}}
	schema["then"] = schemaObject{"required": []string{"target"}}
	schema["else"] = schemaObject{"not": schemaObject{"required": []string{"target"}}}
	schema["allOf"] = []schemaObject{schemaKeyIdentity()}
	raw, err := json.MarshalIndent(schema, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode manifest schema: %w", err)
	}
	return append(raw, '\n'), nil
}

type schemaObject map[string]any

func schemaKeyIdentity() schemaObject {
	names := make([]string, 0, len(reservedNameReasons)+len(reservedKeyReasons))
	for name := range reservedNameReasons {
		names = append(names, name)
	}
	for name := range reservedKeyReasons {
		names = append(names, name)
	}
	slices.Sort(names)
	return schemaObject{
		"if": schemaObject{
			"properties": schemaObject{"package": schemaObject{"const": CorePackage}},
			"required":   []string{"package"},
		},
		"then": schemaObject{"properties": schemaObject{"key": schemaObject{"const": "core"}}},
		"else": schemaObject{"properties": schemaObject{"key": schemaObject{"not": schemaObject{"enum": names}}}},
	}
}

// Go's TrimSpace uses Unicode White_Space. ECMAScript's \S differs for NEL
// and the byte-order mark, so the generated schema spells out the same set.
const nonBlankPattern = "[^\u0009-\u000d\u0020\u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]"

func schemaType(typ reflect.Type, tag reflect.StructTag) (schemaObject, error) {
	if typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if typ == reflect.TypeFor[APIVersion]() {
		return schemaString("interface-version"), nil
	}
	if typ == reflect.TypeFor[json.RawMessage]() {
		return schemaObject{
			"type":        []string{"string", "number", "boolean", "null"},
			"description": "Static scalar default only. Omission differs from explicit null, false, zero and empty string. Deployment values are never resolved.",
		}, nil
	}
	switch typ.Kind() {
	case reflect.Struct:
		properties := schemaObject{}
		var required []string
		for i := range typ.NumField() {
			field := typ.Field(i)
			name, optional := jsonField(field)
			child, err := schemaType(field.Type, field.Tag)
			if err != nil {
				return nil, fmt.Errorf("schema field %s: %w", name, err)
			}
			properties[name] = child
			if !optional {
				required = append(required, name)
			}
		}
		if typ == reflect.TypeFor[target]() {
			properties["files"].(schemaObject)["maxItems"] = 512
			properties["modes"].(schemaObject)["minItems"] = 1
		}
		schema := schemaObject{"type": "object", "properties": properties, "additionalProperties": false}
		if len(required) > 0 {
			schema["required"] = required
		}
		return schema, nil
	case reflect.Slice:
		itemTag := reflect.StructTag(fmt.Sprintf("check:%q", tag.Get("items")))
		items, err := schemaType(typ.Elem(), itemTag)
		if err != nil {
			return nil, err
		}
		schema := schemaObject{"type": "array", "items": items}
		if tag.Get("unique") != "" {
			schema["uniqueItems"] = true
		}
		return schema, nil
	case reflect.Map:
		if typ.Key().Kind() != reflect.String {
			return nil, fmt.Errorf("unsupported manifest map key type %s", typ.Key())
		}
		values, err := schemaType(typ.Elem(), reflect.StructTag(`unique:"true"`))
		if err != nil {
			return nil, err
		}
		return schemaObject{"type": "object", "propertyNames": schemaString(tag.Get("keys")), "additionalProperties": values}, nil
	case reflect.String:
		return schemaString(tag.Get("check")), nil
	case reflect.Int:
		return schemaObject{"type": "integer", "const": 2}, nil
	case reflect.Bool:
		return schemaObject{"type": "boolean"}, nil
	default:
		return nil, fmt.Errorf("unsupported manifest schema type %s", typ)
	}
}

func schemaString(check string) schemaObject {
	schema := schemaObject{"type": "string", "minLength": 1, "pattern": nonBlankPattern}
	var pattern string
	if check == "target-source" {
		delete(schema, "pattern")
	}
	if check == "path" || check == "target-source" || check == "target-destination" {
		pattern = pathPattern
	} else if value := checkPattern(check); value != nil {
		pattern = value.String()
	}
	if pattern != "" {
		// Some schema validators let $ match before a final newline. The
		// negative lookahead preserves Go's exact end-of-input semantics.
		schema["allOf"] = []schemaObject{{"pattern": strings.TrimSuffix(pattern, "$") + `$(?![\s\S])`}}
	}
	if check == "target-destination" {
		schema["allOf"] = append(schema["allOf"].([]schemaObject), schemaObject{"pattern": strings.TrimSuffix(targetDestinationPattern, "$") + `$(?![\s\S])`})
	}
	return schema
}
