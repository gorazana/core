package console

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	frameworkconsole "github.com/goravel/framework/console"
	contractsconsole "github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/urfave/cli/v3"
)

func TestModuleCatalogueAdaptersAdvertiseReadOnlyCommandsAndNativeHelp(t *testing.T) {
	commands := ModuleCatalogueCommands()
	keys := []string{}
	for _, adapter := range commands {
		keys = append(keys, adapter.Signature())
		var out bytes.Buffer
		if err := runCatalogueAdapter(t.Context(), adapter, &out, "--help"); err != nil {
			t.Fatal(err)
		}
		for _, required := range []string{adapter.Signature(), "--root", "--json", "--no-interaction"} {
			if !strings.Contains(out.String(), required) {
				t.Errorf("%s help omits %q: %s", adapter.Signature(), required, out.String())
			}
		}
		if adapter.Description() == "" || adapter.Extend().Category != "starter" {
			t.Fatalf("catalogue command is not discoverable: %#v", adapter)
		}
	}
	slices.Sort(keys)
	if !slices.Equal(keys, []string{"module:check", "module:doctor", "module:list", "module:show"}) {
		t.Fatalf("advertised commands = %v", keys)
	}
}

func TestModuleCatalogueAdaptersForwardContextWriterFlagsAndPositionals(t *testing.T) {
	type contextKey struct{}
	ctx := context.WithValue(t.Context(), contextKey{}, "preserved")
	for _, fixture := range []struct {
		name       string
		args       []string
		flags      map[string]string
		positional []string
	}{
		{"module:list", []string{"--root", "/synthetic product", "--installed", "--available", "--group", "records", "--profile", "education", "--json", "--no-interaction"},
			map[string]string{"root": "/synthetic product", "installed": "true", "available": "true", "group": "records", "profile": "education", "json": "true", "no-interaction": "true"}, nil},
		{"module:show", []string{"alpha", "--json"}, map[string]string{"json": "true"}, []string{"alpha"}},
		{"module:check", []string{"--all", "--stage=1"}, map[string]string{"all": "true", "stage": "1"}, nil},
		{"module:check", []string{"alpha", "--group", "records"}, map[string]string{"group": "records", "stage": "2"}, []string{"alpha"}},
		{"module:doctor", []string{"--json"}, map[string]string{"json": "true"}, nil},
	} {
		t.Run(fixture.name+strings.Join(fixture.args, "_"), func(t *testing.T) {
			var out bytes.Buffer
			calls := 0
			adapter := &moduleCatalogueCommand{signature: fixture.name, run: func(gotContext context.Context, root string, args []string, writer io.Writer) error {
				calls++
				if gotContext.Value(contextKey{}) != "preserved" || writer != &out || root == "" || len(args) == 0 || args[0] != fixture.name {
					t.Fatalf("delegation lost context, root, writer or command: %q / %v", root, args)
				}
				flags, positional := map[string]string{}, []string{}
				for _, argument := range args[1:] {
					if !strings.HasPrefix(argument, "--") {
						positional = append(positional, argument)
						continue
					}
					name, value, found := strings.Cut(strings.TrimPrefix(argument, "--"), "=")
					if !found {
						value = "true"
					}
					if _, duplicate := flags[name]; duplicate {
						t.Fatalf("option %q forwarded twice", name)
					}
					flags[name] = value
				}
				if !reflect.DeepEqual(flags, fixture.flags) || !slices.Equal(positional, fixture.positional) {
					t.Fatalf("forwarded flags=%v, positionals=%v; want %v / %v", flags, positional, fixture.flags, fixture.positional)
				}
				_, err := io.WriteString(writer, `{"delegated":true}`)
				return err
			}}
			if err := runCatalogueAdapter(ctx, adapter, &out, fixture.args...); err != nil {
				t.Fatal(err)
			}
			if calls != 1 || !json.Valid(out.Bytes()) || bytes.ContainsRune(out.Bytes(), '\x1b') {
				t.Fatalf("adapter did not emit one plain delegated result: calls=%d, %q", calls, out.String())
			}
		})
	}
}

func TestModuleCatalogueAdaptersUseTheRealPureRunnerAndPreserveErrors(t *testing.T) {
	root := catalogueAdapterFixture(t)
	for _, signature := range []string{"module:list", "module:doctor"} {
		adapter := &moduleCatalogueCommand{signature: signature}
		var out bytes.Buffer
		if err := runCatalogueAdapter(t.Context(), adapter, &out, "--root", root, "--json"); err != nil || !json.Valid(out.Bytes()) || bytes.ContainsRune(out.Bytes(), '\x1b') {
			t.Fatalf("real %s runner did not return plain JSON: %v; %q", signature, err, out.String())
		}
		failure := errors.New("synthetic catalogue writer failure")
		if err := runCatalogueAdapter(t.Context(), adapter, failedDescriptionWriter{failure}, "--root", root, "--json"); !errors.Is(err, failure) {
			t.Fatalf("%s lost writer failure: %v", signature, err)
		}
	}
	failure := errors.New("synthetic delegated error")
	adapter := &moduleCatalogueCommand{signature: "module:check", run: func(context.Context, string, []string, io.Writer) error { return failure }}
	if err := runCatalogueAdapter(t.Context(), adapter, io.Discard, "--stage=1"); !errors.Is(err, failure) {
		t.Fatalf("delegated command error changed: %v", err)
	}
	for _, arguments := range [][]string{{"--apply"}, {"--database-stage"}} {
		if err := runCatalogueAdapter(t.Context(), &moduleCatalogueCommand{signature: "module:doctor"}, io.Discard, arguments...); err == nil {
			t.Errorf("Artisan adapter admitted internal or mutating flag %v", arguments)
		}
	}
}

// Use the installed CliContext and the same three native flag kinds as the
// framework adapter, while keeping its writer and context local to this test.
func runCatalogueAdapter(ctx context.Context, adapter contractsconsole.Command, writer io.Writer, args ...string) error {
	extend := adapter.Extend()
	cliCommand := &cli.Command{Name: adapter.Signature(), Usage: adapter.Description(), ArgsUsage: extend.ArgsUsage, Writer: writer, ErrWriter: writer}
	for _, flag := range extend.Flags {
		switch flag := flag.(type) {
		case *command.BoolFlag:
			cliCommand.Flags = append(cliCommand.Flags, &cli.BoolFlag{Name: flag.Name, Usage: flag.Usage, Value: flag.Value})
		case *command.StringFlag:
			cliCommand.Flags = append(cliCommand.Flags, &cli.StringFlag{Name: flag.Name, Usage: flag.Usage, Value: flag.Value})
		case *command.IntFlag:
			cliCommand.Flags = append(cliCommand.Flags, &cli.IntFlag{Name: flag.Name, Usage: flag.Usage, Value: flag.Value})
		}
	}
	cliCommand.Action = func(ctx context.Context, instance *cli.Command) error {
		return adapter.Handle(frameworkconsole.NewCliContext(ctx, instance, extend.Arguments))
	}
	artisan := &cli.Command{Name: "artisan", Writer: writer, ErrWriter: writer, Commands: []*cli.Command{cliCommand}}
	return artisan.Run(ctx, append([]string{"artisan", adapter.Signature()}, args...))
}

func catalogueAdapterFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	core := t.TempDir()
	if err := os.MkdirAll(filepath.Join(core, "providers"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(core, "go.mod"), []byte("module github.com/gorazana/core\ngo 1.26.11\n"), 0644); err != nil {
		t.Fatal(err)
	}
	coreManifest := `{"schema":2,"key":"core","package":"github.com/gorazana/core","title":"Core","summary":"Selected Core fixture","version":"0.8.0","core":"^0.8.0"}`
	if err := os.WriteFile(filepath.Join(core, "providers", "module.json"), []byte(coreManifest), 0644); err != nil {
		t.Fatal(err)
	}
	lock := catalogue.Lock{Schema: 1, Source: catalogue.LockSource{URL: "https://example.test/starter.git", Ref: "fixture"}, ModulePath: "example.test/product", Modules: map[string]catalogue.LockedModule{}, Retired: map[string]catalogue.RetiredModule{}}
	raw, err := json.Marshal(lock)
	if err != nil {
		t.Fatal(err)
	}
	for relative, content := range map[string]string{
		"go.mod": fmt.Sprintf("module example.test/product\ngo 1.26.11\nrequire github.com/gorazana/core v0.8.0\nreplace github.com/gorazana/core => %q\n", core), "modules.lock.json": string(raw),
		"package.json":         `{}`,
		"bootstrap/modules.go": "package bootstrap\nimport \"github.com/gorazana/core/module\"\nfunc Modules() []module.Module { return []module.Module{} }\n",
	} {
		file := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}
