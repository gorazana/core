package controllers

import (
	"context"
	"errors"
	"io/fs"
	"reflect"
	"strings"

	"github.com/goravel/framework/contracts/foundation"
	contractshttp "github.com/goravel/framework/contracts/http"

	"github.com/gorazana/core/contracts"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
)

// HelpArticle returns only the freshly authorized item's rendered content.
func (c *WorkspaceController) HelpArticle(ctx contractshttp.Context) contractshttp.Response {
	ctx.Response().Header("Cache-Control", "no-store")
	article, err := helpArticleView(c.app, ctx, ctx.Request().Route("key"))
	if err != nil {
		switch errs.KindOf(err) {
		case errs.NotFound:
			return corehttp.NotFoundResponse(ctx)
		case errs.Unauthenticated:
			return corehttp.UnauthorizedResponse(ctx)
		default:
			corehttp.ReportFailure(ctx, "Help article", helpUnavailable(err))
			return corehttp.UnavailableResponse(ctx)
		}
	}
	return corehttp.SuccessResponse(ctx, article)
}

func helpArticleView(app foundation.Application, ctx context.Context, key string) (view corehttp.HelpArticleView, err error) {
	defer func() {
		if failure := recover(); failure != nil {
			cause, _ := failure.(error)
			view, err = corehttp.HelpArticleView{}, helpUnavailable(cause)
		}
	}()
	item, err := readHelpArticle(app, ctx, key)
	if err != nil {
		return corehttp.HelpArticleView{}, err
	}
	// Resolve while cookie/header information still belongs to this request.
	// The original Help adapter selects French only for a "fr" locale prefix;
	// every other answer uses English. Missing content never changes language.
	locale := "en"
	value, resolveErr := app.Make(contracts.LocaleResolverBinding)
	if resolver, ok := value.(contracts.LocaleResolver); resolveErr == nil && ok && !nilHelpArticleValue(resolver) && strings.HasPrefix(resolver.Resolve(ctx).Locale, "fr") {
		locale = "fr"
	}
	if err := helpRequest(ctx); err != nil {
		return corehttp.HelpArticleView{}, err
	}
	work := ctx
	if request, ok := ctx.(contractshttp.Context); ok {
		work = request.Context()
	}
	regional := scope.From(ctx)
	regional.Locale = locale
	work = scope.With(work, regional)

	raw, err := fs.ReadFile(item.Body, locale+".md")
	if err != nil {
		return corehttp.HelpArticleView{}, helpUnavailable(err)
	}
	if err := helpRequest(work); err != nil {
		return corehttp.HelpArticleView{}, err
	}
	if len(raw) == 0 {
		return corehttp.HelpArticleView{}, helpUnavailable(errors.New("empty Help article"))
	}
	document, err := renderHelpMarkdown(string(raw))
	if err != nil {
		return corehttp.HelpArticleView{}, helpUnavailable(err)
	}
	title := item.Title
	value, resolveErr = app.Make(contracts.TranslatorBinding)
	if translator, ok := value.(contracts.Translator); resolveErr == nil && ok && !nilHelpArticleValue(translator) {
		title = translator.Text(work, title, nil)
	}
	if err := helpRequest(work); err != nil {
		return corehttp.HelpArticleView{}, err
	}
	return corehttp.HelpArticleView{Key: item.Key, Title: title, HTML: document.HTML, TOC: document.TOC}, nil
}

func nilHelpArticleValue(value any) bool {
	if value == nil {
		return true
	}
	reflected := reflect.ValueOf(value)
	switch reflected.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return reflected.IsNil()
	}
	return false
}
