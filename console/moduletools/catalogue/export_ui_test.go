package catalogue

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func TestUISavedAndLiveDeclarationsKeepIndependentSpecialPageLists(t *testing.T) {
	for _, ui := range []map[string][]string{nil, {}, {"react": {}}, {"react": {"Designer", "admin/ReportBuilder"}, "vue": {}}} {
		descriptor, err := manifest.Decode(strings.NewReader(payrollManifest))
		if err != nil {
			t.Fatal(err)
		}
		descriptor.UI.Special = ui
		wire, err := json.Marshal(descriptor)
		if err != nil {
			t.Fatal(err)
		}
		saved, err := manifest.Decode(bytes.NewReader(wire))
		if err != nil {
			t.Fatal(err)
		}
		live, err := DecodeDescriptions(strings.NewReader("[" + string(wire) + "]"))
		if err != nil || len(live) != 1 || !reflect.DeepEqual(live[0].UI.Special, ui) {
			t.Fatalf("live pages = %#v, want %#v: %v", live, ui, err)
		}
		entries := []InventoryEntry{{Key: saved.Key, Path: "modules/payroll", Manifest: &saved}}
		if result := compareLive(entries, live); result.State != "passed" {
			t.Fatalf("saved special pages drifted from live: %#v", result)
		}
		if ui != nil {
			live[0].UI.Special["another"] = []string{}
			if _, present := saved.UI.Special["another"]; present {
				t.Fatal("saved and live readers share a UI map")
			}
			if result := compareLive(entries, live); result.State != "failed" || len(result.Diagnostics) != 1 || result.Diagnostics[0].Code != "live.drift" {
				t.Fatalf("changed live UI was not diagnosed: %+v", result)
			}
		}
		if len(ui["react"]) > 0 {
			live[0].UI.Special["react"][0] = "Changed"
			if saved.UI.Special["react"][0] != "Designer" || ui["react"][0] != "Designer" {
				t.Fatal("live reader shares the saved descriptor's special-page slice")
			}
		}
	}
}
