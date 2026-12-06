package brand

import (
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/settings"
	"github.com/gorazana/core/kernel/errs"
)

// TokenDefinition registers the source-bounded appearance validator.
func TokenDefinition() settings.Definition {
	return settings.Definition{
		Key: TokenSetting, Type: settings.TypeString, Default: "",
		Levels: []string{"installation", "tenant"}, Edit: "settings.branding.update",
		Validate: func(value any) error {
			raw, ok := value.(string)
			if !ok {
				return errs.New(errs.Invalid, "core.settings.type_mismatch", "")
			}
			_, err := normalise(raw)
			if err != nil {
				return errs.Wrap(err, errs.Invalid, "core.brand.invalid_document")
			}
			return nil
		},
	}
}

// DocumentValue preserves a tenant's existing palette ahead of an inherited
// platform document. A document saved in the tenant takes precedence there.
// The returned text is canonical; the stored value is never rewritten. Invalid
// documents return no override so the caller uses its palette fallback.
func DocumentValue(tokens, palette contracts.SettingValue) string {
	if palette.Source == contracts.SettingTenant && tokens.Source != contracts.SettingTenant {
		return ""
	}
	canonical, err := normalise(tokens.Value)
	if err != nil {
		return ""
	}
	return canonical
}
