package http

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"

	kernelscope "github.com/gorazana/core/kernel/scope"

	contractshttp "github.com/goravel/framework/contracts/http"
	"golang.org/x/text/language"

	"github.com/gorazana/core/blocks/labels"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/domain"
	"github.com/gorazana/core/facades"
	"github.com/gorazana/core/i18n"
	"github.com/gorazana/core/module"
)

// catalogueMessages is a call-local snapshot of the registered, embedded
// catalogues. Do not retain it across requests or registry refreshes: modules
// may still register catalogues during boot and application Refresh replaces
// the registry. Only raw templates are stored, never request-specific labels.
type catalogueMessages map[string]map[string]string

func readCatalogueMessages() (catalogueMessages, error) {
	registry, err := module.Of(facades.App())
	if err != nil {
		return nil, err
	}
	if err := registry.Err(); err != nil {
		return nil, registryUnavailable(err)
	}
	registered := i18n.Catalogues.All(registry)
	result := catalogueMessages{}
	for _, catalogue := range registered {
		entries, err := fs.ReadDir(catalogue.Files, ".")
		if err != nil {
			return nil, fmt.Errorf("catalogue %s: %w", catalogue.Namespace, err)
		}
		for _, entry := range entries {
			locale, jsonFile := strings.CutSuffix(entry.Name(), ".json")
			if entry.IsDir() || !jsonFile {
				continue
			}
			if !domain.ValidLocale(locale) {
				return nil, fmt.Errorf("catalogue %s: invalid locale %q", catalogue.Namespace, locale)
			}
			raw, err := fs.ReadFile(catalogue.Files, entry.Name())
			if err != nil {
				return nil, fmt.Errorf("catalogue %s/%s: %w", catalogue.Namespace, entry.Name(), err)
			}
			var values map[string]string
			if err := json.Unmarshal(raw, &values); err != nil {
				return nil, fmt.Errorf("catalogue %s/%s: %w", catalogue.Namespace, entry.Name(), err)
			}
			if result[locale] == nil {
				result[locale] = map[string]string{}
			}
			for key, value := range values {
				result[locale][catalogue.Namespace+"."+key] = value
			}
		}
	}
	return result, nil
}

func (c catalogueMessages) locales() []string {
	choices := []string{contracts.BaseLocale}
	for locale := range c {
		if locale != contracts.BaseLocale {
			choices = append(choices, locale)
		}
	}
	slices.Sort(choices[1:])
	return choices
}

func catalogueRegional(ctx context.Context, messages catalogueMessages) contracts.Regional {
	regional := contracts.Regional{Locale: contracts.BaseLocale, TimeZone: "UTC", DateFormat: "medium", NumberFormat: contracts.BaseLocale, WeekStart: 1}
	available := messages.locales()
	match := func(requested string) bool {
		for _, candidate := range []string{requested, strings.SplitN(strings.ToLower(requested), "-", 2)[0]} {
			for _, locale := range available {
				if strings.EqualFold(locale, candidate) {
					regional.Locale, regional.NumberFormat = locale, locale
					return true
				}
			}
		}
		return false
	}
	if chosen := kernelscope.From(ctx).Locale; chosen != "" && match(chosen) {
		return regional
	}
	if request, ok := ctx.(contractshttp.Context); ok {
		// ParseAcceptLanguage orders tags by quality and omits q=0 choices.
		tags, _, err := language.ParseAcceptLanguage(request.Request().Header("Accept-Language"))
		if err == nil {
			for _, tag := range tags {
				if match(tag.String()) {
					break
				}
			}
		}
	}
	return regional
}

func (c catalogueMessages) template(locale, key string) (string, bool) {
	language, _, _ := strings.Cut(locale, "-")
	for _, candidate := range []string{locale, language, contracts.BaseLocale} {
		if text := c[candidate][key]; text != "" {
			return text, true
		}
	}
	return "", false
}

func (c catalogueMessages) messages(locale string, namespaces ...string) map[string]string {
	selected := make(map[string]bool, len(namespaces))
	for _, namespace := range namespaces {
		selected[namespace] = true
	}
	result := map[string]string{}
	for key := range c[contracts.BaseLocale] {
		namespace, _, _ := strings.Cut(key, ".")
		if selected[namespace] {
			if text, ok := c.template(locale, key); ok {
				result[key] = text
			}
		}
	}
	return result
}

func catalogueLookup(ctx context.Context, key string, params map[string]any) (string, bool) {
	catalogues, err := readCatalogueMessages()
	if err != nil || len(catalogues) == 0 {
		return "", false
	}
	var locale string
	if resolver, err := facades.Resolve[contracts.LocaleResolver](contracts.LocaleResolverBinding); err == nil && resolver != nil {
		locale = resolver.Resolve(ctx).Locale
	} else {
		locale = catalogueRegional(ctx, catalogues).Locale
	}
	if count, present := params["count"]; present {
		plural := key + "." + string(cataloguePlural(locale, count))
		if _, found := catalogues.template(locale, plural); found {
			key = plural
		}
	}
	text, found := catalogues.template(locale, key)
	if !found {
		return "", false
	}
	if strings.Contains(text, "{productName}") || strings.Contains(text, "{tenantLabel}") || strings.Contains(text, "{tenantLabelPlural}") {
		values := maps.Clone(ProductLabelParams(ctx))
		for name, value := range params {
			values[name] = value
		}
		params = values
	}
	// Replace once: a parameter's contents are text, never another template.
	return cataloguePlaceholder.ReplaceAllStringFunc(text, func(token string) string {
		if value, present := params[token[1:len(token)-1]]; present {
			return fmt.Sprint(value)
		}
		return token
	}), true
}

var cataloguePlaceholder = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_]*)\}`)

func cataloguePlural(locale string, value any) labels.Category {
	var count float64
	switch number := value.(type) {
	case int:
		count = float64(number)
	case int8:
		count = float64(number)
	case int16:
		count = float64(number)
	case int32:
		count = float64(number)
	case int64:
		count = float64(number)
	case uint:
		count = float64(number)
	case uint8:
		count = float64(number)
	case uint16:
		count = float64(number)
	case uint32:
		count = float64(number)
	case uint64:
		count = float64(number)
	case float32:
		count = float64(number)
	case float64:
		count = number
	default:
		return labels.Other
	}
	if math.Abs(count) < 2 {
		if count == math.Trunc(count) {
			return labels.PluralCategory(locale, int(count))
		}
		language, _, _ := strings.Cut(strings.ToLower(locale), "-")
		if language == "fr" {
			return labels.One
		}
	}
	return labels.Other
}
