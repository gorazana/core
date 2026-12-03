package brand

import (
	"testing"

	"github.com/gorazana/core/contracts"
)

func TestDocumentValueCanonicalizesStoredTextWithoutChangingIt(t *testing.T) {
	raw := ` { "tokens": {}, "palette": "teal" } `
	tokens := contracts.SettingValue{Value: raw, Source: contracts.SettingTenant, Revision: 7}
	palette := contracts.SettingValue{Value: "rose", Source: contracts.SettingTenant}
	beforeTokens, beforePalette := tokens, palette
	got := DocumentValue(tokens, palette)
	if want := `{"palette":"teal","tokens":{}}`; got != want {
		t.Fatalf("canonical document = %q, want %q", got, want)
	}
	if tokens != beforeTokens || palette != beforePalette {
		t.Fatal("reading canonical appearance changed a stored value")
	}
	if DocumentValue(contracts.SettingValue{Value: got, Source: contracts.SettingTenant}, palette) != got {
		t.Fatal("canonical read form is not stable")
	}
}

func TestDocumentValueRejectsInvalidStoredOverrides(t *testing.T) {
	for _, raw := range []string{
		`not a document`,
		`{"palette":"unknown","tokens":{}}`,
		`{"palette":"teal","tokens":{"modes.light.ink":"#ffffff","modes.light.canvas":"#ffffff"}}`,
	} {
		t.Run(raw, func(t *testing.T) {
			tokens := contracts.SettingValue{Value: raw, Source: contracts.SettingTenant}
			palette := contracts.SettingValue{Value: "rose", Source: contracts.SettingTenant}
			if got := DocumentValue(tokens, palette); got != "" {
				t.Fatalf("invalid stored override reached reader: %q", got)
			}
			if tokens.Value != raw || palette.Value != "rose" {
				t.Fatal("invalid stored values were rewritten")
			}
		})
	}
}
