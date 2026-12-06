package moduleops

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/module/manifest"
)

// An installed module's baseline is the code module:add (or the last
// module:update) installed: modules.lock.json records its file hashes, not
// its content. module:diff and module:update re-create it by rendering the
// module's source again exactly as module:add did, and accept the result
// only when every file hash equals the lock's. A source that no longer gives
// those bytes is never used as a baseline.

// codeSource is an opened source of module code: a module folder, a starter
// checkout or a fetched release.
type codeSource struct {
	tree sourceTree
	// folder is set for a module-folder source: the only module it offers.
	folder string
	label  string
}

// openSource opens from for the modules keys: a module folder, a starter
// checkout, "<git url>#<ref>", or "" (this repository's catalogue/, else
// the release modules.lock.json records). A fetch checks out only the keys'
// folders.
func openSource(ctx context.Context, product string, lock *catalogue.Lock, from string, keys []string) (codeSource, error) {
	if from != "" && !catalogueSource(from) {
		tree, folder, err := readSourceTree(product, from)
		if err != nil {
			return codeSource{}, err
		}
		return codeSource{tree: tree, folder: folder, label: folder}, nil
	}
	// A fetch checks out the folders of the keys the release offers; a key it
	// does not offer (a product's own module) fails alone, in locate.
	root, fetched, err := CatalogueRoot(ctx, product, from, lock, func(index catalogue.Index) ([]string, error) {
		var offered []string
		for _, key := range keys {
			if _, ok := index.Entry(key); ok {
				offered = append(offered, key)
			}
		}
		return offered, nil
	})
	if err != nil {
		return codeSource{}, err
	}
	tree, err := readSourceRoot(product, root)
	if err != nil {
		return codeSource{}, err
	}
	tree.fetched = fetched
	label := root
	switch {
	case fetched != nil:
		label = fetched.URL + "#" + fetched.Ref
		if fetched.Commit != "" && fetched.Commit != fetched.Ref {
			label += " (" + fetched.Commit[:min(12, len(fetched.Commit))] + ")"
		}
	case from == "":
		label = "this repository's catalogue/"
	}
	return codeSource{tree: tree, label: label}, nil
}

// locate returns key's folder in the source. hint is the folder the lock
// recorded (its From); a catalogue source uses it when it still holds the
// module, else its index. Only catalogue/ folders of a checkout count: its
// modules/ are that checkout's own installed copies.
func (c codeSource) locate(key, hint string) (string, error) {
	if c.folder != "" {
		if filepath.Base(c.folder) != key {
			return "", fmt.Errorf("%s holds module %q, not %q", c.label, filepath.Base(c.folder), key)
		}
		return c.folder, nil
	}
	if strings.HasPrefix(hint, "catalogue/") {
		if folder := filepath.Join(c.tree.root, filepath.FromSlash(hint)); isModuleFolder(folder) && filepath.Base(folder) == key {
			return folder, nil
		}
	}
	if offer, ok := c.tree.offers[key]; ok && strings.HasPrefix(offer.Path, "catalogue/") {
		return filepath.Join(c.tree.root, filepath.FromSlash(offer.Path)), nil
	}
	return "", fmt.Errorf("%s offers no catalogue module %q", c.label, key)
}

// moduleCode is a module rendered as module:add installs it at destination,
// in a scratch folder.
type moduleCode struct {
	dir      string
	files    []string          // every rendered file
	hashes   map[string]string // as the lock records them (no generated TypeScript)
	manifest manifest.Manifest
	relative string // the module's folder below its source root
	label    string
	source   codeSource
}

// render renders key from the source for a product whose Go module path is
// productModulePath, at destination, into dir (which must not exist).
func (c codeSource) render(product, productModulePath, key, hint, destination, dir string) (moduleCode, error) {
	folder, err := c.locate(key, hint)
	if err != nil {
		return moduleCode{}, err
	}
	raw, err := os.ReadFile(filepath.Join(folder, "module.json"))
	if err != nil {
		return moduleCode{}, err
	}
	manifest, err := manifest.Decode(bytes.NewReader(raw))
	if err != nil {
		return moduleCode{}, fmt.Errorf("%s/module.json: %w", relSlash(c.tree.root, folder), err)
	}
	if manifest.Key != key {
		return moduleCode{}, fmt.Errorf("%s/module.json declares module %q, not %q", relSlash(c.tree.root, folder), manifest.Key, key)
	}
	relative := relSlash(c.tree.root, folder)
	files, err := renderModule(product, c.tree, folder, relative, productModulePath, destination, dir)
	if err != nil {
		return moduleCode{}, err
	}
	hashes, err := catalogue.HashFiles(dir, files)
	if err != nil {
		return moduleCode{}, err
	}
	return moduleCode{dir: dir, files: files, hashes: hashes, manifest: manifest, relative: relative, label: c.label, source: c}, nil
}

// adoptRaw renders the module again without formatting rewritten Go files
// and takes each file whose unformatted rendering, unlike the formatted one,
// has the recorded hash: a module starter:init added after renaming the Go
// module was rewritten by that rename, which does not re-sort imports.
func (m *moduleCode) adoptRaw(product, productModulePath, key, hint, destination, dir string, want map[string]string) error {
	folder, err := m.source.locate(key, hint)
	if err != nil {
		return err
	}
	files, err := renderWith(product, m.source.tree, folder, m.relative, productModulePath, destination, dir, true)
	if err != nil {
		return err
	}
	hashes, err := catalogue.HashFiles(dir, files)
	if err != nil {
		return err
	}
	for name, hash := range hashes {
		if m.hashes[name] == want[name] || hash != want[name] {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(m.dir, filepath.FromSlash(name)), data, 0o644); err != nil {
			return err
		}
		m.hashes[name] = hash
	}
	return nil
}

// fromCatalogue reports whether code came from a catalogue (this
// repository's, a starter checkout's or a fetched release's), as module:add
// records origin "catalogue".
func (m moduleCode) fromCatalogue() bool {
	return m.source.tree.inTree || strings.HasPrefix(m.relative, "catalogue/")
}

// sourceRef is "<url>#<commit or ref>" for a recorded source, "" when none.
func sourceRef(source catalogue.LockSource) string {
	if source.URL == "" || source.Ref == "" {
		return ""
	}
	if source.Commit != "" {
		return source.URL + "#" + source.Commit
	}
	return source.URL + "#" + source.Ref
}

// baselineCandidates are the sources tried for an installed module's
// baseline, in order: base (an explicit --base), else the module's recorded
// source, the product's recorded starter release and this repository's
// catalogue/.
func baselineCandidates(product string, lock catalogue.Lock, key, base string) []string {
	if base != "" {
		return []string{base}
	}
	var out []string
	for _, candidate := range []string{sourceRef(lock.Modules[key].Source), sourceRef(lock.Source)} {
		if candidate != "" && !slices.Contains(out, candidate) {
			out = append(out, candidate)
		}
	}
	if hasCatalogue(product) {
		out = append(out, "")
	}
	return out
}

// errNoBaseline marks a module whose installed baseline cannot be re-created.
var errNoBaseline = errors.New("no baseline")

// findBaseline re-creates key's installed baseline into scratch/base-<n>.
func findBaseline(ctx context.Context, product string, inventory catalogue.Inventory, key, base, scratch string) (moduleCode, error) {
	locked, ok := inventory.Lock.Modules[key]
	if !ok {
		return moduleCode{}, fmt.Errorf("%s is not in modules.lock.json", key)
	}
	if locked.Files == nil {
		return moduleCode{}, fmt.Errorf("%w: modules.lock.json records no file hashes for %s, so its installed files are unknown", errNoBaseline, key)
	}
	destination := catalogue.ModulePath(key, locked)
	candidates := baselineCandidates(product, *inventory.Lock, key, base)
	if len(candidates) == 0 {
		return moduleCode{}, fmt.Errorf("%w: modules.lock.json records no source for %s; pass --base <starter checkout|module folder|git url#ref> naming the code it was installed from", errNoBaseline, key)
	}
	var tried []string
	for index, candidate := range candidates {
		label := candidate
		if label == "" {
			label = "this repository's catalogue/"
		}
		source, err := openSource(ctx, product, inventory.Lock, candidate, []string{key})
		if err == nil {
			var code moduleCode
			code, err = source.render(product, inventory.ModulePath, key, locked.From, destination, filepath.Join(scratch, fmt.Sprintf("base-%d", index)))
			if err == nil && !maps.Equal(code.hashes, locked.Files) {
				err = code.adoptRaw(product, inventory.ModulePath, key, locked.From, destination, filepath.Join(scratch, fmt.Sprintf("raw-%d", index)), locked.Files)
			}
			if err == nil {
				if maps.Equal(code.hashes, locked.Files) {
					return code, nil
				}
				err = fmt.Errorf("it renders %s, not the files modules.lock.json recorded (%s)", code.manifest.Version, hashDifference(locked.Files, code.hashes))
			}
		}
		tried = append(tried, label+": "+firstLine(err.Error()))
	}
	return moduleCode{}, fmt.Errorf("%w: the installed code of %s could not be re-created from its recorded source:\n  %s\nPass --base <starter checkout|module folder|git url#ref> naming the exact code it was installed from",
		errNoBaseline, key, strings.Join(tried, "\n  "))
}

func hashDifference(want, got map[string]string) string {
	var differ []string
	for name, hash := range want {
		if got[name] != hash {
			differ = append(differ, name)
		}
	}
	for name := range got {
		if _, ok := want[name]; !ok {
			differ = append(differ, name)
		}
	}
	slices.Sort(differ)
	shown := differ
	if len(shown) > 3 {
		shown = append(slices.Clone(shown[:3]), "…")
	}
	return fmt.Sprintf("%d of %d files differ: %s", len(differ), len(want), strings.Join(shown, ", "))
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	return line
}

// treeFile is one file of a module tree.
type treeFile struct {
	data []byte
	mode fs.FileMode
}

// readFiles reads the listed files of dir, leaving out generated TypeScript
// (never part of a baseline; npm run types writes it).
func readFiles(dir string, files []string) (map[string]treeFile, error) {
	out := map[string]treeFile{}
	for _, name := range files {
		if generatedFile(name) {
			continue
		}
		filename := filepath.Join(dir, filepath.FromSlash(name))
		info, err := os.Lstat(filename)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("%s is not a regular file (symlinks are refused)", name)
		}
		data, err := os.ReadFile(filename)
		if err != nil {
			return nil, err
		}
		out[name] = treeFile{data: data, mode: info.Mode().Perm()}
	}
	return out, nil
}

func generatedFile(name string) bool {
	return strings.HasSuffix(name, ".generated.ts")
}

// localFiles lists an installed module's files as they are now: every
// regular file except node_modules and generated TypeScript. Symlinks are
// refused, as module:add refuses them.
func localFiles(dir string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative := relSlash(dir, file)
		switch {
		case entry.Type()&fs.ModeSymlink != 0:
			return fmt.Errorf("refusing symlink %s", relative)
		case entry.IsDir():
			if entry.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		case !entry.Type().IsRegular():
			return fmt.Errorf("refusing non-regular file %s", relative)
		case generatedFile(relative):
			return nil
		}
		files = append(files, relative)
		return nil
	})
	slices.Sort(files)
	return files, err
}

// writeTree writes files into dir (created), for module:diff.
func writeTree(dir string, files map[string]treeFile) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, file := range files {
		filename := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filename, file.data, file.mode|0o200); err != nil {
			return err
		}
	}
	return nil
}
