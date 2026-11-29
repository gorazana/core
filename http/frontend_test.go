package http

import (
	"bytes"
	"encoding/json"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func frontendFixture(t *testing.T) FrontendAssets {
	t.Helper()
	public := t.TempDir()
	return FrontendAssets{PublicPath: public, BuildDir: "build", HotFile: filepath.Join(public, "hot")}
}

func write(t *testing.T, file, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFrontendIsMissingOnlyWithoutManifestHotFileAndDevURL(t *testing.T) {
	assets := frontendFixture(t)
	if !assets.Missing() {
		t.Fatal("an empty public directory has no frontend")
	}
	write(t, assets.HotFile, "  \n")
	if !assets.Missing() {
		t.Fatal("an empty hot file is no dev server")
	}
	write(t, assets.HotFile, "http://localhost:5173")
	if assets.Missing() {
		t.Fatal("public/hot means Vite is running")
	}
	if err := os.Remove(assets.HotFile); err != nil {
		t.Fatal(err)
	}
	withURL := assets
	withURL.DevURL = "http://localhost:5173"
	if withURL.Missing() {
		t.Fatal("VITE_DEV_URL serves the assets")
	}
	for _, manifest := range []string{".vite/manifest.json", "manifest.json"} {
		built := frontendFixture(t)
		write(t, filepath.Join(built.PublicPath, "build", manifest), "{}")
		if built.Missing() {
			t.Fatalf("%s is a build", manifest)
		}
	}
}

func TestFrontendNoticeOutsideProductionExplainsWhatToRun(t *testing.T) {
	assets := frontendFixture(t)
	logged := 0
	notice := FrontendNotice(assets, false, func(string) { logged++ })
	html := string(notice())
	for _, want := range []string{"The frontend is not built", "<code>npm run build</code>", "<code>npm run dev</code>", `role="alert"`} {
		if !strings.Contains(html, want) {
			t.Errorf("notice lacks %q: %s", want, html)
		}
	}
	if strings.Contains(html, "style") || strings.Contains(html, "<script") {
		t.Fatalf("the notice must stay CSP-safe: %s", html)
	}
	if logged != 0 {
		t.Fatal("development does not log")
	}
	write(t, assets.HotFile, "http://localhost:5173")
	if notice() != "" {
		t.Fatal("the notice disappears once Vite runs, without a restart")
	}
}

func TestFrontendNoticeInProductionLogsOnceAndKeepsThePage(t *testing.T) {
	assets := frontendFixture(t)
	var messages []string
	notice := FrontendNotice(assets, true, func(message string) { messages = append(messages, message) })
	for range 3 {
		if notice() != "" {
			t.Fatal("production pages are unchanged")
		}
	}
	if len(messages) != 1 || !strings.Contains(messages[0], "npm run build") {
		t.Fatalf("logged %q, want one error", messages)
	}
	built := frontendFixture(t)
	write(t, filepath.Join(built.PublicPath, "build", ".vite", "manifest.json"), "{}")
	quiet := FrontendNotice(built, true, func(message string) { t.Fatalf("logged %q with a build", message) })
	if quiet() != "" {
		t.Fatal("a built frontend shows nothing")
	}
}

func TestInertiaRootShowsTheNoticeInTheBody(t *testing.T) {
	assets := frontendFixture(t)
	root, err := template.New("app.gohtml").Funcs(template.FuncMap{
		"raw":              func(s string) template.HTML { return template.HTML(s) },
		"vite":             func(string) template.HTML { return "<!-- vite: manifest not found -->" },
		"marshal":          func(v any) (template.JS, error) { b, err := json.Marshal(v); return template.JS(b), err },
		FrontendNoticeFunc: FrontendNotice(assets, false, func(string) {}),
	}).ParseFiles("../resources/inertia/app.gohtml")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := root.Execute(&out, map[string]any{"page": map[string]any{"component": "Welcome", "props": map[string]any{"title": "Welcome"}}}); err != nil {
		t.Fatal(err)
	}
	body := out.String()[strings.Index(out.String(), "<body"):]
	if !strings.Contains(body, "The frontend is not built") || strings.Index(body, "ui-frontend-missing") > strings.Index(body, `id="app"`) {
		t.Fatalf("the notice is not in the body before the app: %s", body)
	}
}
