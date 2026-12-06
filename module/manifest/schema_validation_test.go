package manifest_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/dlclark/regexp2"
	"github.com/gorazana/core/module/manifest"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// Validate the whole generated schema with an independent draft-2020-12
// validator and its ECMAScript engine. Go's regexp syntax is not JSON Schema's.
func compileSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	raw, err := manifest.Schema()
	if err != nil {
		t.Fatal(err)
	}
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	compiler := jsonschema.NewCompiler()
	compiler.UseRegexpEngine(func(pattern string) (jsonschema.Regexp, error) {
		re, err := regexp2.Compile(pattern, regexp2.ECMAScript)
		if err != nil {
			return nil, err
		}
		return schemaRegexp{Regexp: re, t: t}, nil
	})
	if err := compiler.AddResource("manifest.schema.json", document); err != nil {
		t.Fatal(err)
	}
	schema, err := compiler.Compile("manifest.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

type schemaRegexp struct {
	*regexp2.Regexp
	t *testing.T
}

func (r schemaRegexp) MatchString(value string) bool {
	matched, err := r.Regexp.MatchString(value)
	if err != nil {
		r.t.Fatalf("schema expression %q failed: %v", r.String(), err)
	}
	return matched
}

func assertSchemaAndDecode(t *testing.T, schema *jsonschema.Schema, input string, valid bool) {
	t.Helper()
	instance, err := jsonschema.UnmarshalJSON(strings.NewReader(input))
	if err != nil {
		t.Fatalf("schema test input is not JSON: %v", err)
	}
	if err := schema.Validate(instance); (err == nil) != valid {
		t.Errorf("schema: want valid = %t, got %v", valid, err)
	}
	if _, err := manifest.Decode(strings.NewReader(input)); (err == nil) != valid {
		t.Errorf("Decode: want valid = %t, got %v", valid, err)
	}
}

func TestSchemaAndDecodeAgreeOnWireValues(t *testing.T) {
	schema := compileSchema(t)
	for _, tc := range []struct {
		name, old, replacement string
		valid                  bool
	}{
		{"ordinary", `"schema": 2`, `"schema": 2`, true},
		{"integer decimal", `"schema": 2`, `"schema": 2.0`, true},
		{"integer exponent", `"schema": 2`, `"schema": 0.2e1`, true},
		{"fractional schema", `"schema": 2`, `"schema": 2.00000000000000000001`, false},
		{"old schema", `"schema": 2`, `"schema": 1`, false},
		{"unknown field", `"schema": 2`, `"schema": 2, "extra": null`, false},
		{"old field", `"schema": 2`, `"schema": 2, "runtimeRequires": []`, false},
		{"case alias", `"title":`, `"Title":`, false},
		{"missing field", `"title": "sample.title",`, ``, false},
		{"null declaration", `"sync": {"events": ["sample.item.*"]}`, `"sync": null`, false},
		{"bad bool", `"optional": true`, `"optional": "true"`, false},
		{"short key", `"key": "sample"`, `"key": "s"`, false},
		{"two-letter key", `"key": "sample"`, `"key": "sa"`, true},
		{"key final newline", `"key": "sample"`, `"key": "sample\n"`, false},
		{"package semver", `"version": "1.2.3"`, `"version": "1.2.3-rc.1+build.5"`, false},
		{"short package version", `"version": "1.2.3"`, `"version": "1.2"`, false},
		{"interface semver", `"version": "1.2"`, `"version": "1.2.3"`, false},
		{"dotted capability", `"consumer.reader"`, `"security.permissions.batch"`, true},
		{"bad capability", `"consumer.reader"`, `"consumer..reader"`, false},
		{"range alternatives", `"range": "^1"`, `"range": "^1 || >=2.0 <3"`, true},
		{"floating range", `"range": "^1"`, `"range": "latest"`, false},
		{"scalar default", `"default": false`, `"default": null`, true},
		{"object default", `"default": false`, `"default": {}`, false},
		{"duplicate licence", `"resources/LICENSE"`, `"resources/LICENSE", "resources/LICENSE"`, false},
		{"parent path", `"resources/LICENSE"`, `"resources/../LICENSE"`, false},
		{"absolute path", `"resources/LICENSE"`, `"/resources/LICENSE"`, false},
		{"path final newline", `"resources/LICENSE"`, `"resources/LICENSE\n"`, false},
		{"bad UI kit", `"react": [`, `"React": [`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertSchemaAndDecode(t, schema, changed(t, tc.old, tc.replacement), tc.valid)
		})
	}
}
