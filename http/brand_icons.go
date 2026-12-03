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
)

var brandIconName = regexp.MustCompile(`^[a-z0-9-]+\.svg$`)
var brandIconModuleKey = regexp.MustCompile(`^[a-z][a-z0-9_]{1,31}$`)

type brandIcon struct {
	data []byte
	info fs.FileInfo
}

type brandIcons map[string]brandIcon

// BrandIconFS combines shared icons and the installed modules' owned icons at
// their stable public URLs. Module activation comes only from the descriptors.
// sourceDirectories is the composition-owned inventory of recognized module
// source paths; only those paths may be linked package checkout roots.
func BrandIconFS(root string, activeModuleKeys []string, sourceDirectories map[string]string) (nethttp.FileSystem, error) {
	return collectBrandIcons(root, activeModuleKeys, sourceDirectories)
}

// BrandIconFiles returns the complete validated catalogue for an asset packer.
// It uses the same active-module, collision and symlink checks as BrandIconFS.
// The returned bytes are independent snapshots of the source files.
func BrandIconFiles(root string, activeModuleKeys []string, sourceDirectories map[string]string) (map[string][]byte, error) {
	icons, err := collectBrandIcons(root, activeModuleKeys, sourceDirectories)
	if err != nil {
		return nil, err
	}
	files := make(map[string][]byte, len(icons))
	for name, icon := range icons {
		files[name] = bytes.Clone(icon.data)
	}
	return files, nil
}

// BrandIconFSWithResources uses ordinary Core/module directories when resources
// is the application's default core/resources directory. A distinct resources
// root is a packaged catalogue: the target must consolidate all active icons
// into its brand/icons directory, using BrandIconFiles before packaging. That
// path never consults the source tree, even if a checkout happens to exist.
func BrandIconFSWithResources(root, resources string, activeModuleKeys []string, sourceDirectories map[string]string) (nethttp.FileSystem, error) {
	if resources == "" {
		return nil, errors.New("brand icons require a resource directory")
	}
	defaultResources, err := filepath.Abs(filepath.Join(root, "core", "resources"))
	if err != nil {
		return nil, err
	}
	resources, err = filepath.Abs(resources)
	if err != nil {
		return nil, err
	}
	if resources == defaultResources {
		return BrandIconFS(root, activeModuleKeys, sourceDirectories)
	}
	icons := brandIcons{}
	directory := resources
	for _, part := range []string{"", "brand", "icons"} {
		directory = filepath.Join(directory, part)
		info, err := os.Lstat(directory)
		if errors.Is(err, fs.ErrNotExist) {
			return icons, nil
		}
		if err != nil {
			return nil, err
		}
		if !info.IsDir() || info.Mode()&fs.ModeSymlink != 0 {
			return nil, fmt.Errorf("brand icon directory must be a real directory: %s", directory)
		}
	}
	if err := addBrandIconDirectory(icons, map[string]string{}, directory); err != nil {
		return nil, err
	}
	return icons, nil
}

func collectBrandIcons(root string, activeModuleKeys []string, sourceDirectories map[string]string) (brandIcons, error) {
	icons := brandIcons{}
	owners := map[string]string{}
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
				// discovery supplied by composition authorizes that boundary;
				// validate every asset directory below the resolved checkout.
				if sourceDirectories[key] == ownerRoot {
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
		return addBrandIconDirectory(icons, owners, directory)
	}
	if err := add("core", ""); err != nil {
		return nil, err
	}
	active := map[string]bool{}
	for _, key := range activeModuleKeys {
		if !brandIconModuleKey.MatchString(key) {
			return nil, fmt.Errorf("invalid active module key %q", key)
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
		if strings.HasPrefix(name, ".") || name == "examples" || name == "node_modules" {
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

func addBrandIconDirectory(icons brandIcons, owners map[string]string, directory string) error {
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
