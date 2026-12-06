package archtest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func packageTypedRulesFixture(t *testing.T, files map[string]string) *audit {
	t.Helper()
	loaderOfflineEnvironment(t)
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	mod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	sum, err := os.ReadFile(filepath.Join(root, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	files["go.mod"] = strings.Replace(string(mod), "module github.com/gorazana/core", "module example.com/sample", 1) + "\nrequire github.com/gorazana/core v0.0.0\nreplace github.com/gorazana/core => " + filepath.ToSlash(root) + "\n"
	files["go.sum"] = string(sum)
	if _, exists := files["module.json"]; !exists {
		files["module.json"] = packageSchema2("")
	}
	dir := writeLoaderModule(t, t.TempDir(), files)
	a, err := loadAudit(Options{Dir: dir, Key: "sample"}, false)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestPackageConfigWritesRequireConfigureParameter(t *testing.T) {
	cases := []struct {
		name, source string
		invalid      bool
	}{
		{"direct parameter", `func(P)Configure(cfg c.Config)error{cfg.Add("sample",1);return nil}`, false},
		{"pointer receiver", `func(*P)Configure(cfg c.Config)error{cfg.Add("sample",1);return nil}`, false},
		{"renamed parameter", `func(P)Configure(settings c.Config)error{settings.Add("sample",1);return nil}`, false},
		{"parenthesized parameter", `func(P)Configure(cfg c.Config)error{(cfg).Add("sample",1);return nil}`, false},
		{"method expression", `func(P)Configure(cfg c.Config)error{c.Config.Add(cfg,"sample",1);return nil}`, false},
		{"contract alias", `type Alias=c.Config;func(P)Configure(cfg Alias)error{cfg.Add("sample",1);return nil}`, false},
		{"read elsewhere", `func(P)Boot(cfg c.Config){_ = cfg.Get("sample")}`, false},
		{"unrelated Add", `type Other struct{};func(Other)Add(string,any){};func(P)Boot(){Other{}.Add("sample",1)}`, false},
		{"lookalike Config", `type Config interface{Add(string,any)};func(P)Boot(cfg Config){cfg.Add("sample",1)}`, false},
		{"register", `func(P)Register(cfg c.Config){cfg.Add("sample",1)}`, true},
		{"boot", `func(P)Boot(cfg c.Config){cfg.Add("sample",1)}`, true},
		{"package function", `func Configure(cfg c.Config)error{cfg.Add("sample",1);return nil}`, true},
		{"wrong result", `func(P)Configure(cfg c.Config){cfg.Add("sample",1)}`, true},
		{"extra parameter", `func(P)Configure(cfg c.Config,other c.Config)error{cfg.Add("sample",1);return nil}`, true},
		{"extra result", `func(P)Configure(cfg c.Config)(error,bool){cfg.Add("sample",1);return nil,false}`, true},
		{"variadic parameter", `func(P)Configure(cfg ...c.Config)error{cfg[0].Add("sample",1);return nil}`, true},
		{"wrong parameter type", `type Related c.Config;func(P)Configure(cfg Related)error{cfg.Add("sample",1);return nil}`, true},
		{"global configuration", `var global c.Config;func(P)Configure(cfg c.Config)error{global.Add("sample",1);return nil}`, true},
		{"local alias", `func(P)Configure(cfg c.Config)error{other:=cfg;other.Add("sample",1);return nil}`, true},
		{"shadowed parameter", `var other c.Config;func(P)Configure(cfg c.Config)error{if cfg:=other;cfg!=nil{cfg.Add("sample",1)};return nil}`, true},
		{"reassigned parameter", `var other c.Config;func(P)Configure(cfg c.Config)error{cfg=other;cfg.Add("sample",1);return nil}`, true},
		{"parameter address escaped", `func(P)Configure(cfg c.Config)error{_= &cfg;cfg.Add("sample",1);return nil}`, true},
		{"field receiver", `type Holder struct{Config c.Config};var holder Holder;func(P)Configure(cfg c.Config)error{holder.Config.Add("sample",1);return nil}`, true},
		{"promoted receiver", `type Holder struct{c.Config};var holder Holder;func(P)Configure(cfg c.Config)error{holder.Add("sample",1);return nil}`, true},
		{"nested function", `func(P)Configure(cfg c.Config)error{func(){cfg.Add("sample",1)}();return nil}`, true},
		{"method value escape", `func(P)Configure(cfg c.Config)error{write:=cfg.Add;write("sample",1);return nil}`, true},
		{"method expression alias", `func(P)Configure(cfg c.Config)error{write:=c.Config.Add;write(cfg,"sample",1);return nil}`, true},
		{"expression on other value", `var other c.Config;func(P)Configure(cfg c.Config)error{c.Config.Add(other,"sample",1);return nil}`, true},
	}
	files := map[string]string{}
	want := map[string]bool{}
	for i, tc := range cases {
		filename := fmt.Sprintf("case%d/config.go", i)
		files[filename] = "package sample\nimport c \"github.com/goravel/framework/contracts/config\"\nvar _ c.Config\ntype P struct{}\n" + tc.source
		want[filename] = tc.invalid
	}
	files["fixture_test.go"] = `package sample
import c "github.com/goravel/framework/contracts/config"
func testSetup(cfg c.Config){cfg.Add("sample",1)}
`
	a := packageTypedRulesFixture(t, files)
	a.checkPackage()
	got := map[string]int{}
	for _, finding := range a.findings {
		if finding.Rule == "P-10" {
			if !want[finding.Path] {
				t.Errorf("unexpected P-10: %+v", finding)
			}
			if finding.Line == 0 || finding.Symbol == "" {
				t.Errorf("configuration write finding has no location: %+v", finding)
			}
			got[finding.Path]++
		}
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			count := got[fmt.Sprintf("case%d/config.go", i)]
			if tc.invalid && count != 1 || !tc.invalid && count != 0 {
				t.Fatalf("P-10 findings = %d; invalid = %v", count, tc.invalid)
			}
		})
	}
	if !validRule("P-10") {
		t.Error("P-10 is missing from the rule inventory")
	}
}
