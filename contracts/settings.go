// settings.go: typed, scoped settings, implemented by Settings.
//
// Contract        Binding key              Implemented by  Used by
// SettingsReader  SettingsReaderBinding    Settings        any module (through core/settings helpers)
// SettingsBatchReader SettingsReaderBinding Settings optional multi-key reads
// SecretProvider  SecretProviderBinding    Settings        adapters that need credentials
// OrganisationProfiles OrganisationProfileBinding Settings country, currency, languages and time zone of the organisation in scope (finance, hr, services, Documentation, Localisation)
// OrganisationProfileWriter OrganisationProfileBinding Settings optional; trusted regional writes (Localisation's regional page and migration)
// Modules declare definitions through core/contracts/settings.Definitions.
package contracts

import (
	"context"
	"errors"
)

const (
	SettingsReaderBinding = "settings.reader"
	SecretProviderBinding = "settings.secrets"
	// OrganisationProfileBinding binds OrganisationProfiles.
	OrganisationProfileBinding = "settings.organisation_profile"
)

// Organisation profile settings: one value per organisation (tenant scope),
// defaulting to the product configuration. Country is a per-organisation
// choice, never a product-wide one; one currency per organisation.
const (
	OrganisationCountrySetting   = "settings.organisation.country"   // ISO 3166-1 alpha-2, "" until chosen
	OrganisationCurrencySetting  = "settings.organisation.currency"  // ISO 4217 (core/blocks/money)
	OrganisationLanguagesSetting = "settings.organisation.languages" // locale tags, comma separated, the first is the default
	OrganisationTimeZoneSetting  = "settings.organisation.time_zone" // IANA time zone
)

// OrganisationProfile is the organisation in scope's country, currency,
// languages and time zone. Locale is the first of Languages.
type OrganisationProfile struct {
	Country   string
	Currency  string
	Languages []string
	Locale    string
	TimeZone  string
	// RegionalChosen reports that the organisation chose its languages or
	// time zone (false while both are the configuration defaults).
	RegionalChosen bool
}

// OrganisationProfiles reads the profile of the organisation (tenant) in
// the scope of ctx; outside a tenant it returns the product defaults.
type OrganisationProfiles interface {
	Profile(ctx context.Context) (OrganisationProfile, error)
}

// Setting scopes, from the most to the least specific.
const (
	SettingUser     = "user"
	SettingTenant   = "tenant"
	SettingPlatform = "platform"
)

// SettingValue is an effective value and where it came from.
type SettingValue struct {
	Key      string
	Value    string
	Source   string // user, tenant, platform or "default"
	Revision int
}

var ErrSettingUnknown = errors.New("setting is not declared")

// SettingsReader returns effective values for the request's realm: the
// tenant in scope, and the signed-in user when the definition allows it.
type SettingsReader interface {
	Effective(ctx context.Context, key string) (SettingValue, error)
}

// SettingsBatchReader optionally resolves related effective values in one read.
// SettingsReader implementations without it remain supported.
type SettingsBatchReader interface {
	EffectiveMany(ctx context.Context, keys []string) (map[string]SettingValue, error)
}

// SecretProvider resolves a SecretRef. v1 reads named environment and
// configuration values only; there is no database vault.
type SecretProvider interface {
	Resolve(ctx context.Context, ref string) (string, error)
}

// OrganisationProfileWriter is an optional capability of the value bound at
// OrganisationProfileBinding: a trusted write of the regional part of the
// profile for the organisation in scope. The caller authorizes the change
// (Localisation's regional page needs its publish permission); the write is
// audited as actor. locale becomes the first language, keeping the others;
// an empty timeZone leaves it unchanged.
type OrganisationProfileWriter interface {
	SetRegional(ctx context.Context, actor uint, locale, timeZone string) error
}
