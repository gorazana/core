package profiles

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/gorazana/core/internal/corecompat"
)

func TestProfilesPinCurrentCore(t *testing.T) {
	paths, err := fs.Glob(definitions, "*.json")
	if err != nil || len(paths) == 0 {
		t.Fatalf("enumerate shipped profiles: %v (%d found)", err, len(paths))
	}
	for _, path := range paths {
		name := strings.TrimSuffix(path, ".json")
		t.Run(name, func(t *testing.T) {
			profile, err := Load(name)
			if err != nil {
				t.Fatal(err)
			}
			if profile.Core != corecompat.DevelopmentVersion {
				t.Errorf("profile core pin %s, candidate core %s; update the tested set for this release", profile.Core, corecompat.DevelopmentVersion)
			}
		})
	}
}
