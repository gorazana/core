package installer

import (
	"bytes"
	"encoding/json"
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestInstallPublishesTheBrowserManifestURL(t *testing.T) {
	app := t.TempDir()
	if err := os.WriteFile(filepath.Join(app, "go.mod"), []byte("module myapp\n\nrequire github.com/goravel/framework v1.18.0\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Install(Options{Dir: app, SkipGoTidy: true, Out: &bytes.Buffer{}}); err != nil {
		t.Fatal(err)
	}
	rootTemplate, err := os.ReadFile(filepath.Join(app, "core", "resources", "inertia", "app.gohtml"))
	if err != nil {
		t.Fatal(err)
	}
	link := regexp.MustCompile(`<link rel="manifest" href="([^"]+)"`).FindSubmatch(rootTemplate)
	if len(link) != 2 {
		t.Fatal("the installed root template has no manifest URL")
	}
	if err := mime.AddExtensionType(".webmanifest", "application/manifest+json"); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	http.StripPrefix("/public/", http.FileServer(http.Dir(filepath.Join(app, "public")))).ServeHTTP(response, httptest.NewRequest("GET", string(link[1]), nil))
	if response.Code != 200 || !strings.HasPrefix(response.Header().Get("Content-Type"), "application/manifest+json") {
		t.Fatalf("browser manifest %s = %d %s", link[1], response.Code, response.Header().Get("Content-Type"))
	}
	var manifest struct {
		Name     string `json:"name"`
		StartURL string `json:"start_url"`
		Icons    []struct {
			Src string `json:"src"`
		} `json:"icons"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Name == "" || manifest.StartURL != "/" || len(manifest.Icons) == 0 {
		t.Fatalf("incomplete browser manifest: %s", response.Body.Bytes())
	}
	for _, icon := range manifest.Icons {
		const prefix = "/brand/identity/"
		if !strings.HasPrefix(icon.Src, prefix) {
			t.Fatalf("unexpected icon URL %q", icon.Src)
		}
		if _, err := os.Stat(filepath.Join(app, "core", "resources", "brand", "identity", strings.TrimPrefix(icon.Src, prefix))); err != nil {
			t.Fatalf("manifest icon %q was not published: %v", icon.Src, err)
		}
	}
}

func TestInstallPreservesTheHostManifest(t *testing.T) {
	app := t.TempDir()
	if err := os.Mkdir(filepath.Join(app, "public"), 0755); err != nil {
		t.Fatal(err)
	}
	const hostManifest = "{\n  \"name\": \"Host application\",\n  \"start_url\": \"/custom\"\n}\n"
	target := filepath.Join(app, "public", "site.webmanifest")
	if err := os.WriteFile(target, []byte(hostManifest), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "go.mod"), []byte("module myapp\n\nrequire github.com/goravel/framework v1.18.0\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Install(Options{Dir: app, SkipGoTidy: true, Out: &bytes.Buffer{}}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != hostManifest {
		t.Fatalf("host manifest changed: %q, %v", got, err)
	}
}
