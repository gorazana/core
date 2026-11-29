package testbench

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

func featureImports(name string, src []byte, appModule string) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		// testdata can deliberately contain invalid Go for parser/compiler tests.
		if slices.Contains(strings.Split(filepath.ToSlash(name), "/"), "testdata") {
			return src, nil
		}
		return nil, err
	}
	positions := fset.File(file.Pos())
	for _, imp := range slices.Backward(file.Imports) {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			return nil, err
		}
		if strings.HasPrefix(path, "app/") {
			rewritten := strconv.Quote(appModule + strings.TrimPrefix(path, "app"))
			src = slices.Replace(src, positions.Offset(imp.Path.Pos()), positions.Offset(imp.Path.End()), []byte(rewritten)...)
		}
	}
	return src, nil
}

// Stage and validate every file before replacing a previous run's fixtures.
func copyFeatures(src, dst, appModule string) error {
	parent := filepath.Dir(dst)
	if err := os.MkdirAll(parent, 0755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(parent, ".features-")
	if err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			os.RemoveAll(stage)
		}
	}()
	fresh := filepath.Join(stage, "new")
	err = filepath.WalkDir(src, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, name)
		if err != nil {
			return err
		}
		target := filepath.Join(fresh, rel)
		if entry.IsDir() {
			return os.Mkdir(target, 0755)
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("%s: feature fixture must be a directory or regular file", name)
		}
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		if strings.HasSuffix(name, ".go") {
			data, err = featureImports(rel, data, appModule)
			if err != nil {
				return err
			}
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode().Perm())
	})
	if err != nil {
		return err
	}
	old := filepath.Join(stage, "old")
	err = os.Rename(dst, old)
	hadOld := err == nil
	if !hadOld && !os.IsNotExist(err) {
		return err
	}
	if err = os.Rename(fresh, dst); err != nil {
		if hadOld {
			if restore := os.Rename(old, dst); restore != nil {
				// Preserve the old copy for recovery even when the destination has changed.
				cleanup = false
				return fmt.Errorf("publish fixtures: %w; restore: %v; previous copy at %s", err, restore, old)
			}
		}
		return err
	}
	return nil
}
