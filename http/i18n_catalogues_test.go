package http

import (
	"context"
	"io/fs"
	"maps"
	"slices"
	"testing"
	"testing/fstest"

	kernelscope "github.com/gorazana/core/kernel/scope"

	"github.com/goravel/framework/contracts/binding"
	contractsfoundation "github.com/goravel/framework/contracts/foundation"
	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/foundation"
	mocksconfig "github.com/goravel/framework/mocks/config"
	mockshttp "github.com/goravel/framework/mocks/http"
	"github.com/stretchr/testify/mock"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/i18n"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/resources/lang"
	"github.com/gorazana/core/testing/fakes"
)

const catalogueIntro = "{productName}: {tenantLabel}/{tenantLabelPlural}; {name}; {tenant}; {unknown}"

func catalogueTestFiles(pairs ...string) fstest.MapFS {
	files := fstest.MapFS{}
	for i := 0; i < len(pairs); i += 2 {
		files[pairs[i]] = &fstest.MapFile{Data: []byte(pairs[i+1])}
	}
	return files
}

// Facade-based HTTP calls use this explicit application; each registry and
// container remains isolated. These facade tests remain serial.
type catalogueApp struct {
	contractsfoundation.Application
	localeReads int
}

func (app *catalogueApp) Make(key any) (any, error) {
	if key == contracts.LocaleResolverBinding {
		app.localeReads++
	}
	return app.Application.Make(key)
}
func addCatalogue(t *testing.T, app contractsfoundation.Application, owner string, files fs.FS) {
	t.Helper()
	i18n.Catalogues.Add(module.For(app, owner), i18n.Catalogue{Namespace: owner, Files: files})
	r, err := module.Of(app)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
}
func catalogueTestApp(t *testing.T, translator contracts.Translator, resolver contracts.LocaleResolver) *catalogueApp {
	t.Helper()
	original := foundation.App
	app := &catalogueApp{Application: fakes.App(t)}
	installed := []module.Module{module.New([]byte(`{"schema":2,"key":"core","package":"github.com/gorazana/core","version":"` + module.CoreVersion + `","core":"^` + module.CoreVersion + `","title":"Core","summary":"Core fixture"}`))}
	for _, key := range []string{"access", "other", "late"} {
		installed = append(installed, module.New([]byte(`{"schema":2,"key":"`+key+`","package":"example.test/`+key+`","version":"1.0.0","core":"^0.8.0","title":"`+key+`.title","summary":"`+key+`.summary"}`)))
	}
	r := module.NewRegistry(installed...)
	module.Bind(app.Application, r)
	r.Providers(app.MakeConfig())
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	foundation.App = app
	t.Cleanup(func() { foundation.App = original })
	if translator != nil {
		app.Instance(contracts.TranslatorBinding, translator)
	}
	if resolver != nil {
		app.Instance(contracts.LocaleResolverBinding, resolver)
	}
	addCatalogue(t, app, "core", lang.Files)
	addCatalogue(t, app, "access", catalogueTestFiles(
		"en.json", `{"title":"Access","hello":"Hello {name}","only_en":"English only","empty":"English fallback","labels.member.one":"Member","labels.member.other":"Members","labels.member.few":"A few members","items.one":"{count} item","items.other":"{count} items","intro":"{productName}: {tenantLabel}/{tenantLabelPlural}; {name}; {tenant}; {unknown}"}`,
		"fr.json", `{"title":"Accès","hello":"Bonjour {name}","empty":"","items.one":"{count} élément","items.other":"{count} éléments"}`,
	))
	addCatalogue(t, app, "other", catalogueTestFiles("en.json", `{"private":"Another module"}`))
	return app
}

func catalogueTestRequest(t *testing.T, chosen, accepted string) contractshttp.Context {
	t.Helper()
	base := context.Context(t.Context())
	if chosen != "" {
		resolved := kernelscope.From(base)
		resolved.Locale = chosen
		base = kernelscope.With(base, resolved)
	}
	ctx := mockshttp.NewContext(t)
	request := mockshttp.NewContextRequest(t)
	ctx.EXPECT().Value(mock.Anything).RunAndReturn(base.Value).Maybe()
	ctx.EXPECT().Request().Return(request).Maybe()
	request.EXPECT().Header("Accept-Language").Return(accepted).Maybe()
	return ctx
}

func TestCatalogueFallbackReadsCoreAndRegisteredModuleText(t *testing.T) {
	catalogueTestApp(t, nil, nil)
	ctx := t.Context()
	for _, test := range []struct{ key, want string }{
		{"core.cancel", "Cancel"},
		{"access.hello", "Hello Ada"},
		{"unregistered.title", "unregistered.title"},
	} {
		if got := Text(ctx, test.key, map[string]any{"name": "Ada"}); got != test.want {
			t.Errorf("Text(%q) = %q, want %q", test.key, got, test.want)
		}
	}
	if text, ok := Lookup(ctx, "access.only_en", nil); !ok || text != "English only" {
		t.Fatalf("catalogue lookup = %q, %v", text, ok)
	}
	if text, ok := Lookup(ctx, "access.missing", nil); ok || text != "" {
		t.Fatalf("missing lookup = %q, %v", text, ok)
	}
}

func TestCatalogueFallbackMissDoesNotResolveLocaleWithoutCatalogues(t *testing.T) {
	original := foundation.App
	app := &catalogueApp{Application: fakes.App(t)}
	foundation.App = app
	t.Cleanup(func() { foundation.App = original })
	// An explicitly bound application may have no catalogue contributions.
	// An absent translation needs no locale service in that case.
	if got := Text(t.Context(), "core.unauthenticated", nil); got != "core.unauthenticated" {
		t.Fatalf("text without catalogues = %q", got)
	}
	if text, ok := Lookup(t.Context(), "core.unauthenticated", nil); ok || text != "" {
		t.Fatalf("lookup without catalogues = %q, %v", text, ok)
	}
	if app.localeReads != 0 {
		t.Fatalf("locale resolver reads without catalogues = %d", app.localeReads)
	}
}

func TestCatalogueFallbackPageMessagesStayRawAndOwnerScoped(t *testing.T) {
	catalogueTestApp(t, nil, nil)
	ctx := catalogueTestRequest(t, "", "")
	page := pageI18n(ctx, "access/auth/Login", "", []string{"hello", "intro", "labels.member"})
	if page == nil {
		t.Fatal("a page without Localisation has no catalogue messages")
	}
	if page.Messages["core.cancel"] != "Cancel" || page.Messages["access.hello"] != "Hello {name}" || page.Messages["access.intro"] != catalogueIntro {
		t.Fatalf("page text missing or preformatted: %v", page.Messages)
	}
	for _, key := range []string{"access.labels.member.one", "access.labels.member.other", "access.labels.member.few"} {
		if page.Messages[key] == "" {
			t.Errorf("selected dotted plural %q was omitted", key)
		}
	}
	for _, key := range []string{"access.title", "other.private"} {
		if _, ok := page.Messages[key]; ok {
			t.Errorf("unselected message %q leaked into the page", key)
		}
	}
	page.Messages["core.cancel"] = "caller mutation"
	page.Locales[0] = "invalid"
	all := pageI18n(ctx, "access/auth/Login", "", nil)
	if all == nil || all.Messages["core.cancel"] != "Cancel" || all.Messages["access.title"] != "Access" || all.Locales[0] != "en" {
		t.Fatalf("one page changed the next page's catalogue: %#v", all)
	}
	shared := pageI18n(ctx, "access/auth/Login", "", []string{})
	if shared == nil || shared.Messages["core.cancel"] != "Cancel" {
		t.Fatal("explicit empty owner selection lost shared messages")
	}
	for key := range shared.Messages {
		if len(key) >= len("access.") && key[:len("access.")] == "access." {
			t.Fatalf("explicit empty owner selection retained %q", key)
		}
	}
}

func TestCatalogueFallbackSharedRendererUsesDeclaredOwner(t *testing.T) {
	catalogueTestApp(t, nil, nil)
	ctx := catalogueTestRequest(t, "", "")
	page := pageI18n(ctx, "kit/DescribedPage", "access", []string{"hello", "labels.member"})
	if page.Messages["core.cancel"] != "Cancel" || page.Messages["access.hello"] != "Hello {name}" {
		t.Fatalf("shared renderer lost the declared owner's catalogue: %v", page.Messages)
	}
	for _, key := range []string{"access.labels.member.one", "access.labels.member.other", "access.labels.member.few"} {
		if page.Messages[key] == "" {
			t.Errorf("selected owner plural %q was omitted", key)
		}
	}
	for _, key := range []string{"access.title", "other.private"} {
		if _, present := page.Messages[key]; present {
			t.Errorf("unselected message %q leaked into the shared renderer", key)
		}
	}
}

func TestCatalogueFallbackMatchesExplicitAndWeightedBrowserLocales(t *testing.T) {
	catalogueTestApp(t, nil, nil)
	for _, test := range []struct{ chosen, accepted, want string }{
		{"", "", "en"},
		{"fr-CA", "en", "fr"},
		{"en", "fr;q=1,en;q=0.1", "en"},
		{"", "en;q=0.2,fr-CA;q=0.9", "fr"},
		{"", "fr;q=0,en;q=1", "en"},
		{"de", "fr;q=0.8,en;q=0.1", "fr"},
		{"", "de,ja", "en"},
	} {
		ctx := catalogueTestRequest(t, test.chosen, test.accepted)
		page := pageI18n(ctx, "access/auth/Login", "", nil)
		if page == nil || page.Locale != test.want || page.NumberFormat != test.want || page.TimeZone != "UTC" || page.DateFormat != "medium" || page.WeekStart != 1 {
			t.Fatalf("chosen=%q accepted=%q: regional page = %#v", test.chosen, test.accepted, page)
		}
		if pageLocale(ctx) != test.want || numberLocale(ctx) != test.want {
			t.Fatalf("server formats disagree with the page locale %q", test.want)
		}
	}
	ctx := kernelscope.With(t.Context(), kernelscope.Scope{Locale: "fr-CA"})
	if got := Text(ctx, "access.hello", map[string]any{"name": "Ada"}); got != "Bonjour Ada" {
		t.Fatalf("background locale = %q", got)
	}
	for _, key := range []string{"access.only_en", "access.empty"} {
		text, ok := Lookup(ctx, key, nil)
		if !ok || text == "" || text == key {
			t.Fatalf("base fallback for %q = %q, %v", key, text, ok)
		}
	}
}

func TestCatalogueFallbackUsesExactThenLanguageThenBaseCatalogue(t *testing.T) {
	catalogueTestApp(t, nil, nil)
	addCatalogue(t, foundation.App, "late", catalogueTestFiles(
		"en.json", `{"exact":"Hello {name}","language_missing":"English missing","language_empty":"English empty","base_missing":"Base missing","base_empty":"Base empty"}`,
		"fr.json", `{"exact":"Bonjour {name}","language_missing":"Français missing","language_empty":"Français empty","base_empty":""}`,
		"fr-CA.json", `{"exact":"Allô {name}","language_empty":"","base_empty":""}`,
	))
	if _, err := readCatalogueMessages(); err != nil {
		t.Fatalf("invalid regional catalogue fixture: %v", err)
	}
	want := map[string]string{
		"late.exact":            "Allô {name}",
		"late.language_missing": "Français missing",
		"late.language_empty":   "Français empty",
		"late.base_missing":     "Base missing",
		"late.base_empty":       "Base empty",
	}
	for _, test := range []struct{ chosen, accepted string }{
		{"fr-CA", "en"},
		{"", "en;q=0.2,fr-CA;q=0.9"},
	} {
		ctx := catalogueTestRequest(t, test.chosen, test.accepted)
		page := pageI18n(ctx, "late/Welcome", "", nil)
		if page == nil || page.Locale != "fr-CA" {
			t.Fatalf("chosen=%q accepted=%q: exact regional page = %#v", test.chosen, test.accepted, page)
		}
		for key, template := range want {
			if got := page.Messages[key]; got != template {
				t.Errorf("page message %q = %q, want %q", key, got, template)
			}
			if got, ok := Lookup(ctx, key, nil); !ok || got != template {
				t.Errorf("server message %q = %q, %v; want %q, true", key, got, ok, template)
			}
		}
		if got := Text(ctx, "late.exact", map[string]any{"name": "Ada"}); got != "Allô Ada" {
			t.Fatalf("exact locale interpolation = %q", got)
		}
	}
}

func TestCatalogueFallbackUsesLocalePluralRules(t *testing.T) {
	catalogueTestApp(t, nil, nil)
	for _, test := range []struct {
		locale string
		count  any
		want   string
	}{
		{"en", 0, "0 items"}, {"en", 1, "1 item"}, {"en", -1, "-1 item"},
		{"en", 1.5, "1.5 items"}, {"en", uint64(18446744073709551615), "18446744073709551615 items"},
		{"fr", 0, "0 élément"}, {"fr", int64(1), "1 élément"},
		{"fr", 1.5, "1.5 élément"}, {"fr", 2, "2 éléments"},
	} {
		ctx := kernelscope.With(t.Context(), kernelscope.Scope{Locale: test.locale})
		if got := Text(ctx, "access.items", map[string]any{"count": test.count}); got != test.want {
			t.Errorf("%s count=%v: %q, want %q", test.locale, test.count, got, test.want)
		}
	}
}

func TestCatalogueFallbackProductLabelsUseEachContextWithoutRecursiveExpansion(t *testing.T) {
	app := catalogueTestApp(t, nil, nil)
	config := mocksconfig.NewConfig(t)
	config.EXPECT().GetString("app.name", "Starter").Return("Product {name}")
	config.EXPECT().GetString("app.tenant_label", "Organisation").Return("Group")
	config.EXPECT().GetString("app.tenant_label_plural", "Organisations").Return("Groups")
	app.Instance(binding.Config, config)
	app.Fresh(binding.Config)
	type scopeKey struct{}
	first := context.WithValue(t.Context(), scopeKey{}, "first")
	second := context.WithValue(t.Context(), scopeKey{}, "second")
	reader := productLabelReader(func(ctx context.Context, key string) (contracts.SettingValue, error) {
		values := map[string]string{TenantLabelSetting: "Team", TenantLabelPluralSetting: "Teams"}
		if ctx.Value(scopeKey{}) == "second" {
			values = map[string]string{TenantLabelSetting: "Branch", TenantLabelPluralSetting: "Branches"}
		}
		return contracts.SettingValue{Value: values[key]}, nil
	})
	app.Instance(contracts.SettingsReaderBinding, reader)
	params := map[string]any{"name": "Ada", "tenant": "Northwind"}
	before := maps.Clone(params)
	if got := Text(first, "access.intro", params); got != "Product {name}: Team/Teams; Ada; Northwind; {unknown}" {
		t.Fatalf("first context = %q", got)
	}
	if got := Text(second, "access.intro", params); got != "Product {name}: Branch/Branches; Ada; Northwind; {unknown}" {
		t.Fatalf("second context reused another scope's labels: %q", got)
	}
	if !maps.Equal(params, before) {
		t.Fatalf("caller parameters were changed: %v", params)
	}
	explicit := map[string]any{"productName": 0, "tenantLabel": "", "tenantLabelPlural": false}
	if got, ok := Lookup(first, "access.intro", explicit); !ok || got != "0: /false; {name}; {tenant}; {unknown}" {
		t.Fatalf("explicit values = %q, %v", got, ok)
	}
}

type catalogueInstalledTranslator struct{ messages map[string]string }

func (catalogueInstalledTranslator) Text(context.Context, string, map[string]any) string {
	return "Installed translator"
}
func (catalogueInstalledTranslator) Lookup(context.Context, string, map[string]any) (string, bool) {
	return "", false
}
func (t catalogueInstalledTranslator) Messages(context.Context, ...string) map[string]string {
	return t.messages
}

type catalogueInstalledResolver struct{}

func (catalogueInstalledResolver) Resolve(context.Context) contracts.Regional {
	return contracts.Regional{Locale: "fr-CA", TimeZone: "America/Toronto", DateFormat: "long", NumberFormat: "fr-CA", WeekStart: 0}
}
func (catalogueInstalledResolver) Locales(context.Context) []string { return []string{"fr-CA"} }

func TestCatalogueFallbackPreservesEachInstalledServiceIndependently(t *testing.T) {
	for _, test := range []struct {
		name       string
		translator bool
		resolver   bool
	}{
		{"translator only", true, false}, {"resolver only", false, true}, {"both", true, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var translator contracts.Translator
			var resolver contracts.LocaleResolver
			raw := map[string]string{"core.cancel": "Installed shared text", "access.title": "Installed owner text"}
			if test.translator {
				translator = catalogueInstalledTranslator{messages: raw}
			}
			if test.resolver {
				resolver = catalogueInstalledResolver{}
			}
			catalogueTestApp(t, translator, resolver)
			ctx := catalogueTestRequest(t, "", "")
			page := pageI18n(ctx, "access/auth/Login", "", nil)
			if page == nil {
				t.Fatal("partial service installation suppressed the whole i18n prop")
			}
			if test.translator {
				if Text(ctx, "core.cancel", nil) != "Installed translator" || page.Messages["core.cancel"] != "Installed shared text" {
					t.Fatal("catalogue fallback overrode the installed translator")
				}
				if text, ok := Lookup(ctx, "core.cancel", nil); ok || text != "" {
					t.Fatal("catalogue fallback overrode an intentional optional lookup miss")
				}
				page.Messages["core.cancel"] = "caller mutation"
				if raw["core.cancel"] != "Installed shared text" {
					t.Fatal("page messages alias the installed translator's map")
				}
			} else if Text(ctx, "access.hello", map[string]any{"name": "Ada"}) != "Bonjour Ada" {
				t.Fatal("fallback translator ignored the installed locale resolver")
			}
			if test.resolver {
				if page.Locale != "fr-CA" || page.TimeZone != "America/Toronto" || page.DateFormat != "long" || page.NumberFormat != "fr-CA" || page.WeekStart != 0 || !slices.Equal(page.Locales, []string{"fr-CA"}) {
					t.Fatalf("installed regional settings were changed: %#v", page)
				}
			} else if page.Locale != "en" || page.TimeZone != "UTC" {
				t.Fatalf("missing resolver left unusable regional defaults: %#v", page)
			}
		})
	}
}

func TestCatalogueFallbackSeesRegistrationsAndRegistryRefresh(t *testing.T) {
	catalogueTestApp(t, nil, nil)
	ctx := t.Context()
	if got := Text(ctx, "access.title", nil); got != "Access" {
		t.Fatal(got)
	}
	addCatalogue(t, foundation.App, "late", catalogueTestFiles("en.json", `{"title":"Added after first lookup"}`))
	if got := Text(ctx, "late.title", nil); got != "Added after first lookup" {
		t.Fatalf("same-registry registration was hidden: %q", got)
	}
	module.Bind(foundation.App, module.NewRegistry())
	addCatalogue(t, foundation.App, "core", catalogueTestFiles("en.json", `{"cancel":"Fresh application"}`))
	if got := Text(ctx, "core.cancel", nil); got != "Fresh application" {
		t.Fatalf("registry refresh retained old catalogues: %q", got)
	}
	if got := Text(ctx, "access.title", nil); got != "access.title" {
		t.Fatalf("removed module still translated after refresh: %q", got)
	}
}
