package controllers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	frameworkaccess "github.com/goravel/framework/auth/access"
	contractsaccess "github.com/goravel/framework/contracts/auth/access"
	"github.com/goravel/framework/contracts/binding"
	contractshttp "github.com/goravel/framework/contracts/http"
	framework "github.com/goravel/framework/foundation"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/database"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/http/pipeline"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/ui"
)

func TestHelpArticleEndpointRechecksPermissionBeforeReadingContent(t *testing.T) {
	for _, state := range []string{"allowed", "permission denied", "Gate Before denied", "unknown key", "cancelled"} {
		t.Run(state, func(t *testing.T) {
			f := newHelpFixture(t)
			f.addRoute("files", "files.documents", "files.documents.index", "/files", &pipeline.RouteRule{Permission: "files.documents.view"})
			body := articleFiles()
			ui.Help.Add(module.For(f.app, "files"), ui.HelpItem{Key: "files.intro", Title: "files.intro_title", Body: body, Route: "files.documents"})
			before, permission := 0, 0
			gate := frameworkaccess.NewGate(t.Context())
			gate.Before(func(ctx context.Context, _ string, _ map[string]any) contractsaccess.Response {
				before++
				if scope.From(ctx).Actor.ID != 31 || scope.From(ctx).Tenant != 7 {
					t.Fatal("article authorization lost the request scope")
				}
				if state == "Gate Before denied" {
					return frameworkaccess.NewDenyResponse("Additional verification is required.")
				}
				return nil
			})
			gate.Define("files.documents.view", func(context.Context, map[string]any) contractsaccess.Response {
				permission++
				if state == "permission denied" {
					return frameworkaccess.NewDenyResponse("Permission is required.")
				}
				return frameworkaccess.NewAllowResponse()
			})
			f.app.Instance(binding.Gate, gate)
			f.finalize(t)
			body.opened = nil
			controller := helpPageController(t, f)
			ctx, response := articleRequest(t, "files.intro")
			if state == "unknown key" {
				ctx.request.key = "../files.intro"
			}
			if state == "cancelled" {
				work, cancel := context.WithCancel(ctx.base)
				cancel()
				ctx.base = work
			}
			controller.HelpArticle(ctx)
			wantStatus := 404
			if state == "allowed" {
				wantStatus = 200
			} else if state == "cancelled" {
				wantStatus = 503
			}
			if response.status != wantStatus || response.headers["Cache-Control"] != "no-store" {
				t.Fatalf("article status=%d headers=%v body=%s", response.status, response.headers, response.body)
			}
			if state == "cancelled" {
				if before != 0 || permission != 0 {
					t.Fatal("cancelled article reached Gate")
				}
			} else if before != 1 || (state == "Gate Before denied" && permission != 0) {
				t.Fatalf("Gate decision bypassed: Before=%d permission=%d", before, permission)
			}
			if state != "allowed" {
				if len(body.opened) != 0 || strings.Contains(string(response.body), "English body") || strings.Contains(string(response.body), "files.intro") {
					t.Fatalf("unavailable article read or exposed content: opened=%v body=%s", body.opened, response.body)
				}
				return
			}
			var view corehttp.HelpArticleView
			if err := json.Unmarshal(response.body, &view); err != nil {
				t.Fatal(err)
			}
			if view.Key != "files.intro" || view.Title != "files.intro_title" || !strings.Contains(view.HTML, "English body") || len(view.TOC) != 1 || view.TOC[0].ID != "section-1" {
				t.Fatalf("article content changed: %+v", view)
			}
			var wire map[string]any
			if err := json.Unmarshal(response.body, &wire); err != nil || len(wire) != 4 || wire["key"] == nil || wire["title"] == nil || wire["html"] == nil || wire["toc"] == nil {
				t.Fatalf("article exposed fields outside key/title/html/toc: %s, %v", response.body, err)
			}
		})
	}
}

func TestHelpArticleEndpointDoesNotReuseARevokedGrant(t *testing.T) {
	f := newHelpFixture(t)
	f.addRoute("files", "files.documents", "files.documents.index", "/files", &pipeline.RouteRule{Permission: "files.documents.view"})
	body := articleFiles()
	ui.Help.Add(module.For(f.app, "files"), ui.HelpItem{Key: "files.intro", Title: "Title", Body: body, Route: "files.documents"})
	allowed, checks := true, 0
	gate := frameworkaccess.NewGate(t.Context())
	gate.Define("files.documents.view", func(context.Context, map[string]any) contractsaccess.Response {
		checks++
		if allowed {
			return frameworkaccess.NewAllowResponse()
		}
		return frameworkaccess.NewDenyResponse("Revoked.")
	})
	f.app.Instance(binding.Gate, gate)
	f.finalize(t)
	body.opened = nil
	controller := helpPageController(t, f)
	ctx, response := articleRequest(t, "files.intro")
	controller.HelpArticle(ctx)
	if response.status != 200 || len(body.opened) == 0 {
		t.Fatalf("positive control failed: %d %s", response.status, response.body)
	}
	opened := len(body.opened)
	allowed = false
	ctx, response = articleRequest(t, "files.intro")
	controller.HelpArticle(ctx)
	if response.status != 404 || checks != 2 || len(body.opened) != opened {
		t.Fatalf("cached grant read a revoked article: status=%d checks=%d opened=%v", response.status, checks, body.opened)
	}
}

func TestHelpArticleLocaleAndTranslationUseTheOwningApplication(t *testing.T) {
	for _, locale := range []string{"en", "fr", "fr-CA", "de", ""} {
		t.Run(locale, func(t *testing.T) {
			first, second := newHelpFixture(t), newHelpFixture(t)
			firstBody, otherBody := articleFiles(), articleFiles()
			otherBody.FS = fstest.MapFS{"en.md": {Data: []byte("# Other\nOther application body")}, "fr.md": {Data: []byte("# Autre\nAutre application")}}
			for _, entry := range []struct {
				f    helpFixture
				body fs.FS
			}{{first, firstBody}, {second, otherBody}} {
				ui.Help.Add(module.For(entry.f.app, "files"), ui.HelpItem{Key: "files.intro", Title: "files.intro_title", Body: entry.body})
				entry.f.finalize(t)
			}
			firstBody.opened, otherBody.opened = nil, nil
			controller := helpPageController(t, first)
			helpPageController(t, second)
			wantLocale := "en"
			if strings.HasPrefix(locale, "fr") {
				wantLocale = "fr"
			}
			resolver := &articleLocaleResolver{resolve: func(ctx context.Context) string {
				request, ok := ctx.(contractshttp.Context)
				if !ok || request.Request().Cookie("ui_lang") != locale || request.Request().Header("Accept-Language") != "fr-FR, en;q=0.5" {
					t.Fatal("locale was resolved after the native request was detached")
				}
				return request.Request().Cookie("ui_lang")
			}}
			first.app.Instance(contracts.LocaleResolverBinding, resolver)
			first.app.Instance(contracts.TranslatorBinding, articleTranslator{translate: func(ctx context.Context, key string) string {
				if _, retained := ctx.(contractshttp.Context); retained {
					t.Fatal("article translation retained the pooled HTTP context")
				}
				got := scope.From(ctx)
				if got.Locale != wantLocale || got.Tenant != 7 || got.Actor.ID != 31 {
					t.Fatalf("detached article scope changed: %+v", got)
				}
				return "First " + wantLocale + " " + key
			}})
			second.app.Instance(contracts.LocaleResolverBinding, &articleLocaleResolver{resolve: func(context.Context) string { return "fr" }})
			second.app.Instance(contracts.TranslatorBinding, articleTranslator{translate: func(context.Context, string) string { return "Other application title" }})
			ctx, response := articleRequest(t, "files.intro")
			ctx.request.locale = locale
			ctx.request.accepted = "fr-FR, en;q=0.5"
			if framework.App != second.app {
				t.Fatal("negative control must select the other global application")
			}
			controller.HelpArticle(ctx)
			var view corehttp.HelpArticleView
			if err := json.Unmarshal(response.body, &view); err != nil || response.status != 200 {
				t.Fatalf("article response=%d %s, %v", response.status, response.body, err)
			}
			wantBody := "English body"
			if wantLocale == "fr" {
				wantBody = "Corps français"
			}
			if view.Title != "First "+wantLocale+" files.intro_title" || !strings.Contains(view.HTML, wantBody) || len(otherBody.opened) != 0 || resolver.calls != 1 {
				t.Fatalf("another application or locale was adopted: %+v reads=%v resolver=%d", view, otherBody.opened, resolver.calls)
			}
			if !reflect.DeepEqual(firstBody.opened, []string{wantLocale + ".md"}) {
				t.Fatalf("article looked up another body locale: %v", firstBody.opened)
			}
		})
	}
}

func TestHelpArticleRejectsMissingOrInvalidSelectedContent(t *testing.T) {
	for _, failure := range []string{"missing selected locale", "empty", "oversized", "read failure", "read panic", "cancel during read", "request failure during read"} {
		t.Run(failure, func(t *testing.T) {
			f := newHelpFixture(t)
			body := articleFiles()
			cause := fmt.Errorf("private filesystem wrapper: %w", errs.New(errs.Unavailable, "files.volume.unavailable", ""))
			var cancel context.CancelFunc
			var requestContext context.Context
			ui.Help.Add(module.For(f.app, "files"), ui.HelpItem{Key: "files.intro", Title: "Private title", Body: body})
			f.finalize(t)
			body.opened = nil
			switch failure {
			case "missing selected locale":
				body.FS = fstest.MapFS{"en.md": {Data: []byte("Do not silently use this English body")}}
			case "empty":
				body.FS = fstest.MapFS{"fr.md": {Data: nil}}
			case "oversized":
				body.FS = fstest.MapFS{"fr.md": {Data: []byte(strings.Repeat("x", 65537))}}
			case "read failure":
				body.before = func(string) error { return cause }
			case "read panic":
				body.before = func(string) error { panic(cause) }
			case "cancel during read":
				body.before = func(string) error { cancel(); return nil }
			case "request failure during read":
				body.before = func(string) error { database.FailuresFrom(requestContext).Mark(cause); return nil }
			}
			controller := helpPageController(t, f)
			f.app.Instance(contracts.LocaleResolverBinding, &articleLocaleResolver{resolve: func(context.Context) string { return "fr" }})
			ctx, response := articleRequest(t, "files.intro")
			ctx.base, cancel = context.WithCancel(ctx.base)
			defer cancel()
			requestContext = ctx.base
			view, err := helpArticleView(f.app, ctx, "files.intro")
			if err == nil || view.Key != "" || view.HTML != "" || strings.Contains(err.Error(), "private filesystem") {
				t.Fatalf("invalid article returned content or private text: %+v, %v", view, err)
			}
			if failure == "read failure" || failure == "read panic" || failure == "request failure during read" {
				if !errors.Is(err, cause) {
					t.Fatalf("article lost the complete original cause: %v", err)
				}
			}
			if failure == "cancel during read" && !errors.Is(err, context.Canceled) {
				t.Fatalf("article lost cancellation: %v", err)
			}
			if failure == "oversized" {
				if cause := errors.Unwrap(err); cause == nil || cause.Error() != "help article exceeds 64 KiB" || errs.KindOf(err) != errs.Unavailable {
					t.Fatalf("renderer failure lost its bounded-source cause: %v", err)
				}
			}
			controller.HelpArticle(ctx)
			if response.status != 503 || response.headers["Cache-Control"] != "no-store" || strings.Contains(string(response.body), "Private title") || strings.Contains(string(response.body), "private filesystem") {
				t.Fatalf("invalid article escaped HTTP boundary: %d %v %s", response.status, response.headers, response.body)
			}
			for _, opened := range body.opened {
				if opened != "fr.md" {
					t.Fatalf("missing/invalid French article fell back to another file: %v", body.opened)
				}
			}
		})
	}
}

func TestHelpArticleEmptyTOCIsAnArray(t *testing.T) {
	f := newHelpFixture(t)
	ui.Help.Add(module.For(f.app, "files"), ui.HelpItem{Key: "files.intro", Title: "Title", Body: fstest.MapFS{"en.md": {Data: []byte("Plain paragraph")}, "fr.md": {Data: []byte("Paragraphe simple")}}})
	f.finalize(t)
	controller := helpPageController(t, f)
	ctx, response := articleRequest(t, "files.intro")
	controller.HelpArticle(ctx)
	if response.status != 200 || !strings.Contains(string(response.body), "\"toc\":[]") {
		t.Fatalf("empty TOC wire changed: %d %s", response.status, response.body)
	}
}

func TestHelpArticleEndpointRefusesAnUnavailableRegistry(t *testing.T) {
	for _, failure := range []string{"missing", "prepared", "late write"} {
		t.Run(failure, func(t *testing.T) {
			f := newHelpFixture(t)
			body := articleFiles()
			ui.Help.Add(module.For(f.app, "files"), ui.HelpItem{Key: "files.intro", Title: "Private title", Body: body})
			if failure != "prepared" {
				f.finalize(t)
			}
			body.opened = nil
			controller := helpPageController(t, f)
			if failure == "missing" {
				controller.app = nil
			}
			if failure == "late write" {
				ui.Help.Add(module.For(f.app, "files"), ui.HelpItem{Key: "files.late"})
			}
			ctx, response := articleRequest(t, "files.intro")
			controller.HelpArticle(ctx)
			if response.status != 503 || response.headers["Cache-Control"] != "no-store" || len(body.opened) != 0 || strings.Contains(string(response.body), "Private title") {
				t.Fatalf("unavailable registry exposed an article: %d %v reads=%v %s", response.status, response.headers, body.opened, response.body)
			}
		})
	}
}

type articleFS struct {
	fs.FS
	opened []string
	before func(string) error
}

func (f *articleFS) Open(name string) (fs.File, error) {
	f.opened = append(f.opened, name)
	if f.before != nil {
		if err := f.before(name); err != nil {
			return nil, err
		}
	}
	return f.FS.Open(name)
}

func articleFiles() *articleFS {
	return &articleFS{FS: fstest.MapFS{
		"en.md": {Data: []byte("# English\nEnglish body")},
		"fr.md": {Data: []byte("# Français\nCorps français")},
	}}
}

type articleLocaleResolver struct {
	resolve func(context.Context) string
	calls   int
}

func (r *articleLocaleResolver) Resolve(ctx context.Context) contracts.Regional {
	r.calls++
	return contracts.Regional{Locale: r.resolve(ctx)}
}
func (*articleLocaleResolver) Locales(context.Context) []string { return []string{"en", "fr"} }

type articleTranslator struct {
	contracts.Translator
	translate func(context.Context, string) string
}

func (t articleTranslator) Text(ctx context.Context, key string, _ map[string]any) string {
	return t.translate(ctx, key)
}

type helpArticleRequest struct {
	helpPageRequest
	key      string
	locale   string
	accepted string
}

func (r helpArticleRequest) Path() string { return "/api/help/articles/" + r.key }
func (r helpArticleRequest) Route(name string) string {
	if name == "key" {
		return r.key
	}
	return ""
}
func (r helpArticleRequest) Cookie(name string, _ ...string) string {
	if name == "ui_lang" {
		return r.locale
	}
	return ""
}
func (r helpArticleRequest) Header(name string, fallback ...string) string {
	if name == "Accept-Language" {
		return r.accepted
	}
	return r.helpPageRequest.Header(name, fallback...)
}

type helpArticleContext struct {
	helpPageContext
	request helpArticleRequest
}

func (c helpArticleContext) Context() context.Context              { return c.base }
func (c helpArticleContext) Request() contractshttp.ContextRequest { return c.request }

func articleRequest(t *testing.T, key string) (helpArticleContext, *helpPageResponse) {
	t.Helper()
	ctx, response := helpPageRequestContext(t)
	ctx.base = scope.WithTenant(ctx.base, 7)
	return helpArticleContext{helpPageContext: ctx, request: helpArticleRequest{key: key}}, response
}
