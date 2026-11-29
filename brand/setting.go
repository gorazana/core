package brand

import "github.com/gorazana/core/contracts"

// TokenDefinition registers the source-bounded appearance validator.
func TokenDefinition() contracts.SettingDefinition {
	return contracts.SettingDefinition{Key: TokenSetting, Type: contracts.SettingString, Max: MaxDocument,
		Scopes: []string{contracts.SettingPlatform, contracts.SettingTenant}, Update: "settings.branding.update", Normalise: Normalise}
}

// DocumentValue preserves a tenant's existing palette ahead of an inherited
// platform document. A document saved in the tenant takes precedence there.
func DocumentValue(tokens, palette contracts.SettingValue) string {
	if palette.Source == contracts.SettingTenant && tokens.Source != contracts.SettingTenant {
		return ""
	}
	return tokens.Value
}
