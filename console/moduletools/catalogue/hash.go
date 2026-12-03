package catalogue

import (
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// HashFiles hashes only the supplied module-relative source inventory. Callers
// choose that inventory from their source revision; this function never walks
// ignored or untracked working files. Generated TypeScript is not a baseline.
// Symlinks are refused in the root, its ancestors and all inventoried paths.
func HashFiles(moduleRoot string, relativePaths []string) (map[string]string, error) {
	if moduleRoot == "" {
		return nil, fmt.Errorf("module source root is empty")
	}
	root, err := filepath.Abs(moduleRoot)
	if err != nil {
		return nil, fmt.Errorf("module source root: %w", err)
	}
	if err := plainDirectories(root); err != nil {
		return nil, err
	}
	hashes := make(map[string]string, len(relativePaths))
	for _, name := range relativePaths {
		if !portableRelativePath(name) {
			return nil, fmt.Errorf("source inventory path %q must be relative to the module root", name)
		}
		if generatedTypeScript(name) {
			continue
		}
		filename := filepath.Join(root, filepath.FromSlash(name))
		if err := plainDirectories(filepath.Dir(filename)); err != nil {
			return nil, err
		}
		info, err := os.Lstat(filename)
		if err != nil {
			return nil, fmt.Errorf("source file %q: %w", name, err)
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("source file %q is not a regular file (symlinks are refused)", name)
		}
		file, err := os.Open(filename)
		if err != nil {
			return nil, fmt.Errorf("open source file %q: %w", name, err)
		}
		hash := sha256.New()
		_, readErr := io.Copy(hash, file)
		closeErr := file.Close()
		if readErr != nil {
			return nil, fmt.Errorf("hash source file %q: %w", name, readErr)
		}
		if closeErr != nil {
			return nil, fmt.Errorf("close source file %q: %w", name, closeErr)
		}
		hashes[name] = fmt.Sprintf("sha256:%x", hash.Sum(nil))
	}
	return hashes, nil
}

// Check every ancestor explicitly: Lstat on the final directory alone follows
// symlinks in its parents even when that final directory is itself ordinary.
func plainDirectories(directory string) error {
	for {
		info, err := os.Lstat(directory)
		if err != nil {
			return fmt.Errorf("source directory %q: %w", directory, err)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("source directory %q is not a plain directory (symlinks are refused)", directory)
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return nil
		}
		directory = parent
	}
}

type inventorySymlinkError struct{ relative string }

func (err *inventorySymlinkError) Error() string {
	return fmt.Sprintf("refusing symlink at %s", err.relative)
}

func inventoryRoot(root string) (string, error) {
	if root == "" {
		return "", fmt.Errorf("inventory root is empty")
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	if err := plainDirectories(absolute); err != nil {
		return "", err
	}
	return absolute, nil
}

// inventoryPathInfo checks each component before any read follows it. root has
// already been checked by inventoryRoot; relative paths use portable slash form.
func inventoryPathInfo(root, relative string) (fs.FileInfo, error) {
	if !portableRelativePath(relative) {
		return nil, fmt.Errorf("inventory path %q must be relative to the root", relative)
	}
	parts := strings.Split(relative, "/")
	var info fs.FileInfo
	for i := range parts {
		prefix := strings.Join(parts[:i+1], "/")
		var err error
		info, err = os.Lstat(filepath.Join(root, filepath.FromSlash(prefix)))
		if err != nil {
			return nil, fmt.Errorf("inspect %s: %w", prefix, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, &inventorySymlinkError{prefix}
		}
		if i < len(parts)-1 && !info.IsDir() {
			return nil, fmt.Errorf("inventory parent %s is not a directory", prefix)
		}
	}
	return info, nil
}

// readInventoryFile is shared by filesystem-only catalogue checks. Its errors
// contain paths and reasons, never file contents or environment values.
func readInventoryFile(root, relative string) ([]byte, error) {
	absolute, err := inventoryRoot(root)
	if err != nil {
		return nil, err
	}
	info, err := inventoryPathInfo(absolute, relative)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("inventory file %s is not a regular file", relative)
	}
	directory, err := os.OpenRoot(absolute)
	if err != nil {
		return nil, err
	}
	defer directory.Close()
	return directory.ReadFile(filepath.FromSlash(relative))
}

func portableRelativePath(name string) bool {
	return name != "." && fs.ValidPath(name) && !strings.ContainsAny(name, `\:`) && strings.IndexFunc(name, unicode.IsControl) < 0
}

func generatedTypeScript(name string) bool {
	return strings.HasSuffix(name, ".generated.ts")
}
