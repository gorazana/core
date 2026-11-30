package routes

import (
	"path/filepath"
	"testing"

	"github.com/goravel/framework/foundation/configuration"
	"github.com/goravel/framework/support"
	"github.com/goravel/framework/support/path"
)

func TestStaticAssetDefaultsUseConfiguredTargetPaths(t *testing.T) {
	before := support.Config.Paths
	t.Cleanup(func() { support.Config.Paths = before })
	root := t.TempDir()
	configuration.NewPaths().Public(filepath.Join(root, "public")).Resources(filepath.Join(root, "resources"))
	for _, test := range []struct{ prefix, directory, want string }{
		{"/public", "public", filepath.Join(root, "public")},
		{"/build", "public/build", filepath.Join(root, "public", "build")},
		{"/brand/identity", "core/resources/brand/identity", filepath.Join(root, "resources", "brand", "identity")},
		{"/build", "custom/build", path.Base("custom/build")},
		{"/build", filepath.Join(root, "explicit"), filepath.Join(root, "explicit")},
		{"/brand/identity", "custom/identity", path.Base("custom/identity")},
		{"/custom", "public/build", path.Base("public/build")},
		{"/brand/icons", "custom/icons", path.Base("custom/icons")},
	} {
		if got := staticAssetDirectory(test.prefix, test.directory); got != test.want {
			t.Errorf("%s -> %s = %s, want %s", test.prefix, test.directory, got, test.want)
		}
	}
}

func TestStaticAssetWebDefaultsStayUnderApplicationRoot(t *testing.T) {
	before := support.Config.Paths
	t.Cleanup(func() { support.Config.Paths = before })
	configuration.NewPaths().Public("public").Resources("core/resources")
	for prefix, directory := range map[string]string{"/public": "public", "/build": "public/build", "/brand/identity": "core/resources/brand/identity"} {
		if got := staticAssetDirectory(prefix, directory); got != path.Base(directory) {
			t.Errorf("web %s = %s, want %s", prefix, got, path.Base(directory))
		}
	}
}
