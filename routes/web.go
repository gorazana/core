package routes

import (
	"strings"

	"mime"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/support/path"

	"github.com/gorazana/core/facades"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/module"
)

func Web() {
	// Gin's unmatched-request path has no application response renderer. Register
	// an explicit native fallback so timeout buffering still emits the 404 status.
	// Unmatched requests may be public content (a content module serves them
	// through corehttp.PublicPages); the bare root has a core welcome page.
	facades.Route().Fallback(corehttp.FallbackResponse)
	facades.Route().Get("/", corehttp.FallbackResponse).Name("core.public.home")
	// Keep browser manifest delivery independent of the host's MIME database.
	if err := mime.AddExtensionType(".webmanifest", "application/manifest+json"); err != nil {
		panic(err)
	}

	// The brand palette stylesheet: same origin and CSP-safe, chosen by the
	// tenant (or platform) setting, never inline styles.
	facades.Route().Get("/theme.css", func(ctx http.Context) http.Response {
		ctx.Response().Header("Cache-Control", "private, no-store")
		ctx.Response().Header("X-Content-Type-Options", "nosniff")
		return ctx.Response().Data(http.StatusOK, "text/css; charset=utf-8", []byte(corehttp.CurrentBrandStylesheet(ctx)))
	}).Name("core.brand.styles")

	for prefix, directory := range corehttp.CoreStaticAssets {
		if prefix == "/brand/icons" {
			continue
		}
		facades.Route().Static(strings.TrimPrefix(prefix, "/"), path.Base(directory))
	}
	var active []string
	for _, installed := range module.Current().ModuleList() {
		active = append(active, installed.Key)
	}
	icons, err := corehttp.BrandIconFS(path.Base(), active)
	if err != nil {
		panic(err)
	}
	facades.Route().StaticFS("brand/icons", icons)
}
