package catalogue

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/module"
)

func TestUIExportPreservesLiveParityAndIsIndependentOfDescriptor(t *testing.T) {
	for _, ui := range []map[string][]string{nil, {}, {"react": {}}, {"react": {"Designer", "admin/ReportBuilder"}, "vue": {}}} {
		s := exportFixture("alpha")
		s.Metadata.UI = ui
		manifests, err := BuildManifests([]module.ModuleSnapshot{s}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(manifests[0].UI, ui) {
			t.Fatalf("UI export = %#v, want %#v", manifests[0].UI, ui)
		}
		raw, err := json.Marshal(manifests[0])
		if err != nil {
			t.Fatal(err)
		}
		saved, err := DecodeManifest(strings.NewReader(string(raw)))
		if err != nil {
			t.Fatal(err)
		}
		live, err := DecodeDescriptions(strings.NewReader("[" + string(raw) + "]"))
		if err != nil {
			t.Fatal(err)
		}
		result := compareLive([]InventoryEntry{{Key: "alpha", Path: "modules/records/alpha", Manifest: &saved}}, live)
		if result.State != "passed" {
			t.Fatalf("saved UI drifted from live export: %#v", result)
		}
		if ui != nil {
			manifests[0].UI["another"] = []string{}
			if _, present := ui["another"]; present {
				t.Fatal("export shares UI map with descriptor")
			}
		}
		if len(ui["react"]) > 0 {
			manifests[0].UI["react"][0] = "Changed"
			if ui["react"][0] != "Designer" {
				t.Fatal("export shares special-page slice with descriptor")
			}
		}
	}
}
