package module

import "testing"

type compatibilityDescriptor struct{ Definition }

func (compatibilityDescriptor) PackageManifestData() []byte {
	return []byte(`{"core":"^0.5 || ^0.6","facades":{"Runs":"payroll.runs"}}`)
}

func TestStandaloneDescriptorPackageAPI(t *testing.T) {
	legacy := compatibilityDescriptor{Definition{Key: "payroll"}}
	current := Definition{Key: "payroll", PackageManifest: legacy.PackageManifestData()}
	for _, descriptor := range []Module{legacy, current} {
		snapshot, err := descriptorSnapshot(descriptor)
		if err != nil {
			t.Fatal(err)
		}
		if snapshot.Metadata.Core != "^0.5 || ^0.6" || snapshot.Metadata.Facades["Runs"] != "payroll.runs" {
			t.Fatalf("missing package metadata: %+v", snapshot.Metadata)
		}
	}
	if _, err := descriptorSnapshot(Definition{Key: "payroll", PackageManifest: []byte("bad")}); err == nil {
		t.Fatal("invalid package JSON accepted")
	}
}
