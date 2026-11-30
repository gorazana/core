package installer

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Compare every exported signature, including variadic and generic parameters,
// then compile the file exactly as it is published into a generated application.
func TestApplicationFacadesMatchCore(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	signatures := func(paths []string) map[string]string {
		result := map[string]string{}
		for _, path := range paths {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			pos := token.NewFileSet()
			f, err := parser.ParseFile(pos, path, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range f.Decls {
				fn, ok := d.(*ast.FuncDecl)
				if !ok || fn.Recv != nil || !fn.Name.IsExported() {
					continue
				}
				var b bytes.Buffer
				if err := format.Node(&b, pos, fn.Type); err != nil {
					t.Fatal(err)
				}
				result[fn.Name.Name] = b.String()
			}
		}
		return result
	}
	files, err := filepath.Glob(filepath.Join(root, "facades", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	stub := filepath.Join(root, "stubs", "app", "facades", "facades.go.stub")
	if got, want := signatures([]string{stub}), signatures(files); !reflect.DeepEqual(got, want) {
		t.Fatalf("application facade signatures %v; want %v", got, want)
	}
	dir := t.TempDir()
	src, err := os.ReadFile(stub)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "facades.go"), src, 0644); err != nil {
		t.Fatal(err)
	}
	mod := fmt.Sprintf("module example.org/application/app/facades\n\ngo 1.26.11\nrequire github.com/gorazana/core v0.6.0\nreplace github.com/gorazana/core => %q\n", filepath.ToSlash(root))
	if err = os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "test", "-mod=mod", ".")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile application facades: %v: %s", err, out)
	}
}
