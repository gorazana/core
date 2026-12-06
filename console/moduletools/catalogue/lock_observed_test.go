package catalogue

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func observedLockJSON(observed string) string {
	return `{"schema":1,"source":{"url":"https://example.test/core.git","ref":"v0.8.0"},"modulePath":"example.test/app","modules":{"alpha":{"origin":"local"},"local_notes":{"origin":"local","observed":` + observed + `}},"retired":{}}`
}

func TestLockObservedPreservesCapturedEmptyAndOrderedFacts(t *testing.T) {
	for _, observed := range []string{
		`{"names":[],"migrations":{"landlord":[],"tenant":[]}}`,
		`{"names":["notes.run","shared.legacy"],"migrations":{"landlord":["second","first"],"tenant":["parent","child"]}}`,
	} {
		t.Run(observed, func(t *testing.T) {
			lock, err := DecodeLock(strings.NewReader(observedLockJSON(observed)))
			if err != nil {
				t.Fatal(err)
			}
			if lock.Schema != 1 {
				t.Fatal("optional capture changed the persisted lock version")
			}
			encoded, err := json.Marshal(lock)
			if err != nil {
				t.Fatal(err)
			}
			var document struct {
				Modules map[string]map[string]json.RawMessage `json:"modules"`
			}
			if err := json.Unmarshal(encoded, &document); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(document.Modules["local_notes"]["observed"], []byte(observed)) {
				t.Fatalf("capture changed during round-trip: %s", document.Modules["local_notes"]["observed"])
			}
			if _, invented := document.Modules["alpha"]["observed"]; invented {
				t.Fatal("an uncaptured legacy entry gained an observation")
			}
			again, err := DecodeLock(bytes.NewReader(encoded))
			if err != nil || !reflect.DeepEqual(again, lock) {
				t.Fatalf("captured lock did not round-trip: %#v, %v", again, err)
			}
		})
	}
}

func TestLockObservedRejectsAmbiguousOrInvalidFacts(t *testing.T) {
	for name, observed := range map[string]string{
		"null":                 `null`,
		"empty object":         `{}`,
		"unknown":              `{"names":[],"migrations":{"landlord":[],"tenant":[]},"tables":[]}`,
		"case variant":         `{"Names":[],"migrations":{"landlord":[],"tenant":[]}}`,
		"repeated":             `{"names":[],"names":[],"migrations":{"landlord":[],"tenant":[]}}`,
		"null names":           `{"names":null,"migrations":{"landlord":[],"tenant":[]}}`,
		"missing names":        `{"migrations":{"landlord":[],"tenant":[]}}`,
		"null migrations":      `{"names":[],"migrations":null}`,
		"missing realm":        `{"names":[],"migrations":{"landlord":[]}}`,
		"renamed realm":        `{"names":[],"migrations":{"installation":[],"scoped":[]}}`,
		"null realm":           `{"names":[],"migrations":{"landlord":[],"tenant":null}}`,
		"repeated realm":       `{"names":[],"migrations":{"landlord":[],"tenant":[],"tenant":[]}}`,
		"duplicate names":      `{"names":["notes.run","notes.run"],"migrations":{"landlord":[],"tenant":[]}}`,
		"duplicate migrations": `{"names":[],"migrations":{"landlord":["same","same"],"tenant":[]}}`,
		"blank name":           `{"names":[""],"migrations":{"landlord":[],"tenant":[]}}`,
		"padded name":          `{"names":[" notes.run"],"migrations":{"landlord":[],"tenant":[]}}`,
		"control name":         `{"names":["notes.\u0085run"],"migrations":{"landlord":[],"tenant":[]}}`,
		"padded migration":     `{"names":[],"migrations":{"landlord":[],"tenant":["first "]}}`,
		"non-string migration": `{"names":[],"migrations":{"landlord":[],"tenant":[1]}}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := DecodeLock(strings.NewReader(observedLockJSON(observed))); err == nil {
				t.Fatal("invalid observation authorized a lock entry")
			}
		})
	}
}
