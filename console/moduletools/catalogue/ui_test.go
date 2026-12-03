package catalogue

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func TestManifestUIRoundTripPreservesDeclaredKitsAndOmission(t *testing.T) {
	for _, special := range []string{"", `{}`, `{"react":[]}`, `{"react":["Designer","admin/ReportBuilder"],"vue":[]}`} {
		t.Run(special, func(t *testing.T) {
			input := payrollManifest
			var want map[string][]string
			if special != "" {
				if err := json.Unmarshal([]byte(special), &want); err != nil {
					t.Fatal(err)
				}
				input = strings.Replace(input, `"schema": 2,`, `"schema": 2,"ui":{"special":`+special+`},`, 1)
			}
			m, err := manifest.Decode(strings.NewReader(input))
			if err != nil || !reflect.DeepEqual(m.UI.Special, want) {
				t.Fatalf("decoded special pages = %#v, want %#v: %v", m.UI.Special, want, err)
			}
			raw, err := json.Marshal(m)
			if err != nil {
				t.Fatal(err)
			}
			again, err := manifest.Decode(strings.NewReader(string(raw)))
			if err != nil || !reflect.DeepEqual(again.UI.Special, want) {
				t.Fatalf("marshalled special pages = %#v, want %#v: %v", again.UI.Special, want, err)
			}
			if special == "" && strings.Contains(string(raw), `"ui":`) {
				t.Fatalf("omitted UI was invented: %s", raw)
			}
		})
	}
}

func TestManifestUIRejectsAmbiguousKits(t *testing.T) {
	for _, special := range []string{
		`null`, `[]`, `{"react":null}`, `{"react":"Designer"}`, `{"react":[1]}`,
		`{"react":[],"react":["Designer"]}`, `{"React":[]}`, `{"../react":[]}`,
		`{"react":["Designer","Designer"]}`, `{"react":[""]}`, `{"react":[" "]}`,
	} {
		t.Run(special, func(t *testing.T) {
			input := strings.Replace(payrollManifest, `"schema": 2,`, `"schema": 2,"ui":{"special":`+special+`},`, 1)
			if _, err := manifest.Decode(strings.NewReader(input)); err == nil {
				t.Fatal("invalid UI declaration accepted")
			}
		})
	}
}

func TestPublishedUIRefusesUnsafeSpecialPageNames(t *testing.T) {
	for _, name := range []string{"../Designer", "/Designer", "admin/../Designer", "admin//Designer", `admin\Designer`, "Designer.tsx", "Designer?raw", "Designer\x00", "C:/Designer"} {
		t.Run(name, func(t *testing.T) {
			pages, err := CheckUIFiles(t.TempDir(), map[string][]string{"react": {name}}, "react")
			if len(pages) != 0 || err == nil || !strings.Contains(err.Error(), "slash-separated logical page name") {
				t.Fatalf("unsafe name reached filesystem lookup: %v, %v", pages, err)
			}
		})
	}
}
