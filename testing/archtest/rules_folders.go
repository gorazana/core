package archtest

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var abfLayerComment = regexp.MustCompile(`(?m)^Layer:\s*(L[0-5]|testing|tooling)\b`)

func (a *audit) checkFolders() {
	if !a.core {
		return
	}
	files := map[string]*sourceFile{}
	packageFiles := map[string][]string{}
	packageNames := map[string]string{}
	packageLayers := map[string]int{}
	for _, f := range a.files {
		files[f.path] = f
		if f.production {
			dir := path.Dir(f.path)
			packageNames[dir] = f.ast.Name.Name
			packageLayers[dir] = a.layer(f.pkg.PkgPath)
		}
	}
	allowed := map[string]bool{}
	for _, dir := range a.layers.TopLevel {
		allowed[dir] = true
	}
	seen := map[string]bool{}
	reportOnce := func(rule, filename, detail string) {
		key := rule + ":" + filename
		if !seen[key] {
			a.report(rule, filename, "path", detail)
			seen[key] = true
		}
	}
	for _, filename := range a.allFiles {
		if strings.HasSuffix(filename, ".go") {
			if path.Dir(filename) == "." && filename != "core.go" && filename != "doc.go" {
				a.report("F-1", filename, "path", "only core.go and doc.go may contain Go source at the repository root")
			}
			if !strings.HasSuffix(filename, "_test.go") {
				packageFiles[path.Dir(filename)] = append(packageFiles[path.Dir(filename)], filename)
			}
			contents := []byte(nil)
			if source := files[filename]; source != nil {
				contents = source.text
			} else {
				contents, _ = os.ReadFile(filepath.Join(a.root, filepath.FromSlash(filename)))
			}
			lines := bytes.Count(contents, []byte{'\n'})
			if len(contents) > 0 && contents[len(contents)-1] != '\n' {
				lines++
			}
			if lines > 600 {
				a.report("F-2", filename, "file", "Go file exceeds the maximum of 600 lines")
			}
		}
		parts := strings.Split(filename, "/")
		for i, name := range parts[:len(parts)-1] {
			switch name {
			case "util", "utils", "common", "helpers", "misc", "support", "shared", "lib":
				dir := strings.Join(parts[:i+1], "/")
				reportOnce("F-3", dir, "generic directory name is forbidden: "+name)
			}
		}
		if strings.HasPrefix(filename, "docs/") && (path.Base(filename) == "go.mod" || strings.HasSuffix(filename, ".go")) {
			a.report("F-4", filename, "path", "compiled Go source and go.mod files do not belong below docs")
		}
		if len(parts) > 1 && !allowed[parts[0]] {
			reportOnce("F-6", parts[0], "unapproved top-level directory: "+parts[0])
		}
		if (a.trackedFiles == nil || a.trackedFiles[filename]) && !abfPrefix(filename, "docs/guide/assets") {
			if reason := a.abfArtifact(filename); reason != "" {
				a.report("F-7", filename, "path", reason)
			}
		}
		if !abfPrefix(filename, "testing/fixtures") {
			for i, name := range parts[:len(parts)-1] {
				dir := strings.Join(parts[:i+1], "/")
				switch name {
				case "examples", "example", "fixtures", "fixture":
					reportOnce("F-8", dir, "test examples and fixtures belong under testing/fixtures or a package testdata directory")
				case "testdata":
					if i == 0 {
						reportOnce("F-8", dir, "repository-wide testdata belongs under testing/fixtures")
					}
				}
				if name == "testdata" && i > 0 {
					break
				}
			}
		}
	}
	for _, dir := range abfSortedKeys(packageFiles) {
		if count := len(packageFiles[dir]); count > 15 {
			a.report("F-2", dir, "package", "package directory exceeds the maximum of 15 non-test Go files")
		}
	}
	for _, dir := range abfSortedKeys(packageNames) {
		filename := path.Join(dir, "doc.go")
		doc := files[filename]
		if doc == nil || doc.ast.Doc == nil {
			a.report("F-5", filename, "package", "package requires doc.go with its package sentence and layer")
			continue
		}
		text := strings.TrimSpace(doc.ast.Doc.Text())
		prefix := "Package " + packageNames[dir]
		if !(text == prefix || strings.HasPrefix(text, prefix+" ") || strings.HasPrefix(text, prefix+".") || strings.HasPrefix(text, prefix+"\n")) {
			a.report("F-5", filename, "package", "first documentation sentence must begin with "+prefix)
		}
		layer := ""
		if match := abfLayerComment.FindStringSubmatch(text); len(match) == 2 {
			layer = match[1]
		}
		want := abfLayerName(packageLayers[dir])
		if layer == "" || want != "" && layer != want {
			detail := "package documentation must state its layer"
			if want != "" {
				detail += ": Layer: " + want
			}
			a.report("F-5", filename, "layer", detail)
		}
	}
}

func abfLayerName(layer int) string {
	if layer >= 0 && layer <= 5 {
		return fmt.Sprintf("L%d", layer)
	}
	if layer == -2 {
		return "tooling"
	}
	if layer == -3 {
		return "testing"
	}
	return ""
}

func abfSortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func (a *audit) abfArtifact(filename string) string {
	base := strings.ToLower(path.Base(filename))
	for _, part := range strings.Split(strings.ToLower(filename), "/") {
		if part == "evidence" || part == "screenshots" {
			return "evidence and screenshots belong under docs/guide/assets or outside the repository"
		}
	}
	if base == "lead-notice.md" || strings.Contains(base, "-evidence.") || strings.Contains(base, "-verification.") || strings.HasSuffix(base, ".jsonl") || strings.HasSuffix(base, ".log") {
		return "verification evidence belongs outside the source archive"
	}
	switch strings.ToLower(path.Ext(filename)) {
	case ".exe", ".dll", ".so", ".dylib", ".a", ".o", ".bin", ".wasm", ".pyc", ".class", ".jar", ".zip", ".gz", ".tgz", ".tar", ".7z", ".db", ".sqlite", ".sqlite3", ".pdf", ".png", ".jpg", ".jpeg", ".gif", ".webp", ".avif", ".bmp", ".ico", ".mp4", ".mov", ".mp3", ".wav", ".ogg", ".flac", ".docx", ".xlsx", ".pptx":
		return "binary or image artifact belongs under docs/guide/assets"
	}
	file, err := os.Open(filepath.Join(a.root, filepath.FromSlash(filename)))
	if err != nil {
		return "unable to inspect tracked file for binary content"
	}
	defer file.Close()
	var header [8192]byte
	n, err := io.ReadFull(file, header[:])
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return "unable to inspect tracked file for binary content"
	}
	data := header[:n]
	if bytes.IndexByte(data, 0) >= 0 || bytes.HasPrefix(data, []byte{0x7f, 'E', 'L', 'F'}) || bytes.HasPrefix(data, []byte{'M', 'Z'}) {
		return "binary content belongs under docs/guide/assets"
	}
	return ""
}
