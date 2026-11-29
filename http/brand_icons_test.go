package http

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func iconFixture(t *testing.T, root, path, body string) {
	t.Helper()
	name := filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestBrandIconsCombineActiveResourcesWithoutSourceMarkers(t *testing.T) {
	root := t.TempDir()
	iconFixture(t, root, "core/resources/brand/icons/shared.svg", "<svg>shared</svg>")
	iconFixture(t, root, "modules/group/installed/resources/brand/icons/owned.svg", "<svg>owned</svg>")
	iconFixture(t, root, "modules/flat/resources/brand/icons/flat.svg", "<svg>flat</svg>")
	iconFixture(t, root, "modules/group/absent/resources/brand/icons/absent.svg", "<svg>absent</svg>")
	icons, err := BrandIconFS(root, []string{"installed", "flat"})
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"shared", "owned", "flat"} {
		file, err := icons.Open("/" + role + ".svg")
		if err != nil {
			t.Fatalf("%s: %v", role, err)
		}
		data, err := io.ReadAll(file)
		file.Close()
		if err != nil || string(data) != "<svg>"+role+"</svg>" {
			t.Fatalf("%s: %q, %v", role, data, err)
		}
	}
	for _, path := range []string{"/absent.svg", "/", "/../shared.svg", "/nested/shared.svg", "/shared.svg/"} {
		if file, err := icons.Open(path); err == nil {
			file.Close()
			t.Fatalf("served %q", path)
		}
	}
	// Reading is from the validated immutable snapshot, even if a later deploy
	// changes the source path while a request is in flight.
	if err := os.Remove(filepath.Join(root, "modules/group/installed/resources/brand/icons/owned.svg")); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	http.FileServer(icons).ServeHTTP(response, httptest.NewRequest(http.MethodHead, "/owned.svg", nil))
	if response.Code != http.StatusOK || response.Body.Len() != 0 || response.Header().Get("Content-Type") != "image/svg+xml" {
		t.Fatalf("HEAD: %d %v %q", response.Code, response.Header(), response.Body.String())
	}
}

func TestBrandIconsRejectCollisionsAndUnsafeAssets(t *testing.T) {
	for _, kind := range []string{"collision", "invalid", "symlink", "directory-symlink", "duplicate-module"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			iconFixture(t, root, "core/resources/brand/icons/shared.svg", "<svg/>")
			directory := "modules/group/installed/resources/brand/icons/"
			switch kind {
			case "collision":
				iconFixture(t, root, directory+"shared.svg", "<svg/>")
			case "invalid":
				iconFixture(t, root, directory+"Unsafe.svg", "<svg/>")
			case "symlink":
				iconFixture(t, root, directory+"owned.svg", "<svg/>")
				if err := os.Symlink(filepath.Join(root, "core/resources/brand/icons/shared.svg"), filepath.Join(root, directory+"link.svg")); err != nil {
					t.Fatal(err)
				}
			case "directory-symlink":
				if err := os.MkdirAll(filepath.Join(root, "modules/group/installed/resources/brand"), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(root, "core/resources/brand/icons"), filepath.Join(root, directory)); err != nil {
					t.Fatal(err)
				}
			case "duplicate-module":
				iconFixture(t, root, directory+"owned.svg", "<svg/>")
				iconFixture(t, root, "modules/other/installed/resources/brand/icons/another.svg", "<svg/>")
			}
			if _, err := BrandIconFS(root, []string{"installed"}); err == nil {
				t.Fatal("accepted unsafe or ambiguous assets")
			}
		})
	}
}
