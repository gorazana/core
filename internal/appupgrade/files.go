package appupgrade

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

	"github.com/gorazana/core/internal/corepublication"
	"github.com/gorazana/core/internal/filemerge"
)

// nil data means absent. An empty regular file has non-nil data.
type appFile struct {
	data []byte
	mode fs.FileMode
}
type edit struct {
	name          string
	before, after appFile
}
type plan struct {
	edits, sidecars            []edit
	updated, merged, conflicts []string
}

func read(root, name string) (appFile, error) {
	if !fs.ValidPath(name) || !filepath.IsLocal(name) || strings.ContainsAny(name, "\\:") {
		return appFile{}, fmt.Errorf("invalid publication path %q", name)
	}
	current := root
	for _, part := range strings.Split(name, "/") {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			return appFile{}, nil
		}
		if err != nil {
			return appFile{}, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return appFile{}, fmt.Errorf("refusing publication through symlink %s", current)
		}
	}
	info, err := os.Stat(current)
	if err != nil {
		return appFile{}, err
	}
	if !info.Mode().IsRegular() {
		return appFile{}, fmt.Errorf("%s is not a regular file", name)
	}
	data, err := os.ReadFile(current)
	return appFile{data, info.Mode().Perm()}, err
}
func identical(a, b []byte) bool { return (a == nil) == (b == nil) && bytes.Equal(a, b) }

func prepare(ctx context.Context, root string, baseline corepublication.Baseline, old, next map[string][]byte, recorded map[string]bool, retained retainedComparison) (plan, error) {
	var p plan
	names := map[string]bool{}
	for name := range next {
		names[name] = true
	}
	if baseline.Files != nil {
		for name := range baseline.Files {
			names[name] = true
		}
	} else {
		for name := range old {
			names[name] = true
		}
	}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		first, _, _ := strings.Cut(strings.ToLower(name), "/")
		switch first {
		case ".git", ".env", ".gorazana", ".gorazana-packages.lock", "modules.lock.json", "gorazana.ui.lock.json", "go.mod", "go.sum", "go.work", "go.work.sum", "node_modules":
			return p, fmt.Errorf("protected app path %s in core publication", name)
		}
		local, err := read(root, name)
		if err != nil {
			return p, err
		}
		if recorded[name] {
			reject, err := read(root, name+".rej")
			if err != nil {
				return p, err
			}
			if reject.data == nil {
				if name == retained.path && !identical(local.data, next[name]) {
					return p, fmt.Errorf("%s must match the retained and purged records in modules.lock.json; restore its incoming .rej or regenerate it before retrying", name)
				}
				p.merged = append(p.merged, name)
			} else {
				p.conflicts = append(p.conflicts, name)
			}
			continue
		}
		base, up := old[name], next[name]
		if identical(local.data, up) {
			continue
		}
		known := true
		if baseline.Files != nil {
			hash, tracked := baseline.Files[name]
			switch {
			case !tracked:
				base = nil
			case local.data != nil && corepublication.Digest(local.data) == hash:
				base = local.data
			case up != nil && corepublication.Digest(up) == hash:
				continue
			case base == nil || corepublication.Digest(base) != hash:
				known = false
			}
		}
		if known && identical(base, up) {
			continue
		}
		change := edit{name, local, appFile{up, local.mode}}
		if known && (identical(base, local.data) || retained.matchesPrevious(name, local.data)) {
			p.updated = append(p.updated, name)
			p.edits = append(p.edits, change)
			continue
		}
		if name != retained.path && known && base != nil && up != nil && local.data != nil && bytes.IndexByte(base, 0) < 0 && bytes.IndexByte(up, 0) < 0 && bytes.IndexByte(local.data, 0) < 0 {
			merged, conflict, err := filemerge.Text(ctx, base, local.data, up, [3]string{"app", "previous core", "new core"})
			if err != nil {
				return p, fmt.Errorf("merge %s: %w", name, err)
			}
			if !conflict {
				change.after.data = merged
				p.edits = append(p.edits, change)
				p.merged = append(p.merged, name)
				continue
			}
		}
		p.conflicts = append(p.conflicts, name)
		for _, side := range []struct {
			suffix string
			data   []byte
		}{{".orig", local.data}, {".rej", up}} {
			data := side.data
			if data == nil {
				data = []byte{}
			}
			dest := name + side.suffix
			if names[dest] {
				return p, fmt.Errorf("conflict sidecar %s collides with a published path", dest)
			}
			exists, err := read(root, dest)
			if err != nil {
				return p, err
			}
			if exists.data != nil {
				if bytes.Equal(exists.data, data) {
					continue
				}
				return p, fmt.Errorf("preserve existing %s: move it aside and rerun", dest)
			}
			p.sidecars = append(p.sidecars, edit{dest, exists, appFile{data, 0600}})
		}
	}
	return p, nil
}

func write(root, name string, f appFile) error {
	path := filepath.Join(root, filepath.FromSlash(name))
	if f.data == nil {
		err := os.Remove(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".gorazana-upgrade-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	mode := f.mode
	if mode == 0 {
		mode = 0644
	}
	if err = temp.Chmod(mode); err == nil {
		_, err = temp.Write(f.data)
	}
	closeErr := temp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(temp.Name(), path)
}

func apply(root string, edits []edit) (undo func() error, err error) {
	var done []edit
	undo = func() error {
		var errs []error
		for _, e := range slices.Backward(done) {
			errs = append(errs, write(root, e.name, e.before))
		}
		return errors.Join(errs...)
	}
	for _, e := range edits {
		now, err := read(root, e.name)
		if err == nil && !identical(now.data, e.before.data) {
			err = fmt.Errorf("%s changed during upgrade; retry", e.name)
		}
		if err == nil {
			err = write(root, e.name, e.after)
		}
		if err != nil {
			return nil, errors.Join(err, undo())
		}
		done = append(done, e)
	}
	return undo, nil
}
