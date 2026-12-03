package upgradepkg

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

// Preserve the original full published-companion range-edit regression as the
// historical implementation moves out of the ordinary package consumer.
func TestSetCoreRangePreservesCompanionEnvelope(t *testing.T) {
	raw, err := os.ReadFile("testdata/schema1/published.json")
	if err != nil {
		t.Fatal(err)
	}
	const identity = "github.com/gorazana/defender"
	got, err := SetCoreRange(raw, identity, "^0.6")
	if err != nil {
		t.Fatal(err)
	}
	got, err = SetCoreRange(got, identity, "^2.0.0")
	if err != nil {
		t.Fatal(err)
	}
	var m struct{ Core string }
	if err := json.Unmarshal(got, &m); err != nil || m.Core != "^2.0.0" {
		t.Fatalf("updated companion %v: %v", m.Core, err)
	}
	restored := bytes.Replace(got, []byte("\n  \"core\": \"^2.0.0\","), nil, 1)
	if !bytes.Equal(raw, restored) {
		t.Fatal("other manifest metadata changed")
	}
}
