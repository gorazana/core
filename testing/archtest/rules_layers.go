package archtest

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/types"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

func (a *audit) checkLayers() {
	if !a.core {
		return
	}
	for _, f := range a.files {
		if !f.production {
			continue
		}
		from, _ := a.abfCoreRelative(f.pkg.PkgPath)
		layer := a.layer(f.pkg.PkgPath)
		for _, imp := range f.ast.Imports {
			name, ok := stringValue(imp.Path)
			if !ok {
				continue
			}
			to, own := a.abfCoreRelative(name)
			target := a.layer(name)
			std := abfStandardImport(name)
			if own && layer >= 0 && target >= 0 && (target > layer || target == layer && from != to && !a.abfPeerAllowed(from, to)) {
				a.add("A-1", f, imp, "layer direction forbids import "+name)
			}
			if layer == 0 && !std && !abfPrefix(name, "golang.org/x/text") && !(own && target == 0) {
				a.add("A-2", f, imp, "L0 dependency is outside the standard library, L0 and golang.org/x/text: "+name)
			}
			// A ruled L1 peer approved in layers.yaml (ADR-23 R45, R60.3:
			// tenancy and units read security.Request) is a port, not a
			// dependency outside L0. The list is closed.
			if layer == 1 && !std && !(own && target == 0) && !(own && target == 1 && ruledL1Peer(from, to) && a.abfPeerAllowed(from, to)) {
				a.add("A-3", f, imp, "port dependency is outside L0: "+name)
			}
			if abfPrefix(from, "module/manifest") && !std {
				a.add("A-4", f, imp, "manifest imports non-standard package "+name)
			}
			if own && ((layer == -2 && target >= 3 && target <= 5) || (layer >= 0 && layer <= 5 && target == -2)) {
				a.add("A-6", f, imp, "runtime/tooling boundary crossed by import "+name)
			}
			if layer != -3 && abfTestImport(name) {
				a.add("A-7", f, imp, "production code imports testing package "+name)
			}
			if (from == "ui" || from == "ui/std") && !std && !(own && target == 0) {
				a.add("A-8", f, imp, "UI contract dependency is outside L0: "+name)
			}
		}
		if layer == 1 {
			a.abfCheckPortTypes(f)
		}
	}
	a.abfTopLevelCycles()
}

func (a *audit) abfCoreRelative(pkg string) (string, bool) {
	if pkg == a.modulePath {
		return "", true
	}
	if strings.HasPrefix(pkg, a.modulePath+"/") {
		return strings.TrimPrefix(pkg, a.modulePath+"/"), true
	}
	return "", false
}

func abfPrefix(value, prefix string) bool {
	return value == prefix || strings.HasPrefix(value, prefix+"/")
}

func abfStandardImport(name string) bool {
	first, _, _ := strings.Cut(name, "/")
	return first != "" && first != "." && first != ".." && !strings.Contains(first, ".")
}

func (a *audit) abfPeerAllowed(from, to string) bool {
	for source, destinations := range a.layers.Peers {
		if source != from {
			continue
		}
		for _, destination := range destinations {
			if destination == to {
				return true
			}
		}
	}
	return false
}

// ruledL1Peers is the closed list of L1 peers (ADR-23 R45, R60.3). Another
// L1 peer needs a D3 ruling that changes this list and its test. No target
// here is a source, so an imported L1 peer imports only L0 (A-3 holds for it).
var ruledL1Peers = map[string][]string{
	"contracts/tenancy": {"contracts/security"},
	"contracts/units":   {"contracts/security"},
}

func ruledL1Peer(from, to string) bool {
	for _, destination := range ruledL1Peers[from] {
		if destination == to {
			return true
		}
	}
	return false
}

func abfTestImport(name string) bool {
	for _, part := range strings.Split(name, "/") {
		if part == "testing" || part == "fake" || part == "contracttest" || part == "featuretest" {
			return true
		}
	}
	return false
}

func (a *audit) abfCheckPortTypes(f *sourceFile) {
	if f.pkg.TypesInfo == nil {
		return
	}
	for _, decl := range f.ast.Decls {
		var ids []*ast.Ident
		switch node := decl.(type) {
		case *ast.FuncDecl:
			ids = append(ids, node.Name)
		case *ast.GenDecl:
			for _, spec := range node.Specs {
				switch item := spec.(type) {
				case *ast.TypeSpec:
					ids = append(ids, item.Name)
				case *ast.ValueSpec:
					ids = append(ids, item.Names...)
				}
			}
		}
		for _, id := range ids {
			if !id.IsExported() {
				continue
			}
			obj := f.pkg.TypesInfo.ObjectOf(id)
			if obj != nil && abfGoravelType(obj.Type(), map[types.Type]bool{}) {
				a.add("A-3", f, id, "exported port declaration exposes a Goravel type: "+id.Name)
			}
		}
	}
}

func abfGoravelType(t types.Type, seen map[types.Type]bool) bool {
	if t == nil || seen[t] {
		return false
	}
	seen[t] = true
	switch x := t.(type) {
	case *types.Alias:
		return abfGoravelType(types.Unalias(x), seen)
	case *types.Named:
		if x.Obj().Pkg() != nil && abfPrefix(x.Obj().Pkg().Path(), "github.com/goravel") {
			return true
		}
		for i := 0; i < x.TypeArgs().Len(); i++ {
			if abfGoravelType(x.TypeArgs().At(i), seen) {
				return true
			}
		}
		return abfGoravelType(x.Underlying(), seen)
	case *types.Pointer:
		return abfGoravelType(x.Elem(), seen)
	case *types.Slice:
		return abfGoravelType(x.Elem(), seen)
	case *types.Array:
		return abfGoravelType(x.Elem(), seen)
	case *types.Chan:
		return abfGoravelType(x.Elem(), seen)
	case *types.Map:
		return abfGoravelType(x.Key(), seen) || abfGoravelType(x.Elem(), seen)
	case *types.Tuple:
		for i := 0; i < x.Len(); i++ {
			if abfGoravelType(x.At(i).Type(), seen) {
				return true
			}
		}
	case *types.Signature:
		if abfGoravelType(x.Params(), seen) || abfGoravelType(x.Results(), seen) {
			return true
		}
		for i := 0; i < x.TypeParams().Len(); i++ {
			if abfGoravelType(x.TypeParams().At(i).Constraint(), seen) {
				return true
			}
		}
	case *types.Interface:
		x.Complete()
		for i := 0; i < x.NumMethods(); i++ {
			if abfGoravelType(x.Method(i).Type(), seen) {
				return true
			}
		}
		for i := 0; i < x.NumEmbeddeds(); i++ {
			if abfGoravelType(x.EmbeddedType(i), seen) {
				return true
			}
		}
	case *types.Struct:
		for i := 0; i < x.NumFields(); i++ {
			if x.Field(i).Exported() && abfGoravelType(x.Field(i).Type(), seen) {
				return true
			}
		}
	case *types.TypeParam:
		return abfGoravelType(x.Constraint(), seen)
	case *types.Union:
		for i := 0; i < x.Len(); i++ {
			if abfGoravelType(x.Term(i).Type(), seen) {
				return true
			}
		}
	}
	return false
}

// Collapse import paths to the top-level ownership boundary. Test imports are
// deliberately included; production and external-test package variants share a
// boundary but cannot create a false self-edge.
func (a *audit) abfTopLevelCycles() {
	type edge struct {
		from, to string
		file     *sourceFile
		node     *ast.ImportSpec
	}
	var edges []edge
	graph := map[string]map[string]bool{}
	for _, f := range a.files {
		owner := f.pkg.PkgPath
		if f.pkg.ForTest != "" {
			owner = f.pkg.ForTest
		}
		fromPath, own := a.abfCoreRelative(owner)
		if !own {
			continue
		}
		from := strings.Split(fromPath, "/")[0]
		if from == "" {
			from = "(root)"
		}
		for _, imp := range f.ast.Imports {
			name, _ := stringValue(imp.Path)
			toPath, own := a.abfCoreRelative(name)
			if !own {
				continue
			}
			to := strings.Split(toPath, "/")[0]
			if to == "" {
				to = "(root)"
			}
			if from == to {
				continue
			}
			if graph[from] == nil {
				graph[from] = map[string]bool{}
			}
			graph[from][to] = true
			// Keep every edge in the reachability graph, but attribute a
			// cycle only to the non-directional occurrences R31.5 assigns
			// to A-5. A-1/A-6/A-7 retain their production findings.
			if a.abfCycleOccurrence(owner, name, f.production) {
				edges = append(edges, edge{from, to, f, imp})
			}
		}
	}
	// Reachability is small (the graph has one node per top-level directory).
	// Keep each occurrence until path exceptions have been applied; activeFindings
	// then reports each directed top-level pair once (ADR-19).
	cache := map[string]map[string]bool{}
	for from := range graph {
		seen := map[string]bool{}
		var visit func(string)
		visit = func(node string) {
			if seen[node] {
				return
			}
			seen[node] = true
			for next := range graph[node] {
				visit(next)
			}
		}
		for next := range graph[from] {
			visit(next)
		}
		cache[from] = seen
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].file.path != edges[j].file.path {
			return edges[i].file.path < edges[j].file.path
		}
		return edges[i].node.Pos() < edges[j].node.Pos()
	})
	for _, item := range edges {
		if cache[item.to][item.from] {
			a.add("A-5", item.file, item.node, "top-level import participates in cycle: "+item.from+" -> "+item.to)
		}
	}
}

// abfCycleOccurrence implements ADR-22 R31.5 for one import occurrence.
// Layer -1 means the package has no layer. Test support and tooling are
// separate contexts, not ordinary lower numeric layers.
func (a *audit) abfCycleOccurrence(from, to string, production bool) bool {
	source, target := a.layer(from), a.layer(to)
	if source == -3 || !production && target == -3 {
		return false
	}
	if source == -2 && (target == -2 || target >= 0 && target <= 2) {
		return false
	}
	if source >= 0 && target >= 0 {
		fromPath, _ := a.abfCoreRelative(from)
		toPath, _ := a.abfCoreRelative(to)
		if target < source || target == source && a.abfPeerAllowed(fromPath, toPath) {
			return false
		}
	}
	// Classified production dependencies are checked by A-1, A-6 and
	// A-7. A-5 adds non-directional test imports and unclassified
	// package dependencies when they participate in a cycle.
	return !production || source == -1 || target == -1
}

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
