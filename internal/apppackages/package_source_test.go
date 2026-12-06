package apppackages

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

// These fixtures are unchanged published companion descriptors. Their package
// release versions deliberately differ from the selected Go module version.
func TestReadPackageAcceptsPublishedSchema2Manifests(t *testing.T) {
	for _, test := range []struct{ file, path, key, name, hash string }{
		{"defender", "github.com/gorazana/defender", "access", "defender", "9c20fd65858abf3db7dc049cd634aea7fa4a195582322922940c2f0932bf3263"},
		{"tenancy", "github.com/gorazana/tenancy", "tenancy", "tenancymodule", "6ebc695d6c04c6dc541824b8a33d673ff0f895399f320923d7819bef0f886799"},
		{"native", "github.com/gorazana/native", "native", "native", "4a6622ebde0f360c45060a5e25b88d1aa1de71efc3a16503bceb0439f4664170"},
	} {
		t.Run(test.file, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("testdata/manifests", test.file+".json"))
			if err != nil {
				t.Fatal(err)
			}
			if got := fmt.Sprintf("%x", sha256.Sum256(raw)); got != test.hash {
				t.Fatalf("published fixture bytes changed: %s", got)
			}
			dir := manifestPackageDirectory(t, raw, test.path, test.name)
			before, err := hashTree(dir)
			if err != nil {
				t.Fatal(err)
			}
			pkg, err := readPackage(goModule{Path: test.path, Version: "v9.8.7", Dir: dir})
			if err != nil {
				t.Fatal(err)
			}
			if pkg.Manifest.Key != test.key || pkg.Name != test.name || pkg.ModulePath != test.path || pkg.Version != "v9.8.7" || pkg.Dir != dir {
				t.Fatalf("selected package identity changed: %#v", pkg)
			}
			expected, err := manifest.Decode(bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(pkg.Manifest, expected) {
				t.Fatal("source reader changed schema-2 declarations or package identity")
			}
			after, err := hashTree(dir)
			if err != nil || !reflect.DeepEqual(before, after) {
				t.Fatalf("source reader changed package bytes: %v", err)
			}
		})
	}
}

func TestReadPackageSchema2KeepsStrictValidation(t *testing.T) {
	const path = "example.com/acme/orders"
	const raw = `{"schema":2,"key":"orders","package":"example.com/acme/orders","version":"0.5.0","core":"^0.8.0","title":"Orders","summary":"Orders module","provides":[{"capability":"orders.repository","version":"3.7"}]}`
	prefix := func(fields string) string { return "{" + fields + "," + raw[1:] }
	for name, invalid := range map[string]string{
		"schema1 is historical":        strings.Replace(raw, `"schema":2`, `"schema":1`, 1),
		"unsupported schema":           strings.Replace(raw, `"schema":2`, `"schema":3`, 1),
		"missing identity":             strings.Replace(raw, `"package":"`+path+`",`, "", 1),
		"different identity":           strings.Replace(raw, path, "example.com/acme/other", 1),
		"empty identity":               strings.Replace(raw, `"`+path+`"`, `""`, 1),
		"null identity":                strings.Replace(raw, `"`+path+`"`, `null`, 1),
		"nonstring identity":           strings.Replace(raw, `"`+path+`"`, `42`, 1),
		"duplicate identity":           prefix(`"package":"` + path + `"`),
		"escaped duplicate identity":   prefix(`"pack\u0061ge":"` + path + `"`),
		"unknown field":                prefix(`"future":true`),
		"wrong identity field case":    strings.Replace(raw, `"package"`, `"Package"`, 1),
		"duplicate manifest field":     prefix(`"key":"orders"`),
		"wrong schema field case":      strings.Replace(raw, `"schema"`, `"Schema"`, 1),
		"unknown nested field":         strings.Replace(raw, `"capability":"orders.repository"`, `"future":true,"capability":"orders.repository"`, 1),
		"duplicate nested field":       strings.Replace(raw, `"version":"3.7"`, `"version":"3.7","version":"3.7"`, 1),
		"escaped duplicate nested key": strings.Replace(raw, `"version":"3.7"`, `"version":"3.7","vers\u0069on":"3.7"`, 1),
		"wrong nested field case":      strings.Replace(raw, `"capability"`, `"Capability"`, 1),
		"null declaration":             strings.Replace(raw, `[{"capability":"orders.repository","version":"3.7"}]`, `null`, 1),
		"trailing comma":               raw[:len(raw)-1] + ",}",
		"trailing document":            raw + " {}",
		"array instead of object":      "[" + raw + "]",
	} {
		t.Run(name, func(t *testing.T) {
			dir := manifestPackageDirectory(t, []byte(invalid), path, "orders")
			before, err := hashTree(dir)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := readPackage(goModule{Path: path, Version: "v0.1.0", Dir: dir}); err == nil {
				t.Fatal("accepted invalid or mismatched schema-2 package manifest")
			}
			after, err := hashTree(dir)
			if err != nil || !reflect.DeepEqual(before, after) {
				t.Fatalf("failed read changed source: %v", err)
			}
		})
	}
	for _, test := range []struct{ name, goPath, goName, want string }{
		{"go.mod identity remains authoritative", "example.com/acme/other", "orders", "go.mod"},
		{"executable is not a package", path, "main", "executable"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := manifestPackageDirectory(t, []byte(raw), test.goPath, test.goName)
			if _, err := readPackage(goModule{Path: path, Version: "v0.1.0", Dir: dir}); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("invalid source identity accepted: %v", err)
			}
		})
	}
	t.Run("complete historical descriptor requires upgrader", func(t *testing.T) {
		raw, err := os.ReadFile("testdata/manifests/fakeauth.json")
		if err != nil {
			t.Fatal(err)
		}
		dir := manifestPackageDirectory(t, raw, "example.com/acme/fakeauth", "fakeauth")
		if _, err := readPackage(goModule{Path: "example.com/acme/fakeauth", Dir: dir}); err == nil {
			t.Fatal("live source reader accepted a historical schema-1 descriptor")
		}
	})
}

func TestSchema2SourcePublicationPreservesManifestBytesHashesAndRollback(t *testing.T) {
	raw, err := os.ReadFile("testdata/manifests/native.json")
	if err != nil {
		t.Fatal(err)
	}
	const path = "github.com/gorazana/native"
	source := manifestPackageDirectory(t, raw, path, "native")
	if err := os.Chmod(filepath.Join(source, "module.json"), 0444); err != nil {
		t.Fatal(err)
	}
	before, err := hashTree(source)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	tx, err := newTransaction(root)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Close()
	const relative = "modules/platform/native"
	if err := tx.Watch(relative); err != nil {
		t.Fatal(err)
	}
	published := filepath.Join(root, filepath.FromSlash(relative))
	if err := copyTree(source, published); err != nil {
		t.Fatal(err)
	}
	sourceFiles, err := hashTree(published)
	if err != nil || !reflect.DeepEqual(sourceFiles, before) {
		t.Fatalf("copied source ownership hashes changed: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(published, "module.json")); err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("publication changed package identity or formatting: %v", err)
	}
	if _, err := readPackage(goModule{Path: path, Version: "v9.8.7", Dir: published}); err != nil {
		t.Fatalf("unchanged publication is not readable as schema 2: %v", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(published); !os.IsNotExist(err) {
		t.Fatalf("rollback retained publication: %v", err)
	}
	after, err := hashTree(source)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("publication or rollback changed source: %v", err)
	}
}

func TestReadPackagePreservesScalarDefaultsAndLegalEscapedKeys(t *testing.T) {
	const path = "example.com/acme/orders"
	raw := []byte(`{"schema":2,"key":"orders","pack\u0061ge":"example.com/acme/orders","version":"0.5.0","core":"^0.8.0","title":"Orders","summary":"Orders module","env":[{"name":"ABSENT"},{"name":"NULL","default":null},{"name":"FALSE","default":false},{"name":"ZERO","default":0},{"name":"EMPTY","default":""},{"name":"LARGE","default":9007199254740993},{"name":"DECIMAL","default":1.2300}]}` + "\n")
	dir := manifestPackageDirectory(t, raw, path, "orders")
	pkg, err := readPackage(goModule{Path: path, Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(pkg.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	var roundTrip struct {
		Package string
		Env     []struct {
			Name    string
			Default json.RawMessage
		}
	}
	if err := json.Unmarshal(encoded, &roundTrip); err != nil {
		t.Fatal(err)
	}
	if roundTrip.Package != path || len(roundTrip.Env) != 7 {
		t.Fatalf("schema-2 identity or environment declarations lost: %s", encoded)
	}
	for index, want := range []string{"", "null", "false", "0", `""`, "9007199254740993", "1.2300"} {
		if got := string(roundTrip.Env[index].Default); got != want {
			t.Fatalf("%s default = %s, want %s", roundTrip.Env[index].Name, got, want)
		}
	}
	if got, err := os.ReadFile(filepath.Join(dir, "module.json")); err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("legal key escaping or scalar bytes changed: %v", err)
	}
}

func TestReadPackageKeepsSelectedAndEffectiveSourceIdentitiesSeparate(t *testing.T) {
	const selectedPath = "example.com/acme/orders"
	const raw = `{"schema":2,"key":"orders","package":"example.com/acme/orders","version":"0.5.0","core":"^0.8.0","title":"Orders","summary":"Orders module"}`
	for _, version := range []string{"", "v4.3.2"} {
		t.Run("replacement="+version, func(t *testing.T) {
			dir := manifestPackageDirectory(t, []byte(raw), selectedPath, "orders")
			selected := goModule{Path: selectedPath, Version: "v1.2.3", Dir: filepath.Join(t.TempDir(), "unused"), Replace: &goModule{Path: "example.net/fork/orders", Version: version, Dir: dir}}
			pkg, err := readPackage(selected)
			if err != nil {
				t.Fatal(err)
			}
			if pkg.ModulePath != selectedPath || pkg.Version != "v1.2.3" || pkg.Dir != dir || pkg.Manifest.Version != "0.5.0" {
				t.Fatalf("source, selected version, or descriptor version collapsed: %#v", pkg)
			}
			wantSource := dir
			if version != "" {
				wantSource = "example.net/fork/orders@" + version
			}
			if selected.sourceIdentity() != wantSource {
				t.Fatalf("wrong effective source identity: %s", selected.sourceIdentity())
			}
			if err := os.WriteFile(filepath.Join(dir, "module.json"), []byte(strings.Replace(raw, selectedPath, selected.Replace.Path, 1)), 0644); err != nil {
				t.Fatal(err)
			}
			if _, err := readPackage(selected); err == nil {
				t.Fatal("accepted replacement identity in place of selected package identity")
			}
			if err := os.WriteFile(filepath.Join(dir, "module.json"), []byte(raw), 0644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module "+selected.Replace.Path+"\n\ngo 1.26.11\n"), 0644); err != nil {
				t.Fatal(err)
			}
			if _, err := readPackage(selected); err == nil || !strings.Contains(err.Error(), "go.mod") {
				t.Fatalf("accepted redirected go.mod identity: %v", err)
			}
		})
	}
}

func TestReadPackageRejectsLinkedMetadataAndPreservesSourceBytes(t *testing.T) {
	const path = "example.com/acme/orders"
	raw := []byte(`{"schema":2,"key":"orders","package":"example.com/acme/orders","version":"0.5.0","core":"^0.8.0","title":"Orders","summary":"Orders module"}` + "\n")
	for _, leaf := range []string{"module.json", "go.mod", "module.go"} {
		t.Run(leaf, func(t *testing.T) {
			dir := manifestPackageDirectory(t, raw, path, "orders")
			name := filepath.Join(dir, leaf)
			original, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			outside := filepath.Join(t.TempDir(), leaf)
			if err := os.WriteFile(outside, original, 0644); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(name); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, name); err != nil {
				t.Skip(err)
			}
			if _, err := readPackage(goModule{Path: path, Dir: dir}); err == nil {
				t.Fatal("followed a metadata symlink")
			}
			if after, err := os.ReadFile(outside); err != nil || !bytes.Equal(after, original) {
				t.Fatalf("linked source changed: %v", err)
			}
		})
	}
	t.Run("checkout root resolves once", func(t *testing.T) {
		dir := manifestPackageDirectory(t, raw, path, "orders")
		linked := filepath.Join(t.TempDir(), "checkout")
		if err := os.Symlink(dir, linked); err != nil {
			t.Skip(err)
		}
		pkg, err := readPackage(goModule{Path: path, Dir: linked})
		if err != nil || pkg.Dir != dir {
			t.Fatalf("effective checkout root not resolved: %s, %v", pkg.Dir, err)
		}
	})
}

func manifestPackageDirectory(t *testing.T, raw []byte, path, name string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for file, content := range map[string][]byte{
		"go.mod":      []byte("module " + path + "\n\ngo 1.26.11\n"),
		"module.go":   []byte("package " + name + "\n"),
		"module.json": raw,
	} {
		if err := os.WriteFile(filepath.Join(dir, file), content, 0644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}
