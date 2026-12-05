// localisation.go: ports implemented by Localisation.
//
// Contract         Binding key              Implemented by  Used by
// Translator       TranslatorBinding        Localisation    core/http (page messages), modules
// OptionalTranslator (same binding, optional) Localisation  core/http.Lookup (labels with a fallback)
// LocaleResolver   LocaleResolverBinding    Localisation    core/http, modules
// LabelResolver    LabelResolverBinding     Localisation    modules with generic nouns (<module>.labels.<noun>)
// Catalogues are registered with core/module.Catalogues by every owner.
package contracts

import (
	"context"

	"github.com/gorazana/core/blocks/labels"
)

const (
	TranslatorBinding     = "localisation.translator"
	LocaleResolverBinding = "localisation.locale_resolver"
	LabelResolverBinding  = "localisation.labels"
)

// BaseLocale is the language every catalogue must cover completely.
const BaseLocale = "en"

// Translator returns text for "namespace.key" in the request's locale.
// Lookup: tenant published override, then the module catalogue, then the
// base locale. Placeholders are written {name}; plural variants are keys
// ending ".one" and ".other", chosen by the "count" parameter.
// The reserved productName, tenantLabel and tenantLabelPlural placeholders
// default to the effective product labels for ctx. Explicit parameters win;
// other names, including name and tenant, remain caller-owned.
type Translator interface {
	Text(ctx context.Context, key string, params map[string]any) string
	// Messages returns every key of the given namespaces in the request's
	// locale, with base-locale fallback, for page props. Templates remain raw
	// so the frontend can apply product labels and explicit call parameters.
	Messages(ctx context.Context, namespaces ...string) map[string]string
}

// OptionalTranslator is implemented by translators that can look up a key
// whose absence is expected: labels with a fallback such as
// "<module>.event_<action>", "<module>.job_<name>" or "<module>.kind_<kind>".
// A miss returns ok false and is not reported as a missing translation
// (PERF-F14). Use core/http.Lookup rather than asserting this directly.
type OptionalTranslator interface {
	Lookup(ctx context.Context, key string, params map[string]any) (text string, ok bool)
}

// Regional describes how one person reads dates and numbers.
type Regional struct {
	Locale       string `json:"locale"`
	TimeZone     string `json:"timeZone"`
	DateFormat   string `json:"dateFormat"`   // "short", "medium" or "long"
	NumberFormat string `json:"numberFormat"` // locale tag used for numbers
	WeekStart    int    `json:"weekStart"`    // 0 Sunday … 6 Saturday
}

// LocaleResolver resolves the request's language and regional formats:
// user preference, then tenant default, then platform default.
type LocaleResolver interface {
	Resolve(ctx context.Context) Regional
	// Locales lists the locales people may choose.
	Locales(ctx context.Context) []string
}

// LabelResolver gives the organisation's word for a generic noun, keyed
// "<module>.labels.<noun>" (core/blocks/labels). Lookup for the request's
// locale: the tenant setting of that key (forms by locale, see
// labels.Parse), then the product's word (config/labels.json,
// labels.Product), then the catalogue keys "<key>.one" and "<key>.other"
// (tenant translation overrides included), then the base locale, then the
// humanised noun.
type LabelResolver interface {
	Label(ctx context.Context, key string) labels.Forms
	// Text is Translator.Text with {noun} and {nouns} filled from the label
	// key's singular and plural forms.
	Text(ctx context.Context, key, label string, params map[string]any) string
}

// LabelSetting declares the tenant setting of a label key. A module
// registers one per noun with core/module.Settings; the default is empty, so
// the product's words (config/labels.json) and then the catalogue forms
// apply until the platform operator sets an organisation's own words. The
// setting is Operator-only: organisation users change it only when the
// product sets labels.organisation_editable.
func LabelSetting(module, noun string) SettingDefinition {
	return SettingDefinition{Key: labels.Key(module, noun), Type: SettingString, Max: 2000, Scopes: []string{SettingTenant}, Normalise: labels.Normalise, Operator: true}
}
