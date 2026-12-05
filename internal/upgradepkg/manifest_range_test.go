package upgradepkg

import (
	"bytes"
	"encoding/json"
	"os"
	"strconv"
	"strings"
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

func TestSetCoreRangeUsesSharedGrammarForHistoricalManifests(t *testing.T) {
	for _, expr := range []string{"^0", "^0.0", "~1", ">=v0.8.0+source <0.9 || =2", "^0.8.1-rc.1", ">=0.8\t<0.9"} {
		t.Run("accepted/"+expr, func(t *testing.T) {
			got, err := SetCoreRange([]byte(historicalManifestFixture), "example.test/sample", expr)
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(expr)
			if err != nil {
				t.Fatal(err)
			}
			want := strings.Replace(historicalManifestFixture, `"^0.6.0"`, string(encoded), 1)
			if string(got) != want {
				t.Fatal("range writing changed unrelated historical bytes")
			}
		})
	}
	for _, expr := range []string{"", "^0.8 ||", ">=0.8\v<0.9", ">=0.8\u00a0<0.9"} {
		t.Run("rejected/"+expr, func(t *testing.T) {
			if _, err := SetCoreRange([]byte(historicalManifestFixture), "example.test/sample", expr); err == nil {
				t.Fatalf("historical range writer accepted %q", expr)
			}
			if expr == "" {
				return // Schema 1 could omit core; the migration adds its required range.
			}
			raw := strings.Replace(historicalManifestFixture, `"^0.6.0"`, strconv.Quote(expr), 1)
			if _, err := SetCoreRange([]byte(raw), "example.test/sample", "^0.8"); err == nil {
				t.Fatalf("historical decoder accepted %q", expr)
			}
		})
	}
}
