package console

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
)

func TestWriteRoutesClassifiesPublicationAndRenderFailures(t *testing.T) {
	root := t.TempDir()
	notDirectory := filepath.Join(root, "file")
	if err := os.WriteFile(notDirectory, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		dirs   map[string]string
		routes []module.NamedRoute
		code   string
	}{
		{"invalid owner", map[string]string{"UPPER": "modules/upper"}, nil, "core.routes.publication_invalid"},
		{"outside root", map[string]string{"alpha": filepath.Dir(root)}, nil, "core.routes.publication_invalid"},
		{"non-directory", map[string]string{"alpha": notDirectory}, nil, "core.routes.publication_invalid"},
		{"shared directory", map[string]string{"alpha": "modules/shared", "beta": "modules/shared"}, nil, "core.routes.publication_invalid"},
		{"unowned routes", nil, []module.NamedRoute{{Owner: "alpha", Name: "alpha.index"}}, "core.routes.publication_invalid"},
		{"render collision", map[string]string{"alpha": "modules/alpha"}, []module.NamedRoute{
			{Owner: "alpha", Name: "alpha.tasks"}, {Owner: "alpha", Name: "alpha.tasks.edit"},
		}, "core.routes.render_invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed, err := WriteRoutes(root, tc.dirs, tc.routes, false)
			var classified *errs.Error
			if !errors.As(err, &classified) || classified.Kind != errs.Invalid || classified.Code != tc.code || len(changed) != 0 {
				t.Fatalf("invalid publication lost its typed boundary error: changed=%v, err=%v", changed, err)
			}
		})
	}
	if _, err := os.Stat(filepath.Join(root, "modules")); !os.IsNotExist(err) {
		t.Fatalf("invalid publication created output before validation completed: %v", err)
	}
	if data, err := os.ReadFile(notDirectory); err != nil || string(data) != "keep" {
		t.Fatalf("invalid publication changed existing content: %q, %v", data, err)
	}
}

func TestWriteRoutesPreservesPrivateFilesystemCause(t *testing.T) {
	const private = "private-route-output-secret"
	root := filepath.Join(t.TempDir(), private+"\x00")
	_, err := WriteRoutes(root, map[string]string{"alpha": "modules/alpha"}, nil, false)
	var classified *errs.Error
	if !errors.As(err, &classified) || classified.Kind != errs.Internal || classified.Code != "core.routes.output_failed" {
		t.Fatalf("filesystem failure was not classified: %v", err)
	}
	// Windows rejects NUL in filepath.Abs before a filesystem call. Both
	// paths must retain their actual cause without exposing its diagnostic.
	if cause := classified.Unwrap(); cause == nil || !errors.Is(err, cause) {
		t.Fatal("filesystem failure lost its original private cause identity")
	}
	if strings.Contains(err.Error(), private) || strings.Contains(classified.Message, private) {
		t.Fatal("filesystem failure copied a private path into the public error")
	}
	_, err = readRouteOutput(filepath.Join(t.TempDir(), private+"\x00"))
	var cause *os.PathError
	if !errors.As(err, &classified) || classified.Kind != errs.Internal || classified.Code != "core.routes.output_failed" ||
		!errors.As(err, &cause) || !errors.Is(err, cause.Err) || !strings.Contains(cause.Path, private) {
		t.Fatalf("output metadata failure lost its typed filesystem cause: %v", err)
	}
	if strings.Contains(err.Error(), private) || strings.Contains(classified.Message, private) {
		t.Fatal("output metadata failure exposed its private path")
	}
	if changed, err := WriteRoutes(t.TempDir(), nil, nil, true); err != nil || len(changed) != 0 {
		t.Fatalf("empty valid route publication did not return genuine nil: %v, %v", changed, err)
	}
}
