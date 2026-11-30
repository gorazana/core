package module

import (
	"reflect"
	"testing"
)

func TestCatalogueUIIsDefensiveAtDescriptorAndSnapshotBoundaries(t *testing.T) {
	d := Definition{Key: "alpha", Catalogue: CatalogueMetadata{UI: map[string][]string{"react": {"Designer"}, "vue": {}}}}
	copy := d.Metadata()
	copy.UI["react"][0] = "Changed"
	copy.UI["other"] = []string{}
	if !reflect.DeepEqual(d.Catalogue.UI, map[string][]string{"react": {"Designer"}, "vue": {}}) {
		t.Fatal("metadata copy mutated descriptor UI")
	}
	r := New("alpha")
	r.SetDescriptors([]Module{d})
	d.Catalogue.UI["react"][0] = "Changed"
	delete(d.Catalogue.UI, "vue")
	first, err := r.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first[0].Metadata.UI, map[string][]string{"react": {"Designer"}, "vue": {}}) {
		t.Fatal("descriptor mutation reached registry UI")
	}
	first[0].Metadata.UI["react"][0] = "ChangedAgain"
	delete(first[0].Metadata.UI, "vue")
	second, err := r.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(second[0].Metadata.UI, map[string][]string{"react": {"Designer"}, "vue": {}}) {
		t.Fatal("snapshot mutation reached registry UI")
	}
}
