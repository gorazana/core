package manifest_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func TestDecodeRejectsInvalidUTF8(t *testing.T) {
	for _, old := range []string{"sample.title", "react.custom", "SAMPLE_MODE"} {
		t.Run(old, func(t *testing.T) {
			input := changed(t, old, "invalid"+string([]byte{0xff}))
			m, err := manifest.Decode(strings.NewReader(input))
			if err == nil || !reflect.DeepEqual(m, manifest.Manifest{}) {
				t.Fatalf("malformed text silently changed: %#v (%v)", m, err)
			}
		})
	}
}

func TestValidateRejectsInvalidUTF8(t *testing.T) {
	m := decode(t, sampleManifest)
	m.Title = string([]byte{0xff})
	m.Env[0].Default = append([]byte{'"'}, 0xff, '"')
	err := manifest.Validate(m)
	if err == nil || !strings.Contains(err.Error(), "manifest.title") || !strings.Contains(err.Error(), "manifest.env[0].default") {
		t.Fatalf("malformed Go values accepted or silently changed: %v", err)
	}
}

func TestSchemaWhitespaceMatchesDecode(t *testing.T) {
	schema := compileSchema(t)
	for _, tc := range []struct {
		name, value string
		valid       bool
	}{
		{"space", " ", false}, {"next line", "\u0085", false}, {"no-break space", "\u00a0", false},
		{"wide space", "\u3000", false}, {"byte-order mark", "\ufeff", true}, {"ordinary", "text", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			literal, err := json.Marshal(tc.value)
			if err != nil {
				t.Fatal(err)
			}
			for _, field := range []string{`"sample.title"`, `"resources/LICENSE"`} {
				t.Run(field, func(t *testing.T) {
					assertSchemaAndDecode(t, schema, changed(t, field, string(literal)), tc.valid)
				})
			}
		})
	}
}
