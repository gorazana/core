package corecompat

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRanges(t *testing.T) {
	for _, c := range []struct {
		r, v string
		ok   bool
	}{
		{"", "(devel)", true}, {"^0.6", "v0.6.0", true}, {"^0.6", "0.7.0", false}, {"^0.6", "0.6.1-rc.1", false}, {"^0.6.1-rc.1", "v0.6.1-rc.2", true}, {"^0.6.1-rc.1", "v0.6.2-rc.1", false}, {"^0.0.1", "v0.0.2", false}, {"^2", "2.9.1", true}, {"~1.2", "1.3.0", false}, {">=0.6.0 <0.7.0 || =2", "v2.0.0", true}, {"1.2.3", "1.2.3+build", true}, {"~broken", "v1", false}, {"^1 ||", "v1", false},
	} {
		if got := Check("inventory", c.r, c.v); (got == nil) != c.ok {
			t.Errorf("%q with %q = %v, want compatible %t", c.r, c.v, got, c.ok)
		}
	}
}

func TestAppVersion(t *testing.T) {
	for _, c := range []struct{ extra, want string }{
		{"", "v0.0.0"},
		{"replace github.com/gorazana/core => ../core", DevelopmentVersion},
		{"replace github.com/gorazana/core => ../core\nreplace github.com/gorazana/core v0.0.0 => github.com/gorazana/core v0.7.0", "v0.7.0"},
	} {
		dir := t.TempDir()
		raw := "module app\nrequire github.com/gorazana/core v0.0.0\n" + c.extra + "\n"
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(raw), 0644); err != nil {
			t.Fatal(err)
		}
		got, err := AppVersion(dir)
		if err != nil || got != c.want {
			t.Fatalf("replacement %q: got %s, %v", c.extra, got, err)
		}
	}
}
