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
	icons, err := BrandIconFS(root, []string{"installed", "flat"}, nil)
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
			if _, err := BrandIconFS(root, []string{"installed"}, nil); err == nil {
				t.Fatal("accepted unsafe or ambiguous assets")
			}
		})
	}
}

func TestBrandIconsLinkedPackageRoot(t *testing.T) {
	for _, kind := range []string{"package", "missing-module-go", "linked-resources", "linked-icon"} {
		t.Run(kind, func(t *testing.T) {
			root, checkout := t.TempDir(), t.TempDir()
			group := filepath.Join(root, "modules", "records")
			if err := os.MkdirAll(group, 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(checkout, filepath.Join(group, "inventory")); err != nil {
				t.Fatal(err)
			}
			if kind != "missing-module-go" {
				iconFixture(t, checkout, "module.go", "package inventory\n")
			}
			const icon = "resources/brand/icons/owned.svg"
			switch kind {
			case "linked-resources":
				outside := t.TempDir()
				iconFixture(t, outside, icon, "<svg/>")
				if err := os.Symlink(filepath.Join(outside, "resources"), filepath.Join(checkout, "resources")); err != nil {
					t.Fatal(err)
				}
			case "linked-icon":
				outside := t.TempDir()
				iconFixture(t, outside, "owned.svg", "<svg/>")
				if err := os.MkdirAll(filepath.Join(checkout, filepath.Dir(icon)), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(outside, "owned.svg"), filepath.Join(checkout, icon)); err != nil {
					t.Fatal(err)
				}
			default:
				iconFixture(t, checkout, icon, "<svg>owned</svg>")
			}

			sourceDirectories := map[string]string{}
			if kind != "missing-module-go" {
				sourceDirectories["inventory"] = filepath.Join(group, "inventory")
			}
			icons, err := BrandIconFS(root, []string{"inventory"}, sourceDirectories)
			if kind != "package" {
				if err == nil {
					t.Fatal("accepted an unrecognized module link or a linked asset")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			file, err := icons.Open("/owned.svg")
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			if data, err := io.ReadAll(file); err != nil || string(data) != "<svg>owned</svg>" {
				t.Fatalf("owned.svg = %q, %v", data, err)
			}
		})
	}
}

func TestPackagedBrandIconsNeedOnlyExtractedResources(t *testing.T) {
	root, extracted := t.TempDir(), t.TempDir()
	iconFixture(t, root, "core/resources/brand/icons/shared.svg", "<svg>shared</svg>")
	iconFixture(t, root, "modules/group/installed/resources/brand/icons/owned.svg", "<svg>owned</svg>")
	iconFixture(t, root, "modules/group/absent/resources/brand/icons/absent.svg", "<svg>absent</svg>")
	files, err := BrandIconFiles(root, []string{"installed"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("packed icon catalogue = %v", files)
	}
	for name, data := range files {
		iconFixture(t, extracted, filepath.Join("brand/icons", name), string(data))
	}
	// A checkout may coexist with the extracted bundle. It must not be merged
	// again (which would duplicate the active module's already-packed icon).
	for _, sourceRoot := range []string{root, t.TempDir()} {
		icons, err := BrandIconFSWithResources(sourceRoot, extracted, []string{"installed"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"shared.svg", "owned.svg"} {
			file, err := icons.Open(name)
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(file)
			file.Close()
			if err != nil || string(data) != string(files[name]) {
				t.Fatalf("%s: %q, %v", name, data, err)
			}
		}
		if _, err := icons.Open("absent.svg"); err == nil {
			t.Fatal("inactive icon packaged")
		}
	}
	// Ordinary application resources still include the active module directory.
	ordinary, err := BrandIconFSWithResources(root, filepath.Join(root, "core/resources"), []string{"installed"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	file, err := ordinary.Open("owned.svg")
	if err != nil {
		t.Fatal(err)
	}
	file.Close()
}

func TestPackagedBrandIconsRejectLinkedDirectoriesAndFiles(t *testing.T) {
	for _, kind := range []string{"resource-link", "icons-link", "file-link", "invalid-name"} {
		t.Run(kind, func(t *testing.T) {
			root, resources, outside := t.TempDir(), t.TempDir(), t.TempDir()
			iconFixture(t, outside, "shared.svg", "<svg/>")
			switch kind {
			case "resource-link":
				link := filepath.Join(root, "resources")
				if err := os.Symlink(resources, link); err != nil {
					t.Fatal(err)
				}
				resources = link
			case "icons-link":
				if err := os.MkdirAll(filepath.Join(resources, "brand"), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, filepath.Join(resources, "brand/icons")); err != nil {
					t.Fatal(err)
				}
			case "file-link":
				if err := os.MkdirAll(filepath.Join(resources, "brand/icons"), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(outside, "shared.svg"), filepath.Join(resources, "brand/icons/shared.svg")); err != nil {
					t.Fatal(err)
				}
			case "invalid-name":
				iconFixture(t, resources, "brand/icons/Unsafe.svg", "<svg/>")
			}
			if _, err := BrandIconFSWithResources(root, resources, nil, nil); err == nil {
				t.Fatal("unsafe packaged icon accepted")
			}
		})
	}
}
