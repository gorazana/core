package http

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	nethttp "net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gorazana/core/module"
)

var brandIconName = regexp.MustCompile(`^[a-z0-9-]+\.svg$`)

type brandIcon struct {
	data []byte
	info fs.FileInfo
}

type brandIcons map[string]brandIcon

// BrandIconFS combines shared icons and the installed modules' owned icons at
// their stable public URLs. Module activation comes only from the descriptors.
func BrandIconFS(root string, activeModuleKeys []string) (nethttp.FileSystem, error) {
	icons := brandIcons{}
	owners := map[string]string{}
	var sourceModules map[string]string
	add := func(owner, key string) error {
		directory := root
		ownerRoot := filepath.Join(root, owner)
		for _, part := range strings.Split(filepath.ToSlash(filepath.Join(owner, "resources", "brand", "icons")), "/") {
			directory = filepath.Join(directory, part)
			info, err := os.Lstat(directory)
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			if info.Mode()&fs.ModeSymlink != 0 && key != "" && directory == ownerRoot {
				// A testbench links the package checkout itself. Only source
				// discovery can authorize that boundary; validate every asset
				// directory below the resolved checkout as usual.
				if sourceModules == nil {
					sourceModules, err = module.Directories(root)
					if err != nil {
						return err
					}
				}
				if sourceModules[key] == ownerRoot {
					directory, err = filepath.EvalSymlinks(ownerRoot)
					if err != nil {
						return err
					}
					continue
				}
			}
			if !info.IsDir() {
				return fmt.Errorf("brand icon directory must be a real directory: %s", directory)
			}
		}
		entries, err := os.ReadDir(directory)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			name := entry.Name()
			if !strings.EqualFold(filepath.Ext(name), ".svg") {
				continue
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			if !brandIconName.MatchString(name) || !info.Mode().IsRegular() {
				return fmt.Errorf("invalid brand icon %s", filepath.Join(directory, name))
			}
			if previous, exists := owners[name]; exists {
				return fmt.Errorf("duplicate brand icon %s in %s and %s", name, previous, directory)
			}
			data, err := os.ReadFile(filepath.Join(directory, name))
			if err != nil {
				return err
			}
			icons[name] = brandIcon{data: data, info: info}
			owners[name] = directory
		}
		return nil
	}
	if err := add("core", ""); err != nil {
		return nil, err
	}
	active := map[string]bool{}
	for _, key := range activeModuleKeys {
		if err := module.ValidateKey(key); err != nil {
			return nil, err
		}
		active[key] = true
	}
	base := filepath.Join(root, "modules")
	entries, err := os.ReadDir(base)
	if errors.Is(err, fs.ErrNotExist) {
		return icons, nil
	}
	if err != nil {
		return nil, err
	}
	seen := map[string]string{}
	addModule := func(key, relative string) error {
		if previous, exists := seen[key]; exists {
			return fmt.Errorf("duplicate active module %s in %s and %s", key, previous, relative)
		}
		seen[key] = relative
		return add(relative, key)
	}
	// Runtime images contain resources only. Scan the supported flat/grouped
	// layouts by active key without depending on source-only module.go markers.
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") || name == module.ExamplesGroup || name == "node_modules" {
			continue
		}
		if active[name] {
			if err := addModule(name, filepath.Join("modules", name)); err != nil {
				return nil, err
			}
			continue
		}
		if !entry.IsDir() {
			continue
		}
		children, err := os.ReadDir(filepath.Join(base, name))
		if err != nil {
			return nil, err
		}
		for _, child := range children {
			if active[child.Name()] {
				if err := addModule(child.Name(), filepath.Join("modules", name, child.Name())); err != nil {
					return nil, err
				}
			}
		}
	}
	return icons, nil
}

func (icons brandIcons) Open(name string) (nethttp.File, error) {
	name = strings.TrimPrefix(name, "/")
	if !brandIconName.MatchString(name) {
		return nil, fs.ErrNotExist
	}
	icon, ok := icons[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return &brandIconFile{Reader: bytes.NewReader(icon.data), info: icon.info}, nil
}

type brandIconFile struct {
	*bytes.Reader
	info fs.FileInfo
}

func (f *brandIconFile) Close() error                       { return nil }
func (f *brandIconFile) Stat() (fs.FileInfo, error)         { return f.info, nil }
func (f *brandIconFile) Readdir(int) ([]fs.FileInfo, error) { return nil, fs.ErrInvalid }
