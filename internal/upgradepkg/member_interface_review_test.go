package upgradepkg

import (
	"bytes"
	"testing"
)

func TestToolchainMemberRemovalDoesNotInferUnknownInterfaceMembers(t *testing.T) {
	rule := Rule{ID: "remove-options-gone", Kind: "remove", Package: "example.test/catalogue", Symbol: "Options.Gone", Change: "./catalogue.Options.Gone: removed", Replacement: "Migrate the removed field explicitly.", Guide: "docs/guide/upgrade.md#member", Step: 5}
	for _, item := range []struct{ name, iface string }{
		{"known shallower interface", "interface { Gone() }"},
		{"unknown shallower interface", "interface { other.Unknown }"},
	} {
		t.Run(item.name, func(t *testing.T) {
			raw := []byte("package p\nimport (c \"example.test/catalogue\"; other \"example.test/contracts\")\ntype Nested struct { c.Options }\ntype Contract " + item.iface + "\ntype Wrapped struct { Nested; Contract }\nfunc f(o Wrapped) { o.Gone() }\n")
			before := bytes.Clone(raw)
			edits, reports, err := Plan([]Source{{File: "p.go", Data: raw}}, RuleSet{Release: "v0.8.0", Rules: []Rule{rule}})
			if err != nil || len(edits) != 0 || !bytes.Equal(raw, before) {
				t.Fatalf("unexpected source edit/failure: %v %v", edits, err)
			}
			if len(reports) != 0 {
				t.Fatalf("unproved promoted field removal: %+v", reports)
			}
		})
	}
}
