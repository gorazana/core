package manifest_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func TestRejectsMalformedWire(t *testing.T) {
	cases := map[string]string{
		"empty":                      "",
		"null":                       "null",
		"array":                      "[]",
		"scalar":                     "2",
		"truncated":                  `{"schema": 2,`,
		"second document":            sampleManifest + `{}`,
		"trailing garbage":           sampleManifest + `x`,
		"unknown field":              changed(t, `"schema": 2,`, `"schema": 2, "surprise": false,`),
		"case alias":                 changed(t, `"package":`, `"Package":`),
		"duplicate field":            changed(t, `"schema": 2,`, `"schema": 2, "schema": 2,`),
		"escaped duplicate":          changed(t, `"schema": 2,`, `"schema": 2, "sch\u0065ma": 2,`),
		"nested unknown":             changed(t, `"version": "1.2"`, `"version": "1.2", "extra": false`),
		"nested duplicate":           changed(t, `"version": "1.2"`, `"version": "1.2", "version": "1.3"`),
		"nested case alias":          changed(t, `"optional": true`, `"Optional": true`),
		"map duplicate":              changed(t, `"react": ["react.custom"]`, `"react": [], "react": []`),
		"map escaped duplicate":      changed(t, `"react": ["react.custom"]`, `"react": [], "re\u0061ct": []`),
		"null string":                changed(t, `"title": "sample.title"`, `"title": null`),
		"null bool":                  changed(t, `"protected": false`, `"protected": null`),
		"null array":                 changed(t, `"licences": ["resources/LICENSE"]`, `"licences": null`),
		"null object":                changed(t, `"storage": {"scoped": ["sample_rows"], "installation": []}`, `"storage": null`),
		"null item":                  changed(t, `[{"capability": "other.reader"}]`, `[null]`),
		"null map":                   changed(t, `"special": {"react": ["react.custom"]}`, `"special": null`),
		"null map list":              changed(t, `"react": ["react.custom"]`, `"react": null`),
		"string bool":                changed(t, `"protected": false`, `"protected": "false"`),
		"number string":              changed(t, `"title": "sample.title"`, `"title": 2`),
		"string schema":              changed(t, `"schema": 2`, `"schema": "2"`),
		"fractional schema":          changed(t, `"schema": 2`, `"schema": 2.1`),
		"old schema":                 changed(t, `"schema": 2`, `"schema": 1`),
		"future schema":              changed(t, `"schema": 2`, `"schema": 3`),
		"missing schema":             changed(t, `"schema": 2,`, ""),
		"missing package":            changed(t, `"package": "example.test/sample",`, ""),
		"missing capability version": changed(t, `, "version": "1.2"`, ""),
		"missing requirement range":  changed(t, `, "range": "^1"`, ""),
		"empty optional string":      changed(t, `"kind": "module"`, `"kind": ""`),
		"object default":             changed(t, `"default": false`, `"default": {}`),
		"array default":              changed(t, `"default": false`, `"default": []`),
		"old provides":               changed(t, `[{"capability": "consumer.reader", "version": "1.2"}]`, `{"bindings": [], "corePorts": []}`),
		"old conflicts":              changed(t, `[{"capability": "other.reader"}]`, `["other"]`),
		"old ui":                     changed(t, `"ui": {"pages": true, "special": {"react": ["react.custom"]}}`, `"ui": {"react": []}`),
		"old sync":                   changed(t, `"sync": {"events": ["sample.item.*"]}`, `"sync": {"entities": []}`),
		"removed env field":          changed(t, `"secret": false`, `"secret": false, "required": false`),
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := manifest.Decode(strings.NewReader(input))
			if err == nil {
				t.Fatal("invalid wire document accepted")
			}
			if got.Key != "" || got.Package != "" || len(got.Provides) != 0 {
				t.Fatalf("invalid document returned partial metadata: %#v", got)
			}
		})
	}
}

func TestRejectsRemovedFieldsEvenWhenEmpty(t *testing.T) {
	for _, field := range []string{
		"starter", "area", "defaultGroup", "vocabulary", "autoWith", "facades",
		"catalogue", "configRoot", "legacyNames", "data", "enhances", "runtimeRequires",
		"corePorts", "permissions", "settings", "routes", "registries", "launcher",
		"icons", "seeders", "migrations", "tables", "target",
	} {
		for _, empty := range []string{`null`, `[]`, `{}`, `""`} {
			t.Run(field+"/"+empty, func(t *testing.T) {
				input := changed(t, `"schema": 2,`, `"schema": 2, "`+field+`": `+empty+`, `)
				if _, err := manifest.Decode(strings.NewReader(input)); err == nil {
					t.Fatalf("removed field %q accepted", field)
				}
			})
		}
	}
}

func TestNumericSchemaMatchesJSONSchemaInteger(t *testing.T) {
	for _, number := range []string{"2", "2.0", "2e0", "0.2e1", "200e-2"} {
		t.Run(number, func(t *testing.T) {
			m := decode(t, changed(t, `"schema": 2`, `"schema": `+number))
			if m.Schema != 2 {
				t.Fatalf("schema = %d, want 2", m.Schema)
			}
		})
	}
	for _, number := range []string{"2.00000000000000000001", "2e1000000000", "2e-1000000000"} {
		t.Run(number, func(t *testing.T) {
			if _, err := manifest.Decode(strings.NewReader(changed(t, `"schema": 2`, `"schema": `+number))); err == nil {
				t.Fatal("schema value rounded or ignored")
			}
		})
	}
}

func TestOmittedDeclarationsRemainEmpty(t *testing.T) {
	const minimal = `{"schema":2,"key":"sample","package":"example.test/sample","version":"1.0.0","core":"^0.7","title":"sample.title","summary":"sample.summary"}`
	m := decode(t, minimal)
	if m.Kind != "" || m.Protected || m.Provides != nil || m.UI.Pages || m.Sync.Events != nil {
		t.Fatalf("omitted declarations acquired defaults: %#v", m)
	}
	if err := manifest.Validate(m); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "null") {
		t.Fatalf("omitted declarations emitted null: %s", raw)
	}
	decode(t, string(raw))
}
