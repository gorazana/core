package moduleops

import (
	"bytes"
	"fmt"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// copyTree copies a module folder file by file, applying rewrite to each
// file's content. It refuses symlinks and other non-regular files, skips
// node_modules, keeps file permissions and returns the copied paths
// (slash-separated, relative to the folder).
func copyTree(source, destination string, rewrite func(relative string, data []byte) ([]byte, error)) ([]string, error) {
	var copied []string
	err := filepath.WalkDir(source, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(source, file)
		if err != nil {
			return err
		}
		target := filepath.Join(destination, relative)
		switch {
		case entry.Type()&fs.ModeSymlink != 0:
			return fmt.Errorf("refusing symlink %s", filepath.ToSlash(relative))
		case entry.IsDir():
			if entry.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return os.MkdirAll(target, 0o755)
		case !entry.Type().IsRegular():
			return fmt.Errorf("refusing non-regular file %s", filepath.ToSlash(relative))
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		if rewrite != nil {
			if data, err = rewrite(filepath.ToSlash(relative), data); err != nil {
				return err
			}
		}
		if err := os.WriteFile(target, data, info.Mode().Perm()); err != nil {
			return err
		}
		copied = append(copied, filepath.ToSlash(relative))
		return nil
	})
	return copied, err
}

// pathRewriter replaces whole path prefixes (a Go import path, a folder
// path) in a module's files: "old" is replaced where it is not part of a
// longer name (no letter, digit, "_", "-" or "." directly before it) and is
// followed by "/", a quote, whitespace, ")" or the end. Changed Go files are
// gofmt-formatted, which also re-sorts their imports.
type pathRewriter struct {
	pairs [][2]string
	// imports rewrite Go import paths by prefix, in .go files only: the
	// first matching prefix wins.
	imports [][2]string
	// raw leaves changed Go files unformatted (see renderRaw).
	raw bool
}

func newPathRewriter(pairs ...[2]string) pathRewriter {
	var r pathRewriter
	for _, pair := range pairs {
		if pair[0] != pair[1] && pair[0] != "" {
			r.pairs = append(r.pairs, pair)
		}
	}
	return r
}

func pathBoundaryBefore(c byte) bool {
	return !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.')
}

func pathBoundaryAfter(c byte) bool {
	return strings.IndexByte("/\"'`)\t\r\n ", c) >= 0
}

func replacePath(data []byte, old, replacement string) []byte {
	var out []byte
	last := 0
	for start := 0; ; {
		index := bytes.Index(data[start:], []byte(old))
		if index < 0 {
			break
		}
		at, end := start+index, start+index+len(old)
		if (at == 0 || pathBoundaryBefore(data[at-1])) && (end == len(data) || pathBoundaryAfter(data[end])) {
			out = append(append(out, data[last:at]...), replacement...)
			last = end
		}
		start = end
	}
	if out == nil {
		return data
	}
	return append(out, data[last:]...)
}

// withImports adds Go import prefix rewrites (old prefix, new prefix).
func (r pathRewriter) withImports(pairs ...[2]string) pathRewriter {
	for _, pair := range pairs {
		if pair[0] != pair[1] && pair[0] != "" {
			r.imports = append(r.imports, pair)
		}
	}
	return r
}

// rewriteImports replaces import path prefixes using the file's syntax tree,
// so only import specs change.
func (r pathRewriter) rewriteImports(relative string, data []byte) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, relative, data, parser.ImportsOnly|parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", relative, err)
	}
	out := data
	// Later specs first, so earlier offsets stay valid.
	for i := len(file.Imports) - 1; i >= 0; i-- {
		spec := file.Imports[i]
		imported, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, err
		}
		for _, pair := range r.imports {
			if imported == pair[0] || strings.HasPrefix(imported, pair[0]+"/") {
				replaced := pair[1] + strings.TrimPrefix(imported, pair[0])
				start, end := fset.Position(spec.Path.Pos()).Offset, fset.Position(spec.Path.End()).Offset
				out = append(append(append([]byte{}, out[:start]...), strconv.Quote(replaced)...), out[end:]...)
				break
			}
		}
	}
	return out, nil
}

func (r pathRewriter) rewrite(relative string, data []byte) ([]byte, error) {
	// The descriptor and its publication hash always describe the exact source.
	if relative == "module.json" || len(r.pairs)+len(r.imports) == 0 || bytes.IndexByte(data, 0) >= 0 {
		return data, nil
	}
	out := data
	if strings.HasSuffix(relative, ".go") && len(r.imports) > 0 {
		var err error
		if out, err = r.rewriteImports(relative, out); err != nil {
			return nil, err
		}
	}
	for _, pair := range r.pairs {
		out = replacePath(out, pair[0], pair[1])
	}
	if bytes.Equal(out, data) {
		return data, nil
	}
	if strings.HasSuffix(relative, ".go") && !r.raw {
		formatted, err := format.Source(out)
		if err != nil {
			return nil, fmt.Errorf("format %s after rewriting its imports: %w", relative, err)
		}
		out = formatted
	}
	return out, nil
}
