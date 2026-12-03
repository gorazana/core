package catalogue

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestCatalogueIndexContainsPresentationAndSourceWithoutAcquisitionGraph(t *testing.T) {
	index := Index{Schema: IndexSchemaVersion, Version: "0.8.0", Modules: []IndexEntry{{
		Key: "orders", Group: "records", Path: "catalogue/records/orders", Kind: "business",
		Version: "1.2.3", Title: "Orders", Summary: "Order records",
	}}}
	raw, err := EncodeIndex(index)
	if err != nil {
		t.Fatal(err)
	}
	for _, removed := range []string{`"requires"`, `"enhances"`, `"area"`} {
		if bytes.Contains(raw, []byte(removed)) {
			t.Fatalf("index retained removed acquisition/presentation field %s: %s", removed, raw)
		}
	}
	got, err := DecodeIndex(bytes.NewReader(raw))
	if err != nil || !reflect.DeepEqual(got, index) {
		t.Fatalf("presentation or source identity failed round trip: %#v, %v", got, err)
	}
}

func TestCatalogueIndexRejectsHistoricalAcquisitionFields(t *testing.T) {
	for _, field := range []string{"requires", "enhances"} {
		var document map[string]any
		if err := json.Unmarshal([]byte(`{"schema":1,"version":"0.8.0","modules":[{"key":"orders","group":"records","path":"catalogue/records/orders","kind":"business","version":"1.2.3","title":"Orders","summary":"Order records"}]}`), &document); err != nil {
			t.Fatal(err)
		}
		document["modules"].([]any)[0].(map[string]any)[field] = []string{"identity"}
		raw, err := json.Marshal(document)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := DecodeIndex(bytes.NewReader(raw)); err == nil || !strings.Contains(err.Error(), "unknown field") {
			t.Fatalf("historical %s acquisition field was silently accepted: %v", field, err)
		}
	}
}
