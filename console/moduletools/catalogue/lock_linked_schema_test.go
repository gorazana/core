package catalogue

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/dlclark/regexp2"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

type linkedLockSchemaRegexp struct{ *regexp2.Regexp }

func (r linkedLockSchemaRegexp) MatchString(value string) bool {
	matched, err := r.Regexp.MatchString(value)
	return err == nil && matched
}

func TestLinkedLockSchema(t *testing.T) {
	raw, err := os.ReadFile("schema/lock.schema.json")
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
		return linkedLockSchemaRegexp{re}, err
	})
	if err := compiler.AddResource("lock.schema.json", document); err != nil {
		t.Fatal(err)
	}
	schema, err := compiler.Compile("lock.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		entry string
		valid bool
	}{
		{`{"origin":"linked","from":"../checkout"}`, true},
		{`{"origin":"linked","from":"/work/checkout","group":"records"}`, true},
		{`{"origin":"linked","from":"../checkout","group":""}`, true},
		{`{"origin":"linked"}`, false},
		{`{"origin":"linked","from":""}`, false},
		{`{"origin":"linked","from":"../checkout/"}`, false},
		{`{"origin":"linked","from":"../checkout","version":"1.0.0"}`, false},
		{`{"origin":"linked","from":"../checkout","files":{}}`, false},
		{`{"origin":"linked","from":"../checkout","source":{"url":"https://example.test/repo.git","ref":"main"}}`, false},
		{`{"origin":"catalogue","from":"../checkout","version":"1.0.0"}`, false},
		{`{"origin":"catalogue","from":"catalogue/records/notes","version":"1.0.0"}`, true},
	} {
		t.Run(tc.entry, func(t *testing.T) {
			input := `{"schema":1,"source":{"url":"https://example.test/core.git","ref":"v0.8.0"},"modulePath":"example.test/app","modules":{"notes":` + tc.entry + `},"retired":{}}`
			instance, err := jsonschema.UnmarshalJSON(strings.NewReader(input))
			if err != nil {
				t.Fatal(err)
			}
			if err := schema.Validate(instance); (err == nil) != tc.valid {
				t.Fatalf("valid = %v, want %v: %v", err == nil, tc.valid, err)
			}
		})
	}
}
