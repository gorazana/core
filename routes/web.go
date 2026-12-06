package routes

import (
	"mime"
	nethttp "net/http"
	"reflect"
	"slices"
	"strings"

	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/route"

	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
)

// Web registers Core's public routes using the application's configured paths
// and explicitly supplied inventory of linked module source directories. It is
// called by the core.routes callback during boot, before registry Finalize.
func Web(app foundation.Application, router route.Router, sourceDirectories map[string]string) (err error) {
	defer func() {
		if failure := recover(); failure != nil {
			if cause, ok := failure.(error); ok {
				err = errs.Wrap(cause, errs.Unavailable, "core.routes.unavailable")
			} else {
				err = errs.New(errs.Unavailable, "core.routes.unavailable", "")
			}
		}
	}()
	registry, err := module.Of(app)
	if err != nil {
		return err
	}
	if err := registry.Err(); err != nil {
		return err
	}
	if nilRouteValue(router) {
		return errs.New(errs.Unavailable, "core.routes.unavailable", "")
	}
	applicationRouter := app.MakeRoute()
	if nilRouteValue(applicationRouter) {
		return errs.New(errs.Unavailable, "core.routes.unavailable", "")
	}

	// Resolve every input before mutating the router. A broken icon catalogue or
	// application path must prevent boot without partially exposing routes.
	prefixes := make([]string, 0, len(corehttp.CoreStaticAssets))
	directories := map[string]string{}
	for prefix, directory := range corehttp.CoreStaticAssets {
		if prefix == "/brand/icons" && directory == "core/resources/brand/icons" {
			continue
		}
		prefixes = append(prefixes, prefix)
		directories[prefix] = staticAssetDirectory(app, prefix, directory)
	}
	slices.Sort(prefixes)
	var icons nethttp.FileSystem
	if directory, exists := corehttp.CoreStaticAssets["/brand/icons"]; !exists || directory == "core/resources/brand/icons" {
		var active []string
		for _, installed := range registry.Modules() {
			active = append(active, installed.Manifest().Key)
		}
		icons, err = corehttp.BrandIconFSWithResources(app.BasePath(), app.ResourcePath(), active, sourceDirectories)
		if err != nil {
			return errs.Wrap(err, errs.Invalid, "core.routes.icons_invalid")
		}
	}
	// Keep browser manifest delivery independent of the host's MIME database.
	if err := mime.AddExtensionType(".webmanifest", "application/manifest+json"); err != nil {
		return errs.Wrap(err, errs.Invalid, "core.routes.manifest_mime_invalid")
	}

	// Gin's unmatched-request path has no application response renderer. Register
	// an explicit native fallback so timeout buffering still emits the 404 status.
	// Unmatched requests may be public content (a content module serves them
	// through corehttp.PublicPages); the bare root has a core welcome page.
	applicationRouter.Fallback(corehttp.FallbackResponse)
	router.Get("/", corehttp.FallbackResponse).Name("core.public.home")

	// The brand palette stylesheet is same-origin and CSP-safe. The tenant or
	// platform setting chooses the palette without inline styles.
	router.Get("/theme.css", func(ctx http.Context) http.Response {
		ctx.Response().Header("Cache-Control", "private, no-store")
		ctx.Response().Header("X-Content-Type-Options", "nosniff")
		return ctx.Response().Data(http.StatusOK, "text/css; charset=utf-8", []byte(corehttp.CurrentBrandStylesheet(ctx)))
	}).Name("core.brand.styles")
	for _, prefix := range prefixes {
		router.Static(strings.TrimPrefix(prefix, "/"), directories[prefix])
	}
	if icons != nil {
		router.StaticFS("brand/icons", icons)
	}
	return nil
}

// Rebase only the well-known defaults. Explicit application or fixture map
// overrides keep their original base-relative/absolute path semantics.
func staticAssetDirectory(app foundation.Application, prefix, directory string) string {
	switch {
	case prefix == "/public" && directory == "public":
		return app.PublicPath()
	case prefix == "/build" && directory == "public/build":
		return app.PublicPath("build")
	case prefix == "/brand/identity" && directory == "core/resources/brand/identity":
		return app.ResourcePath("brand", "identity")
	default:
		return app.BasePath(directory)
	}
}

func nilRouteValue(value any) bool {
	if value == nil {
		return true
	}
	switch v := reflect.ValueOf(value); v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	default:
		return false
	}
}
