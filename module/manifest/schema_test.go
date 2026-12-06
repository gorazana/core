package manifest_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

var updateSchema = flag.Bool("update-schema", false, "regenerate module/manifest/schema/module.schema.json")

func TestSchemaDescribesFinalWireContract(t *testing.T) {
	raw, err := manifest.Schema()
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatalf("schema is not JSON: %v", err)
	}
	if schema["$schema"] != "https://json-schema.org/draft/2020-12/schema" || schema["type"] != "object" || schema["additionalProperties"] != false {
		t.Fatalf("schema does not describe a strict object: %#v", schema)
	}
	properties := object(t, schema["properties"])
	names := make([]string, 0, len(properties))
	for name := range properties {
		names = append(names, name)
	}
	slices.Sort(names)
	wantNames := []string{"conflicts", "core", "env", "key", "kind", "licences", "package", "protected", "provides", "requires", "schema", "storage", "summary", "sync", "target", "title", "ui", "version"}
	if !reflect.DeepEqual(names, wantNames) {
		t.Fatalf("wire fields = %v, want %v", names, wantNames)
	}
	version := object(t, properties["schema"])
	if version["type"] != "integer" || version["const"] != float64(2) {
		t.Fatalf("schema version is not exactly integer 2: %#v", version)
	}
	if _, hasDefault := object(t, properties["kind"])["default"]; hasDefault {
		t.Fatal("schema invented a kind default")
	}
	requirement := object(t, object(t, properties["requires"])["items"])
	if !reflect.DeepEqual(requirement["required"], []any{"capability", "range"}) || requirement["additionalProperties"] != false {
		t.Fatalf("requirement presence rules changed: %#v", requirement)
	}
	environment := object(t, object(t, properties["env"])["items"])
	envProperties := object(t, environment["properties"])
	if _, exists := envProperties["required"]; exists {
		t.Fatal("removed environment field retained")
	}
	defaults := object(t, envProperties["default"])
	if !reflect.DeepEqual(defaults["type"], []any{"string", "number", "boolean", "null"}) {
		t.Fatalf("environment defaults must remain scalar: %#v", defaults)
	}
	if !reflect.DeepEqual(environment["required"], []any{"name"}) {
		t.Fatalf("environment presence rules changed: %#v", environment)
	}
}

func object(t *testing.T, value any) map[string]any {
	t.Helper()
	result, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("expected schema object, got %#v", value)
	}
	return result
}

func TestGeneratedSchema(t *testing.T) {
	got, err := manifest.Schema()
	if err != nil {
		t.Fatal(err)
	}
	const filename = "schema/module.schema.json"
	if *updateSchema {
		if err := os.MkdirAll("schema", 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, got, 0644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("generated schema differs; run go test ./module/manifest -run TestGeneratedSchema -update-schema and review the schema change")
	}
}

func TestSchemaResultIsIndependent(t *testing.T) {
	first, err := manifest.Schema()
	if err != nil || len(first) == 0 {
		t.Fatalf("schema unavailable: %v", err)
	}
	first[0] = '!'
	second, err := manifest.Schema()
	if err != nil || !json.Valid(second) {
		t.Fatalf("caller mutation corrupted a later schema result: %v", err)
	}
}
