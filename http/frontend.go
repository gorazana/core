package http

import (
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"sync"

	goravelinertia "github.com/goravel/inertia"
	inertiafacades "github.com/goravel/inertia/facades"

	"github.com/gorazana/core/facades"
)

// FrontendNoticeFunc is the root template function that explains an
// unbuilt frontend. The Inertia root calls it in <body>.
const FrontendNoticeFunc = "frontendNotice"

// FrontendAssets locates what the {{ vite }} helper of goravel/inertia
// reads (vite.go: the hot file, then the configured dev URL, then the build
// manifest under <public>/<build>/.vite/manifest.json or manifest.json).
type FrontendAssets struct {
	PublicPath, BuildDir, HotFile, DevURL string
}

// Missing reports whether {{ vite }} has nothing to load: no running dev
// server (hot file or dev URL) and no build manifest. The helper then emits
// only an HTML comment and the page stays empty.
func (a FrontendAssets) Missing() bool {
	if data, err := os.ReadFile(a.HotFile); err == nil && strings.TrimSpace(string(data)) != "" {
		return false
	}
	if strings.TrimSpace(a.DevURL) != "" {
		return false
	}
	for _, manifest := range []string{
		filepath.Join(a.PublicPath, a.BuildDir, ".vite", "manifest.json"),
		filepath.Join(a.PublicPath, a.BuildDir, "manifest.json"),
	} {
		if _, err := os.Stat(manifest); err == nil {
			return false
		}
	}
	return true
}

const frontendMissingHTML = `<main class="ui-frontend-missing" role="alert">` +
	`<h1>The frontend is not built</h1>` +
	`<p>This page needs its JavaScript and CSS, and neither the Vite build (public/build) nor a running Vite dev server (public/hot) was found.</p>` +
	`<p>Build it once with <code>npm run build</code>, or run everything with hot reload: <code>npm run dev</code>.</p>` +
	`</main>`

// FrontendNotice returns the template function. Outside production it shows
// a plain, semantic message (no inline styles: the CSP forbids them and no
// stylesheet exists without the build), checked on every render so it
// disappears as soon as Vite or a build appears. In production it checks
// once, logs an error if the assets are missing, and the function renders
// nothing, so production pages do no filesystem work for it.
func FrontendNotice(assets FrontendAssets, production bool, logError func(string)) func() template.HTML {
	if production {
		if assets.Missing() {
			logError("frontend assets are missing: no Vite manifest under " + filepath.Join(assets.PublicPath, assets.BuildDir) + " and no " + assets.HotFile + "; run npm run build before deploying")
		}
		return func() template.HTML { return "" }
	}
	return func() template.HTML {
		if !assets.Missing() {
			return ""
		}
		return template.HTML(frontendMissingHTML)
	}
}

var (
	frontendNoticeMu        sync.Mutex
	frontendNoticeInstalled bool
)

// The template function needs the manager's engines; fail the build, not
// every page, if goravel/inertia stops exposing them.
var _ interface {
	GetAdapter() *goravelinertia.Adapter
} = (*goravelinertia.InertiaManager)(nil)

// InstallFrontendNotice shares FrontendNoticeFunc with the Inertia root
// engines (and the CSR fallback when SSR is on). It runs before each render
// until it succeeds, after the Inertia provider has registered its manager.
// The root template calls the function unconditionally, so a manager it
// cannot reach is logged rather than left to fail every render with
// "function frontendNotice not defined".
func InstallFrontendNotice() {
	frontendNoticeMu.Lock()
	defer frontendNoticeMu.Unlock()
	if frontendNoticeInstalled {
		return
	}
	manager, ok := inertiafacades.Inertia().(interface {
		GetAdapter() *goravelinertia.Adapter
	})
	if !ok || manager.GetAdapter() == nil {
		facades.Log().Error("the Inertia manager exposes no adapter, so " + FrontendNoticeFunc + " is not installed and the root template cannot render")
		return
	}
	config := facades.Config()
	assets := FrontendAssets{
		PublicPath: config.GetString("inertia.vite.public_path", "public"),
		BuildDir:   config.GetString("inertia.vite.build_dir", "build"),
		HotFile:    config.GetString("inertia.vite.hot_file", "public/hot"),
		DevURL:     config.GetString("inertia.vite.dev_url", ""),
	}
	notice := FrontendNotice(assets, strings.EqualFold(strings.TrimSpace(config.GetString("app.env")), "production"),
		func(message string) { facades.Log().Error(message) })
	adapter := manager.GetAdapter()
	adapter.Inertia().ShareFunc(FrontendNoticeFunc, notice)
	if csr := adapter.CSR(); csr != nil {
		csr.ShareFunc(FrontendNoticeFunc, notice)
	}
	frontendNoticeInstalled = true
}
