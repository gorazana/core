package packageownership_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorazana/core/internal/packageownership"
)

func TestReadRejectsAmbiguousJSON(t *testing.T) {
	valid := string(encodeState(t, validState()))
	replace := func(old, next string) string { return strings.Replace(valid, old, next, 1) }
	tests := map[string]string{
		"root duplicate":           replace(`"schema": 1,`, `"schema": 1,"schema": 1,`),
		"root escaped duplicate":   replace(`"schema": 1,`, `"schema": 1,"sch\u0065ma": 1,`),
		"root wrong case":          replace(`"schema":`, `"Schema":`),
		"root case alias":          replace(`"schema": 1,`, `"schema": 1,"SCHEMA": 1,`),
		"unknown root field":       replace(`"schema": 1,`, `"schema": 1,"extra": {},`),
		"record duplicate":         replace(`"version": "v1.2.3",`, `"version": "v1.2.3","version": "v1.2.3",`),
		"record wrong case":        replace(`"modulePath":`, `"ModulePath":`),
		"record case alias":        replace(`"name": "Alpha",`, `"name": "Alpha","NAME": "Alpha",`),
		"record escaped duplicate": replace(`"name": "Alpha",`, `"name": "Alpha","\u006eame": "Alpha",`),
		"unknown record field":     replace(`"name": "Alpha",`, `"name": "Alpha","extra": "value",`),
		"files duplicate":          replace(`"files": {`, `"files": {"module.json": "`+sourceHash+`",`),
		"files escaped duplicate":  replace(`"files": {`, `"files": {"module\u002ejson": "`+sourceHash+`",`),
		"sourceFiles duplicate":    replace(`"sourceFiles": {`, `"sourceFiles": {"module.json": "`+publishedHash+`",`),
		"targetFiles duplicate":    replace(`"targetFiles": {`, `"targetFiles": {"cmd/native/main.go": "`+publishedHash+`",`),
		"second document":          valid + valid,
		"trailing garbage":         valid + "not JSON",
		"nonobject packages":       `{"schema":1,"packages":[]}`,
	}
	for _, field := range []string{"modulePath", "version", "name", "group", "files", "sourceFiles", "targetFiles"} {
		tests["field case/"+field] = replace(`"`+field+`":`, `"`+strings.ToUpper(field)+`":`)
	}
	// Duplicate package identities must be rejected before a map overwrite can
	// discard a different source/file baseline.
	recordStart := strings.Index(valid, `"alpha":`) + len(`"alpha":`)
	recordEnd := strings.LastIndex(valid, "\n  }")
	record := strings.TrimSpace(valid[recordStart:recordEnd])
	tests["package duplicate"] = `{"schema":1,"packages":{"alpha":` + record + `,"alpha":` + record + `}}`
	tests["package escaped duplicate"] = `{"schema":1,"packages":{"alpha":` + record + `,"alph\u0061":` + record + `}}`
	for name, raw := range tests {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeMetadata(t, root, []byte(raw))
			if _, err := packageownership.Read(root); err == nil {
				t.Fatal("ambiguous ownership JSON accepted")
			}
		})
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
}

func TestReadRejectsMetadataSymlinks(t *testing.T) {
	for _, where := range []string{"root", "metadata directory", "metadata file", "dangling directory", "dangling file", "in-root file"} {
		t.Run(where, func(t *testing.T) {
			root := t.TempDir()
			outside := t.TempDir()
			writeMetadata(t, outside, encodeState(t, validState()))
			switch where {
			case "root":
				root = filepath.Join(root, "app")
				symlink(t, outside, root)
			case "metadata directory":
				symlink(t, filepath.Join(outside, ".gorazana"), filepath.Join(root, ".gorazana"))
			case "dangling directory":
				symlink(t, filepath.Join(outside, "absent"), filepath.Join(root, ".gorazana"))
			case "metadata file", "dangling file", "in-root file":
				if err := os.Mkdir(filepath.Join(root, ".gorazana"), 0755); err != nil {
					t.Fatal(err)
				}
				target := filepath.Join(outside, packageownership.Path)
				if where == "dangling file" {
					target = filepath.Join(outside, "absent")
				}
				if where == "in-root file" {
					if err := os.WriteFile(filepath.Join(root, ".gorazana", "other.json"), encodeState(t, validState()), 0644); err != nil {
						t.Fatal(err)
					}
					target = "other.json"
				}
				symlink(t, target, filepath.Join(root, packageownership.Path))
			}
			if _, err := packageownership.Read(root); err == nil {
				t.Fatal("linked ownership metadata accepted")
			}
		})
	}
}

func TestReadRejectsNonregularMetadata(t *testing.T) {
	for _, where := range []string{"root file", "metadata directory file", "metadata file directory"} {
		t.Run(where, func(t *testing.T) {
			root := t.TempDir()
			switch where {
			case "root file":
				root = filepath.Join(root, "app")
				if err := os.WriteFile(root, []byte("file"), 0644); err != nil {
					t.Fatal(err)
				}
			case "metadata directory file":
				if err := os.WriteFile(filepath.Join(root, ".gorazana"), []byte("file"), 0644); err != nil {
					t.Fatal(err)
				}
			case "metadata file directory":
				if err := os.MkdirAll(filepath.Join(root, packageownership.Path), 0755); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := packageownership.Read(root); err == nil {
				t.Fatal("nonregular ownership path accepted")
			}
		})
	}
}
