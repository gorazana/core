package uihttp

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"testing"

	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/foundation"
	goravelinertia "github.com/goravel/inertia"
	inertiafacades "github.com/goravel/inertia/facades"
	corecontracts "github.com/gorazana/core/contracts"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/ui"
	petaki "github.com/petaki/inertia-go"
)

type pageCatalogueTranslator struct {
	messages map[string]string
	reads    int
}

func (*pageCatalogueTranslator) Text(context.Context, string, map[string]any) string { return "" }

func (t *pageCatalogueTranslator) Messages(_ context.Context, namespaces ...string) map[string]string {
	t.reads++
	selected := map[string]string{}
	for key, text := range t.messages {
		for _, namespace := range namespaces {
			if strings.HasPrefix(key, namespace+".") {
				selected[key] = text
				break
			}
		}
	}
	return selected
}

type cataloguePageApp struct {
	pageApp
	translator *pageCatalogueTranslator
}

func (a cataloguePageApp) Make(key any) (any, error) {
	if key == corecontracts.TranslatorBinding {
		return a.translator, nil
	}
	return a.pageApp.Make(key)
}

func describedCatalogueFixture(t *testing.T) (*Adapter, *pageCatalogueTranslator) {
	t.Helper()
	a := fixtureAdapter(t)
	a.config.Component = "kit/DescribedPage"
	translator := &pageCatalogueTranslator{messages: map[string]string{
		"core.cancel":                "Cancel",
		"access.members.title":       "Members",
		"access.members.count.one":   "One member",
		"access.members.count.other": "Many members",
		"access.unselected":          "Unselected owner message",
		"kit.renderer":               "Renderer implementation message",
		"other.private":              "Another owner's message",
	}}
	previousApp, previousInertia := foundation.App, inertiafacades.Inertia()
	manager := goravelinertia.NewInertiaManager(goravelinertia.NewAdapter(petaki.New("http://localhost", "app", "test-build")), "http://localhost", "test-build")
	foundation.App = cataloguePageApp{pageApp: pageApp{Application: a.app}, translator: translator}
	inertiafacades.RegisterInertia(manager)
	t.Cleanup(func() { foundation.App = previousApp; inertiafacades.RegisterInertia(previousInertia) })
	return a, translator
}

func readPageMessages(t *testing.T, ctx *testContext) map[string]string {
	t.Helper()
	var page struct {
		Component string `json:"component"`
		Props     struct {
			I18n corehttp.I18nView `json:"i18n"`
		} `json:"props"`
	}
	if err := json.Unmarshal(ctx.response.recorder.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode actual Inertia page: %v: %s", err, ctx.response.recorder.Body)
	}
	if page.Props.I18n.Locale != "en" {
		t.Fatalf("page locale = %q", page.Props.I18n.Locale)
	}
	return page.Props.I18n.Messages
}

func TestDescribedPageMessagesUseAuthorizedOwner(t *testing.T) {
	for _, test := range []struct {
		name string
		keys []string
		want map[string]string
	}{
		{"all", nil, map[string]string{
			"core.cancel": "Cancel", "access.members.title": "Members",
			"access.members.count.one": "One member", "access.members.count.other": "Many members",
			"access.unselected": "Unselected owner message",
		}},
		{"selected", []string{"members.title", "members.count"}, map[string]string{
			"core.cancel": "Cancel", "access.members.title": "Members",
			"access.members.count.one": "One member", "access.members.count.other": "Many members",
		}},
		{"empty", []string{}, map[string]string{"core.cancel": "Cancel"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			a, _ := describedCatalogueFixture(t)
			ctx := request(t)
			ctx.request.origin.Header.Set("X-Inertia", "true")
			render(t, a.Page(ctx, selection(), memberData{Rows: []member{}}, ui.Controls{}, nil,
				&corehttp.Frame{Title: "Members"}, corehttp.PageOptions{OwnerMessageKeys: test.keys}))
			if got := readPageMessages(t, ctx); !maps.Equal(got, test.want) {
				t.Fatalf("described page messages = %v, want %v", got, test.want)
			}
		})
	}
}

func TestDescribedPageDenialDoesNotReadCatalogues(t *testing.T) {
	a, translator := describedCatalogueFixture(t)
	a.access.allows = func(_ contractshttp.Context, _ string) bool { return false }
	ctx := request(t)
	ctx.request.origin.Header.Set("X-Inertia", "true")
	render(t, a.Page(ctx, selection(), memberData{Rows: []member{}}, ui.Controls{}, nil, nil))
	if ctx.response.recorder.Code != http.StatusForbidden {
		t.Fatalf("denied page status = %d", ctx.response.recorder.Code)
	}
	if translator.reads != 0 {
		t.Fatalf("denied page read catalogues %d times", translator.reads)
	}
}

func TestLegacyPageStillInfersCatalogueFromComponent(t *testing.T) {
	describedCatalogueFixture(t)
	ctx := request(t)
	ctx.request.origin.Header.Set("X-Inertia", "true")
	render(t, corehttp.Page(ctx, "access/Members", nil, nil, corehttp.PageOptions{OwnerMessageKeys: []string{"members.title"}}))
	want := map[string]string{"core.cancel": "Cancel", "access.members.title": "Members"}
	if got := readPageMessages(t, ctx); !maps.Equal(got, want) {
		t.Fatalf("legacy page messages = %v, want %v", got, want)
	}
}

func TestDescribedPageCannotOverrideItsCompiledMessageOwner(t *testing.T) {
	a, _ := describedCatalogueFixture(t)
	ctx := request(t)
	ctx.request.origin.Header.Set("X-Inertia", "true")
	options := []corehttp.PageOptions{{MessageOwner: "other", OwnerMessageKeys: []string{"members.title"}}}
	render(t, a.Page(ctx, selection(), memberData{Rows: []member{}}, ui.Controls{}, nil, nil, options...))
	want := map[string]string{"core.cancel": "Cancel", "access.members.title": "Members"}
	if got := readPageMessages(t, ctx); !maps.Equal(got, want) {
		t.Fatalf("caller replaced the compiled catalogue owner: %v", got)
	}
	if options[0].MessageOwner != "other" {
		t.Fatal("adapter mutated caller-owned options")
	}
}

func TestStatusPageDoesNotRetainDescribedMessageOwner(t *testing.T) {
	describedCatalogueFixture(t)
	ctx := request(t)
	ctx.request.origin.Header.Set("X-Inertia", "true")
	render(t, corehttp.Page(ctx, "kit/DescribedPage", nil, nil,
		corehttp.PageOptions{Status: http.StatusNotFound, MessageOwner: "access"}))
	if ctx.response.recorder.Code != http.StatusNotFound {
		t.Fatalf("status page returned %d", ctx.response.recorder.Code)
	}
	want := map[string]string{"core.cancel": "Cancel"}
	if got := readPageMessages(t, ctx); !maps.Equal(got, want) {
		t.Fatalf("status page retained an unrelated owner catalogue: %v", got)
	}
}
