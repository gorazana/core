// settings.go: typed, scoped settings, implemented by Settings.
//
// Contract        Binding key              Implemented by  Used by
// SettingsReader  SettingsReaderBinding    Settings        any module (through core/settings helpers)
// SettingsBatchReader SettingsReaderBinding Settings optional multi-key reads
// SecretProvider  SecretProviderBinding    Settings        adapters that need credentials
// OrganisationProfiles OrganisationProfileBinding Settings country, currency, languages and time zone of the organisation in scope (finance, hr, services, Documentation, Localisation)
// OrganisationProfileWriter OrganisationProfileBinding Settings optional; trusted regional writes (Localisation's regional page and migration)
// Definitions are declared with core/module.Settings by the module that
// reads them.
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

// Setting types.
const (
	SettingString   = "string"
	SettingInt      = "int"
	SettingBool     = "bool"
	SettingEnum     = "enum"
	SettingDuration = "duration"
	SettingColour   = "colour"
	SettingLocale   = "locale"
	SettingTimeZone = "time_zone"
	SettingFile     = "file"   // a file reference ("file:<id>")
	SettingSecret   = "secret" // a SecretRef ("env:NAME"); never the secret
)

// SettingDefinition declares one setting. Values are stored as canonical
// text and validated by type. The effective value is the first set value in
// user, tenant and platform order (only scopes the definition allows), then
// the default.
type SettingDefinition struct {
	Key     string // "<module>.<section>.<name>"
	Type    string
	Default string
	Options []string // enum values
	Min     int      // int value, string length or duration seconds; 0 is unbounded
	Max     int
	Scopes  []string
	// Sensitive values are masked in pages, JSON and exports.
	Sensitive bool
	// Restart marks a setting read at start-up: it applies after a restart.
	Restart bool
	// Update is an extra ability required to change it (beyond the
	// realm's settings permission), e.g. "settings.branding.update".
	Update string
	// Operator marks a tenant setting that only the platform operator sets
	// for an organisation (the settings:labels command or a platform page),
	// unless the product lets organisations edit it (labels.organisation_
	// editable for label settings). Tenant pages and the tenant API do not
	// offer it to organisation users; a stored value still applies.
	Operator bool
	// Normalise validates a structured value and returns canonical text.
	// The owner bounds its payload before decoding it.
	Normalise func(string) (string, error) `json:"-"`
	// OptionsFunc supplies the values offered at run time, for the tenant
	// in ctx (for example its Reference lists or calendars by name). The
	// settings page shows them as a picker of their labels. Without
	// NormaliseContext a non-empty value must be one of them.
	OptionsFunc func(ctx context.Context) ([]SettingOption, error) `json:"-"`
	// NormaliseContext validates a value with the request's context (the
	// tenant in scope) and returns canonical text. It replaces Normalise
	// when both are set.
	NormaliseContext func(ctx context.Context, value string) (string, error) `json:"-"`
}

// SettingOption is one value an OptionsFunc offers, with its name per
// locale ("en", "fr"); without a name for the reader's locale the English
// name, then the value, is shown.
type SettingOption struct {
	Value  string
	Labels map[string]string
}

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
