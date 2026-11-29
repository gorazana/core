package featuretest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gorazana/core/facades"
	corehttp "github.com/gorazana/core/http"
)

// viteEntry is the entry the Inertia root passes to {{ vite }}.
const viteEntry = "core/resources/js/app.tsx"

// ViteBuild makes the Inertia root render and serve production asset tags.
// When `npm run build` has produced <public>/<build>/.vite/manifest.json,
// that real build is used unchanged, so the same test
// also proves the real assets. Otherwise a small synthetic build (manifest,
// hashed entry script and stylesheet) is written to a temporary directory and
// both the {{ vite }} helper (inertia.vite.public_path) and the /build static
// route are pointed at it for this test, so a test does not depend on a prior
// frontend build. It returns whether the synthetic build is in use.
//
// Call it before bootstrap.Boot: the Inertia manager reads its Vite
// configuration and derives its asset version once, and routes are installed
// during boot. Tests in one package share one booted application.
func ViteBuild(t *testing.T) (synthetic bool) {
	t.Helper()
	config := facades.Config()
	public := config.GetString("inertia.vite.public_path", "public")
	buildDir := config.GetString("inertia.vite.build_dir", "build")
	// Only the current Vite layout counts as a real build: it is what this
	// project's build emits, what the synthetic build writes and what tests
	// read. A stale legacy top-level manifest.json falls back to synthetic.
	if _, err := os.Stat(filepath.Join(public, buildDir, ".vite", "manifest.json")); err == nil {
		return false
	}

	root := t.TempDir()
	build := filepath.Join(root, buildDir)
	files := map[string]string{
		filepath.Join(".vite", "manifest.json"): `{"` + viteEntry + `":{"file":"assets/app-synthetic.js","src":"` + viteEntry +
			`","isEntry":true,"css":["assets/app-synthetic.css"]}}`,
		filepath.Join("assets", "app-synthetic.js"):  "export {};\n",
		filepath.Join("assets", "app-synthetic.css"): ":root{}\n",
	}
	for name, content := range files {
		target := filepath.Join(build, name)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	previousPublic := config.Get("inertia.vite.public_path")
	config.Add("inertia.vite.public_path", root)
	previousBuild, hadBuild := corehttp.CoreStaticAssets["/build"]
	corehttp.CoreStaticAssets["/build"] = build
	t.Cleanup(func() {
		config.Add("inertia.vite.public_path", previousPublic)
		if hadBuild {
			corehttp.CoreStaticAssets["/build"] = previousBuild
		} else {
			delete(corehttp.CoreStaticAssets, "/build")
		}
	})
	t.Logf("no Vite manifest under %s; using a synthetic build in %s (run npm run build to test the real assets)", filepath.Join(public, buildDir), build)
	return true
}
