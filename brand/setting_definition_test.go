package brand

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/gorazana/core/contracts/settings"
	"github.com/gorazana/core/kernel/errs"
)

func TestTokenDefinitionValidatesWithoutReturningCanonicalText(t *testing.T) {
	definition := TokenDefinition()
	if definition.Key != TokenSetting || definition.Type != settings.TypeString || definition.Default != "" ||
		!slices.Equal(definition.Levels, []string{"installation", "tenant"}) || definition.Edit != "settings.branding.update" || definition.Validate == nil {
		t.Fatalf("appearance definition changed its type, default, levels or editing permission: %#v", definition)
	}
	for _, raw := range []string{"", "  ", ` { "tokens": {}, "palette": "teal" } `} {
		t.Run(raw, func(t *testing.T) {
			before := raw
			if err := definition.Validate(raw); err != nil {
				t.Fatalf("valid stored spelling refused: %v", err)
			}
			if raw != before {
				t.Fatal("validation rewrote stored text")
			}
		})
	}
	for _, value := range []any{nil, 1, true, []byte(`{}`), map[string]string{}} {
		if err := definition.Validate(value); !errs.Is(err, "core.settings.type_mismatch") || errs.KindOf(err) != errs.Invalid {
			t.Fatalf("value type %T: %v", value, err)
		}
	}
}

func TestTokenDefinitionPreservesBoundedInvalidDocumentCauses(t *testing.T) {
	definition := TokenDefinition()
	for _, raw := range []string{
		strings.Repeat("x", MaxDocument+1),
		`{"palette":"not-valid","tokens":{}}`,
		`{"palette":"teal","tokens":{"private.bad-token":"do-not-log"}}`,
		`{"palette":"teal","tokens":{"modes.light.ink":"#ffffff","modes.light.canvas":"#ffffff"}}`,
	} {
		err := definition.Validate(raw)
		if !errs.Is(err, "core.brand.invalid_document") || errs.KindOf(err) != errs.Invalid || !errors.Is(err, ErrTokens) {
			t.Fatalf("invalid document lost validation identity/cause: %v", err)
		}
		if strings.Contains(err.Error(), "do-not-log") || strings.Contains(err.Error(), raw) {
			t.Fatal("validation exposed the document text")
		}
	}
}
