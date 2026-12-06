package ui_test

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	frameworkconfig "github.com/goravel/framework/config"
	"github.com/goravel/framework/contracts/binding"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
	"github.com/gorazana/core/testing/fakes"
	"github.com/gorazana/core/ui"
)

func TestHelpArticleDeclarationsValidateBothLocalesBeforeFinalize(t *testing.T) {
	for _, tc := range []struct {
		name                                   string
		english, french                        string
		noBody, omitEnglish, omitFrench, valid bool
	}{
		{name: "no article", noBody: true, valid: true},
		{name: "both languages", english: "# English", french: "# Français", valid: true},
		{name: "exact byte bound", english: strings.Repeat("x", 65536), french: strings.Repeat("é", 32768), valid: true},
		{name: "missing both", omitEnglish: true, omitFrench: true},
		{name: "missing English", omitEnglish: true, french: "Français"},
		{name: "missing French", english: "English", omitFrench: true},
		{name: "empty English", french: "Français"},
		{name: "empty French", english: "English"},
		{name: "oversized English", english: strings.Repeat("x", 65537), french: "Français"},
		{name: "oversized French", english: "English", french: strings.Repeat("é", 32768) + "x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var body fs.FS
			files := fstest.MapFS{}
			if !tc.noBody {
				if !tc.omitEnglish {
					files["en.md"] = &fstest.MapFile{Data: []byte(tc.english)}
				}
				if !tc.omitFrench {
					files["fr.md"] = &fstest.MapFile{Data: []byte(tc.french)}
				}
				body = files
			}
			before := make(map[string]string, len(files))
			for name, file := range files {
				before[name] = string(file.Data)
			}
			registry := helpDeclaration(t, body)
			registeredErr := registry.Err()
			finalErr := registry.Finalize()
			if tc.valid {
				if registeredErr != nil || finalErr != nil || len(ui.Help.All(registry)) != 1 {
					t.Fatalf("valid content refused: registration=%v final=%v", registeredErr, finalErr)
				}
			} else {
				if !errs.Is(registeredErr, "core.help.invalid_body") || !errs.Is(finalErr, "core.help.invalid_body") || len(ui.Help.All(registry)) != 0 {
					t.Fatalf("invalid multilingual declaration reached boot: registration=%v final=%v", registeredErr, finalErr)
				}
			}
			after := make(map[string]string, len(files))
			for name, file := range files {
				after[name] = string(file.Data)
			}
			if !reflect.DeepEqual(before, after) {
				t.Fatal("article validation mutated its filesystem contents")
			}
		})
	}
}

func TestHelpArticleDeclarationPreservesTheCompleteReadFailure(t *testing.T) {
	for _, typed := range []bool{false, true} {
		t.Run(fmt.Sprint(typed), func(t *testing.T) {
			var cause error = errors.New("private source read failure")
			if typed {
				cause = fmt.Errorf("private source wrapper: %w", errs.New(errs.Unavailable, "files.source.unavailable", ""))
			}
			registry := helpDeclaration(t, failedHelpFS{err: cause})
			if err := registry.Finalize(); !errs.Is(err, "core.help.invalid_body") || !errors.Is(err, cause) || strings.Contains(err.Error(), "private source") {
				t.Fatalf("article validation lost or exposed the original source failure: %v", err)
			}
		})
	}
}

func helpDeclaration(t *testing.T, body fs.FS) *module.Registry {
	t.Helper()
	app := fakes.App(t)
	cfg := frameworkconfig.NewApplication(filepath.Join(t.TempDir(), "missing.env"))
	cfg.Add("core", map[string]any{"capabilities": map[string]string{}})
	app.Instance(binding.Config, cfg)
	core := module.New([]byte(fmt.Sprintf("{\"schema\":2,\"key\":\"core\",\"package\":%q,\"version\":%q,\"core\":%q,\"title\":\"Core\",\"summary\":\"Help validation\"}", manifest.CorePackage, module.CoreVersion, "^"+module.CoreVersion)))
	files := module.New([]byte(fmt.Sprintf("{\"schema\":2,\"key\":\"files\",\"package\":\"example.test/files\",\"version\":\"1.0.0\",\"core\":%q,\"title\":\"Files\",\"summary\":\"Help validation\"}", "^"+module.CoreVersion)))
	registry := module.NewRegistry(core, files)
	module.Bind(app, registry)
	registry.Providers(cfg)
	ui.Help.Add(module.For(app, "files"), ui.HelpItem{Key: "files.intro", Title: "Title", Body: body})
	return registry
}

type failedHelpFS struct{ err error }

func (f failedHelpFS) Open(string) (fs.File, error) { return nil, f.err }
