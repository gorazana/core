package catalogue

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func TestPackageFacadesAreNotManifestMetadata(t *testing.T) {
	declaration := declaredCheckFixture(t, "payroll", `"provides":[{"capability":"payroll.runs","version":"1.0"}]`)
	raw, err := json.Marshal(declaration)
	if err != nil {
		t.Fatal(err)
	}
	for _, facade := range []string{`{}`, `{"Runs":"payroll.runs"}`, `{"runs":"payroll.runs"}`, `{"Runs":"other.service"}`, `{"Pay/Runs":"payroll.runs"}`} {
		input := strings.TrimSuffix(string(raw), "}") + `,"facades":` + facade + `}`
		if _, err := manifest.Decode(strings.NewReader(input)); err == nil {
			t.Fatalf("removed facade metadata was accepted: %s", facade)
		}
	}
}
