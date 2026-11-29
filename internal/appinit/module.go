package appinit

import (
	"fmt"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

// nameApplication gives the cloned skeleton its destination name before core
// reads go.mod. Only Go import specs are rewritten; comments and data stay put.
func nameApplication(root string) error {
	name := filepath.Base(root)
	if err := module.CheckImportPath(name); err != nil {
		return fmt.Errorf("application directory name %q is not a valid Go module path: %w", name, err)
	}
	filename := filepath.Join(root, "go.mod")
	raw, err := os.ReadFile(filename)
	if err != nil {
		return err
	}
	mod, err := modfile.Parse(filename, raw, nil)
	if err != nil {
		return err
	}
	if mod.Module == nil {
		return fmt.Errorf("skeleton go.mod has no module directive")
	}
	old := mod.Module.Mod.Path
	if err = mod.AddModuleStmt(name); err != nil {
		return err
	}
	renamed, err := mod.Format()
	if err != nil {
		return err
	}
	if old != name {
		err = filepath.WalkDir(root, func(filename string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				if entry.Name() == ".git" || entry.Name() == "vendor" || entry.Name() == "node_modules" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(filename, ".go") {
				return nil
			}
			if !entry.Type().IsRegular() {
				return fmt.Errorf("skeleton Go source %s must be a regular file", filename)
			}
			source, err := os.ReadFile(filename)
			if err != nil {
				return err
			}
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, filename, source, parser.ImportsOnly|parser.ParseComments)
			if err != nil {
				return err
			}
			changed := false
			for i := len(file.Imports) - 1; i >= 0; i-- {
				spec := file.Imports[i]
				imported, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					return err
				}
				if imported != old && !strings.HasPrefix(imported, old+"/") {
					continue
				}
				start, end := fset.Position(spec.Path.Pos()).Offset, fset.Position(spec.Path.End()).Offset
				replacement := strconv.Quote(name + strings.TrimPrefix(imported, old))
				source = append(append(append([]byte{}, source[:start]...), replacement...), source[end:]...)
				changed = true
			}
			if !changed {
				return nil
			}
			source, err = format.Source(source)
			if err != nil {
				return err
			}
			return os.WriteFile(filename, source, 0644)
		})
		if err != nil {
			return err
		}
	}
	return os.WriteFile(filename, renamed, 0644)
}
