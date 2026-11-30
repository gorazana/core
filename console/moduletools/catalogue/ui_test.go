package catalogue

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestManifestUIRoundTripPreservesDeclaredKitsAndLegacyOmission(t *testing.T) {
	for _, declaration := range []string{"", `{}`, `{"react":[]}`, `{"react":["Designer","admin/ReportBuilder"],"vue":[]}`} {
		t.Run(declaration, func(t *testing.T) {
			input := payrollManifest
			if declaration != "" {
				input = strings.Replace(input, `"schema": 1,`, `"schema": 1,"ui":`+declaration+`,`, 1)
			}
			manifest, err := DecodeManifest(strings.NewReader(input))
			if err != nil {
				t.Fatal(err)
			}
			raw, err := json.Marshal(manifest)
			if err != nil {
				t.Fatal(err)
			}
			var got map[string]json.RawMessage
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatal(err)
			}
			if declaration == "" {
				if _, present := got["ui"]; present {
					t.Fatal("legacy metadata acquired an invented UI declaration")
				}
				return
			}
			var want, actual map[string][]string
			if err := json.Unmarshal([]byte(declaration), &want); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(got["ui"], &actual); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(actual, want) {
				t.Fatalf("UI declaration = %#v, want %#v", actual, want)
			}
		})
	}
}

func TestManifestUIRejectsAmbiguousKitsAndUnsafePageNames(t *testing.T) {
	for _, declaration := range []string{
		`null`, `[]`, `{"react":null}`, `{"react":"Designer"}`, `{"react":[1]}`,
		`{"react":[],"react":["Designer"]}`, `{"React":[]}`, `{"../react":[]}`,
		`{"react":["Designer","Designer"]}`, `{"react":[""]}`, `{"react":[" "]}`,
		`{"react":["../Designer"]}`, `{"react":["/Designer"]}`, `{"react":["admin/../Designer"]}`,
		`{"react":["admin//Designer"]}`, `{"react":["admin\\Designer"]}`, `{"react":["Designer.tsx"]}`,
		`{"react":["Designer?raw"]}`, `{"react":["Designer\u0000"]}`, `{"react":["C:/Designer"]}`,
	} {
		t.Run(declaration, func(t *testing.T) {
			input := strings.Replace(payrollManifest, `"schema": 1,`, `"schema": 1,"ui":`+declaration+`,`, 1)
			if _, err := DecodeManifest(strings.NewReader(input)); err == nil {
				t.Fatal("invalid UI declaration accepted")
			}
		})
	}
}
