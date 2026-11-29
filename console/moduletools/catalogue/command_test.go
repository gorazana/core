package catalogue

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestReadOnlyArgumentsSelectOnlyOfflineCommands(t *testing.T) {
	for _, test := range []struct {
		args []string
		want []string
	}{
		{[]string{"app", "artisan", "module:list", "--installed"}, []string{"module:list", "--installed"}},
		{[]string{"app", "artisan", "--no-ansi", "module:show", "payroll"}, []string{"module:show", "payroll"}},
		{[]string{"app", "artisan", "module:check", "--stage=1"}, []string{"module:check", "--stage=1"}},
		{[]string{"app", "artisan", "module:doctor", "--json"}, []string{"module:doctor", "--json"}},
		{[]string{"app", "artisan", "module:describe", "--json"}, nil},
		{[]string{"app", "artisan", "module:add", "payroll"}, nil},
		{[]string{"app", "artisan", "migrate", "module:check"}, nil},
		{[]string{"app", "module:check"}, nil},
		{[]string{"app"}, nil},
	} {
		if got := ReadOnlyArguments(test.args); !reflect.DeepEqual(got, test.want) {
			t.Errorf("%v: got %v, want %v", test.args, got, test.want)
		}
	}
}

func TestCatalogueCommandsReadBrokenModulesWithoutWriting(t *testing.T) {
	root, manifests := commandFixture(t)
	before := commandFiles(t, root)
	for _, args := range [][]string{
		{"module:list", "--installed", "--json"},
		{"module:show", "payroll", "--json"},
		{"module:check", "--all", "--stage=1", "--json"},
		{"module:doctor", "--json"},
	} {
		t.Run(args[0], func(t *testing.T) {
			var out bytes.Buffer
			live := func(context.Context, string) ([]Manifest, error) {
				t.Fatal("file-only command tried to boot or build the application")
				return nil, nil
			}
			if err := runCommand(t.Context(), root, args, &out, live); err != nil {
				t.Fatalf("%v: %v\n%s", args, err, out.String())
			}
			if !json.Valid(out.Bytes()) || bytes.ContainsRune(out.Bytes(), '\x1b') {
				t.Fatalf("output is not one plain JSON document: %q", out.String())
			}
			if args[0] == "module:show" {
				var got struct {
					Manifest Manifest `json:"manifest"`
				}
				if err := json.Unmarshal(out.Bytes(), &got); err != nil || !reflect.DeepEqual(got.Manifest, manifests[0]) {
					t.Fatalf("show lost manifest evidence: %#v; %v", got, err)
				}
			}
		})
	}
	if after := commandFiles(t, root); !reflect.DeepEqual(after, before) {
		t.Fatal("read-only catalogue commands changed files")
	}
}

func TestCatalogueCheckSeparatesStaticAndLiveEvidence(t *testing.T) {
	for _, mode := range []string{"matching", "changed", "unavailable"} {
		t.Run(mode, func(t *testing.T) {
			root, manifests := commandFixture(t)
			called := 0
			live := func(_ context.Context, directory string) ([]Manifest, error) {
				called++
				if directory != root {
					t.Fatalf("live check used %q", directory)
				}
				if mode == "unavailable" {
					return nil, errors.New("synthetic build failure")
				}
				if mode == "changed" {
					manifests[0].Permissions = append(manifests[0].Permissions, "payroll.runs.update")
				}
				return manifests, nil
			}
			var out bytes.Buffer
			err := runCommand(t.Context(), root, []string{"module:check", "--all", "--json"}, &out, live)
			if called != 1 || (err == nil) != (mode == "matching") {
				t.Fatalf("live=%d, error=%v, output=%s", called, err, out.String())
			}
			var got struct {
				OK     bool         `json:"ok"`
				Stage1 []Diagnostic `json:"stage1"`
				Stage2 struct {
					State string `json:"state"`
				} `json:"stage2"`
			}
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if len(got.Stage1) != 0 || got.Stage1 == nil || got.OK != (mode == "matching") {
				t.Fatalf("incorrect static/live evidence: %s", out.String())
			}
			wantState := map[string]string{"matching": "passed", "changed": "failed", "unavailable": "unavailable"}[mode]
			if got.Stage2.State != wantState {
				t.Fatalf("stage2=%q, want %q", got.Stage2.State, wantState)
			}
		})
	}
}

func TestCatalogueCandidateCannotClaimLiveVerificationWithoutActivation(t *testing.T) {
	root, installed := commandFixture(t)
	raw, err := json.Marshal(installed[0])
	if err != nil {
		t.Fatal(err)
	}
	writeInventoryFile(t, root, "catalogue/hr/benefits/module.go", "package benefits\n")
	writeInventoryFile(t, root, "catalogue/hr/benefits/module.json", strings.NewReplacer("payroll", "benefits", "PAYROLL", "BENEFITS").Replace(string(raw)))
	for _, language := range []string{"en", "fr"} {
		writeInventoryFile(t, root, "catalogue/hr/benefits/resources/lang/"+language+".json", `{"app_name":"Payroll"}`)
	}
	for _, stage := range []string{"1", "2"} {
		t.Run("stage "+stage, func(t *testing.T) {
			var out bytes.Buffer
			calls := 0
			err := runCommand(t.Context(), root, []string{"module:check", "benefits", "--stage=" + stage, "--json"}, &out, func(context.Context, string) ([]Manifest, error) {
				calls++
				return installed, nil
			})
			var got checkResult
			if decodeErr := json.Unmarshal(out.Bytes(), &got); decodeErr != nil {
				t.Fatal(decodeErr)
			}
			if len(got.Stage1) != 0 {
				t.Fatalf("candidate should pass file checks: %s", out.String())
			}
			if stage == "1" {
				if err != nil || !got.OK || calls != 0 || got.Stage2.State != "not_requested" {
					t.Fatalf("file-only candidate check: %v; %s", err, out.String())
				}
				return
			}
			if err == nil || got.OK || calls != 1 || got.Stage2.State != "partial" {
				t.Fatalf("unactivated candidate received full live success: %v; %s", err, out.String())
			}
			found := false
			for _, diagnostic := range got.Stage2.Diagnostics {
				found = found || diagnostic.Code == "live.candidate_unverified" && diagnostic.Module == "benefits" && strings.Contains(diagnostic.Message, "not activated")
			}
			if !found {
				t.Fatalf("candidate limitation is missing from diagnostics: %s", out.String())
			}
		})
	}
}

func TestCatalogueHelpWorksWithoutSourceOrBoot(t *testing.T) {
	for _, command := range []string{"module:list", "module:show", "module:check", "module:doctor"} {
		for _, flag := range []string{"--help", "-h"} {
			var out bytes.Buffer
			err := runCommand(t.Context(), filepath.Join(t.TempDir(), "missing"), []string{command, flag}, &out, func(context.Context, string) ([]Manifest, error) {
				t.Fatal("help requested a live export")
				return nil, nil
			})
			if err != nil || !strings.Contains(out.String(), "Usage: "+command) || !strings.Contains(out.String(), "json") {
				t.Errorf("%s %s: %v; %s", command, flag, err, out.String())
			}
		}
	}
	root, _ := commandFixture(t)
	var out bytes.Buffer
	if err := Run(t.Context(), root, []string{"module:list", "--no-ansi", "--json"}, &out); err != nil || !json.Valid(out.Bytes()) {
		t.Fatalf("plain-output framework option was rejected: %v; %s", err, out.String())
	}
}

func TestCatalogueListDoesNotInventAvailableModules(t *testing.T) {
	root, _ := commandFixture(t)
	var out bytes.Buffer
	if err := Run(t.Context(), root, []string{"module:list", "--available", "--json"}, &out); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Modules []json.RawMessage `json:"modules"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || got.Modules == nil || len(got.Modules) != 0 {
		t.Fatalf("missing catalogue must be an empty available set: %s (%v)", out.String(), err)
	}
}

func TestCatalogueCommandsRefuseUnknownFlagsAndSurfaceWriteFailure(t *testing.T) {
	root, _ := commandFixture(t)
	for _, args := range [][]string{
		{"module:list", "--apply"}, {"module:list", "unexpected"},
		{"module:show"}, {"module:show", "missing"},
		{"module:check", "--all", "payroll"}, {"module:check", "--stage=3"},
		{"module:doctor", "--group", "hr"}, {"module:purge", "payroll"},
		{"module:list", "--profile", "../outside"},
	} {
		if err := Run(t.Context(), root, args, io.Discard); err == nil {
			t.Errorf("accepted invalid invocation %v", args)
		}
	}
	failure := errors.New("synthetic writer failure")
	if err := Run(t.Context(), root, []string{"module:list", "--json"}, commandFailedWriter{failure}); !errors.Is(err, failure) {
		t.Fatalf("writer error not preserved: %v", err)
	}
}

type commandFailedWriter struct{ err error }

func (w commandFailedWriter) Write([]byte) (int, error) { return 0, w.err }

func commandFixture(t *testing.T) (string, []Manifest) {
	t.Helper()
	root := t.TempDir()
	manifest, err := DecodeManifest(strings.NewReader(payrollManifest))
	if err != nil {
		t.Fatal(err)
	}
	manifest.Requires = Dependencies{Modules: []string{}, Bindings: []string{}}
	manifest.Enhances = Dependencies{Modules: []string{}, Bindings: []string{}}
	manifest.RuntimeRequires = []string{}
	manifest.Icons = []string{}
	manifest.Licences = []string{}
	manifest.Launcher = []string{}
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	lock := Lock{Schema: 1, Source: LockSource{URL: "https://example.test/starter.git", Ref: "fixture"}, ModulePath: "example.test/product",
		Modules: map[string]LockedModule{"payroll": {Origin: "local", Group: "hr", Version: "1.0.0"}}, Retired: map[string]RetiredModule{}}
	lockJSON, err := json.Marshal(lock)
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"go.mod":                                                "module example.test/product\n\ngo 1.26.11\n",
		"bootstrap/modules.go":                                  "package bootstrap\nimport (\"example.test/product/core/module\"; payrollmodule \"example.test/product/modules/hr/payroll\")\nfunc Modules() []module.Module { return []module.Module{payrollmodule.Module()} }\n",
		"modules/hr/payroll/module.go":                          "package payroll\nTHIS IS INTENTIONALLY NOT VALID GO\n",
		"modules/hr/payroll/module.json":                        string(raw),
		"modules/hr/payroll/resources/lang/en.json":             `{"app_name":"Payroll"}`,
		"modules/hr/payroll/resources/lang/fr.json":             `{"app_name":"Paie"}`,
		"modules.lock.json":                                     string(lockJSON),
		"package.json":                                          `{"dependencies":{},"devDependencies":{}}`,
		"core/module/version.go":                                "package module\nconst StarterVersion = \"1.0.0\"\n",
		"core/console/moduletools/catalogue/core-bindings.json": `{"schema":1,"bindings":[]}`,
		"config/app.go":                                         "package config\nfunc defaults(){config.Env(\"APP_NAME\", \"Starter\");config.Env(\"APP_TENANT_LABEL\", \"Organisation\");config.Env(\"APP_TENANT_LABEL_PLURAL\", \"Organisations\")}\n",
	} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return root, []Manifest{manifest}
}

func commandFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files[relative] = string(raw)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}
