package installer

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
)

//go:embed site.webmanifest
var defaultWebManifest []byte

// EnsureWebManifest publishes the file used by the core root template only
// when the application has none. Host-owned manifests are never replaced.
func EnsureWebManifest(root string) error {
	public := filepath.Join(root, "public")
	if err := os.Mkdir(public, 0755); err != nil && !os.IsExist(err) {
		return err
	}
	info, err := os.Lstat(public)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s must be a directory", public)
	}
	target := filepath.Join(public, "site.webmanifest")
	file, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if os.IsExist(err) {
		info, statErr := os.Lstat(target)
		if statErr != nil {
			return statErr
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s must be a regular file", target)
		}
		return nil
	}
	if err != nil {
		return err
	}
	_, writeErr := file.Write(defaultWebManifest)
	closeErr := file.Close()
	if writeErr != nil {
		_ = os.Remove(target)
		return writeErr
	}
	if closeErr != nil {
		_ = os.Remove(target)
		return closeErr
	}
	return nil
}
