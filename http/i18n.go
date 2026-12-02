package http

import (
	"context"
	"maps"
	"strings"

	contractshttp "github.com/goravel/framework/contracts/http"

	"github.com/gorazana/core/blocks/labels"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/facades"
	"github.com/gorazana/core/workspace"
)

// I18nView is the shared i18n prop: the reader's language and regional
// formats, the languages they may choose, and the page's messages (core's
// and the page module's, keyed "namespace.key").
type I18nView struct {
	Locale       string            `json:"locale"`
	TimeZone     string            `json:"timeZone"`
	DateFormat   string            `json:"dateFormat"`
	NumberFormat string            `json:"numberFormat"`
	WeekStart    int               `json:"weekStart"`
	Locales      []string          `json:"locales"`
	Messages     map[string]string `json:"messages"`
}

func requestRegional(ctx context.Context) contracts.Regional {
	if resolver, err := facades.Resolve[contracts.LocaleResolver](contracts.LocaleResolverBinding); err == nil && resolver != nil {
		return resolver.Resolve(ctx)
	}
	catalogues, _ := readCatalogueMessages()
	return catalogueRegional(ctx, catalogues)
}

// pageI18n uses registered catalogues when Localisation is not installed.
// Translator and locale resolver bindings remain independently authoritative.
func pageI18n(ctx contractshttp.Context, component, owner string, ownerKeys []string) *I18nView {
	translator, _ := facades.Resolve[contracts.Translator](contracts.TranslatorBinding)
	locales, _ := facades.Resolve[contracts.LocaleResolver](contracts.LocaleResolverBinding)
	var catalogues catalogueMessages
	if translator == nil || locales == nil {
		catalogues, _ = readCatalogueMessages()
	}
	var regional contracts.Regional
	var choices []string
	if locales != nil {
		regional = locales.Resolve(ctx)
		choices = append([]string(nil), locales.Locales(ctx)...)
	} else {
		regional = catalogueRegional(ctx, catalogues)
		choices = catalogues.locales()
	}
	namespaces := []string{"core"}
	if owner == "" {
		owner, _, _ = strings.Cut(component, "/")
	}
	if owner != "" && owner != "core" {
		namespaces = append(namespaces, owner)
	}
	var messages map[string]string
	if translator != nil {
		messages = maps.Clone(translator.Messages(ctx, namespaces...))
	} else {
		messages = catalogues.messages(regional.Locale, namespaces...)
	}
	if owner != "" && owner != "core" && ownerKeys != nil {
		messages = selectOwnerMessages(messages, owner, ownerKeys)
	}
	return &I18nView{
		Locale: regional.Locale, TimeZone: regional.TimeZone, DateFormat: regional.DateFormat,
		NumberFormat: regional.NumberFormat, WeekStart: regional.WeekStart,
		Locales: choices, Messages: messages,
	}
}

// selectOwnerMessages leaves shared messages alone and retains every
// plural variant of each explicitly selected owner key. Never mutate a
// translator's map: an implementation may cache it across requests.
func selectOwnerMessages(messages map[string]string, owner string, keys []string) map[string]string {
	out := maps.Clone(messages)
	allowed := map[string]bool{}
	for _, key := range keys {
		allowed[owner+"."+key] = true
	}
	for key := range out {
		if !strings.HasPrefix(key, owner+".") || allowed[key] {
			continue
		}
		if last := strings.LastIndexByte(key, '.'); last >= 0 && allowed[key[:last]] {
			switch key[last+1:] {
			case "zero", "one", "two", "few", "many", "other":
				continue
			}
		}
		delete(out, key)
	}
	return out
}

// Text translates "namespace.key" for the request, filling {name}
// parameters. Without Localisation it reads the registered catalogues; a
// missing key is returned unchanged.
func Text(ctx context.Context, key string, params map[string]any) string {
	translator, err := facades.Resolve[contracts.Translator](contracts.TranslatorBinding)
	if err == nil && translator != nil {
		return translator.Text(ctx, key, params)
	}
	if text, ok := catalogueLookup(ctx, key, params); ok {
		return text
	}
	return key
}

// Lookup translates "namespace.key" when a catalogue defines it. Use it for
// labels with their own fallback (a humanised key): a miss is expected
// there, so it is not reported as a missing translation. Registered
// catalogues provide the same lookup when Localisation is absent.
func Lookup(ctx context.Context, key string, params map[string]any) (string, bool) {
	translator, err := facades.Resolve[contracts.Translator](contracts.TranslatorBinding)
	if err != nil || translator == nil {
		return catalogueLookup(ctx, key, params)
	}
	if optional, ok := translator.(contracts.OptionalTranslator); ok {
		return optional.Lookup(ctx, key, params)
	}
	text := translator.Text(ctx, key, params)
	return text, text != "" && text != key
}

// catalogueKey reports whether a registered label names a catalogue entry
// ("namespace.key") rather than literal text.
func catalogueKey(label string) bool {
	return label != "" && !strings.ContainsAny(label, " \t") && strings.Contains(label, ".") && label[0] >= 'a' && label[0] <= 'z'
}

// Display shows a registered label in the reader's language: catalogue keys
// are translated, literal text stays as written.
func Display(ctx context.Context, label string) string {
	if !catalogueKey(label) {
		return label
	}
	return Text(ctx, label, nil)
}

// appName is the name of an app that declares a label key: the plural of
// the organisation's own word for the noun, as a title. The word counts as
// chosen only when it differs from every default (the catalogue's plural
// and the humanised noun); otherwise, and without a resolver, name stays.
func appName(name string, chosen labels.Forms, defaults ...string) string {
	word := strings.TrimSpace(chosen.Other)
	if word == "" || strings.EqualFold(word, name) {
		return name
	}
	for _, usual := range defaults {
		if strings.EqualFold(word, strings.TrimSpace(usual)) {
			return name
		}
	}
	return Sentence(word)
}

// retitle renames an app in a page title: the whole title, or the app's
// name as the title's last or first part ("Import · Participants").
func retitle(title, from, to string) string {
	const separator = " · "
	switch {
	case from == "" || to == "":
		return title
	case title == from:
		return to
	case strings.HasSuffix(title, separator+from):
		return strings.TrimSuffix(title, from) + to
	case strings.HasPrefix(title, from+separator):
		return to + strings.TrimPrefix(title, from)
	}
	return title
}

// labelledName resolves appName for the request.
func labelledName(ctx context.Context, app contracts.WorkspaceApp, name string) string {
	if app.Label == "" {
		return name
	}
	resolver := labelResolver()
	if resolver == nil {
		return name
	}
	catalogue, _ := Lookup(ctx, app.Label+".other", nil)
	return resolvedAppName(ctx, resolver, app, name, catalogue)
}

// resolvedAppName names an app after its label noun: the resolver's plural
// (an organisation's own word or the product's word), unless it is only the
// module's catalogue plural or the humanised noun.
func resolvedAppName(ctx context.Context, resolver contracts.LabelResolver, app contracts.WorkspaceApp, name, catalogue string) string {
	_, noun, err := labels.ParseKey(app.Label)
	if err != nil {
		return name
	}
	return appName(name, resolver.Label(ctx, app.Label), catalogue, labels.Humanise(noun).Other)
}

// AppName is an app's name as the launcher shows it: its registered name
// in the reader's language, or the organisation's own word when the app
// declares a Label and a word was chosen. Pages naming an app (an inbox's
// source, a breadcrumb) use it so they match the launcher.
func AppName(ctx context.Context, app contracts.WorkspaceApp) string {
	return labelledName(ctx, app, Display(ctx, app.Name))
}

// localiseApp translates a launcher entry's visible text for the request.
func localiseApp(ctx contractshttp.Context, app contracts.WorkspaceApp) contracts.WorkspaceApp {
	app.Name, app.Description, app.Group = AppName(ctx, app), Display(ctx, app.Description), Display(ctx, workspace.GroupLabel(app.Group))
	if len(app.Highlights) > 0 {
		highlights := make([]string, len(app.Highlights))
		for i, h := range app.Highlights {
			highlights[i] = Display(ctx, h)
		}
		app.Highlights = highlights
	}
	if len(app.Sections) > 0 {
		sections := make([]contracts.WorkspaceSection, len(app.Sections))
		for i, s := range app.Sections {
			s.Label = Display(ctx, s.Label)
			sections[i] = s
		}
		app.Sections = sections
	}
	return app
}

func localiseApps(ctx contractshttp.Context, apps []contracts.WorkspaceApp) []contracts.WorkspaceApp {
	out := make([]contracts.WorkspaceApp, len(apps))
	for i, app := range apps {
		out[i] = localiseApp(ctx, app)
	}
	return out
}

// LocaliseApp is localiseApp for controllers that read the registry directly.
func LocaliseApp(ctx contractshttp.Context, app contracts.WorkspaceApp) contracts.WorkspaceApp {
	return localiseApp(ctx, app)
}

// pageLocale is the request's language tag, using catalogue languages when
// no locale resolver is installed.
func pageLocale(ctx context.Context) string {
	resolver, err := facades.Resolve[contracts.LocaleResolver](contracts.LocaleResolverBinding)
	if err == nil && resolver != nil {
		return resolver.Resolve(ctx).Locale
	}
	catalogues, _ := readCatalogueMessages()
	return catalogueRegional(ctx, catalogues).Locale
}

// numberLocale is the request's number format tag, falling back to its language.
func numberLocale(ctx context.Context) string {
	resolver, err := facades.Resolve[contracts.LocaleResolver](contracts.LocaleResolverBinding)
	if err != nil || resolver == nil {
		catalogues, _ := readCatalogueMessages()
		return catalogueRegional(ctx, catalogues).NumberFormat
	}
	regional := resolver.Resolve(ctx)
	switch {
	case regional.NumberFormat != "":
		return regional.NumberFormat
	case regional.Locale != "":
		return regional.Locale
	}
	return "en"
}
