package catalogue

import (
	"strings"
	"testing"
)

func TestPackageFacadesFollowProvidedBindings(t *testing.T) {
	manifest, err := DecodeManifest(strings.NewReader(payrollManifest))
	if err != nil {
		t.Fatal(err)
	}
	manifest.Facades = map[string]string{"Runs": "payroll.runs"}
	if err = manifest.Validate(); err != nil {
		t.Fatal(err)
	}
	for key, value := range map[string]string{"runs": "payroll.runs", "Runs": "other.service", "Pay/Runs": "payroll.runs"} {
		manifest.Facades = map[string]string{key: value}
		if err := manifest.Validate(); err == nil {
			t.Fatalf("accepted invalid facade %q -> %q", key, value)
		}
	}
}
