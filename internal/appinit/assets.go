package appinit

import (
	"fmt"
	"os"
	"path/filepath"

	core "github.com/gorazana/core"
	"github.com/gorazana/core/installer"
)

// EnsureTestbenchAssets supplies files omitted by older core installers while
// preserving application-owned files. Both assets use their canonical templates.
func EnsureTestbenchAssets(root string) error {
	data, err := core.Stubs.ReadFile("stubs/vitest.setup.ts")
	if err != nil {
		return err
	}
	target := filepath.Join(root, "vitest.setup.ts")
	file, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if os.IsExist(err) {
		info, statErr := os.Lstat(target)
		if statErr != nil {
			return statErr
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s must be a regular file", target)
		}
	} else if err != nil {
		return err
	} else {
		_, writeErr := file.Write(data)
		closeErr := file.Close()
		if writeErr != nil || closeErr != nil {
			_ = os.Remove(target)
			if writeErr != nil {
				return writeErr
			}
			return closeErr
		}
	}
	return installer.EnsureWebManifest(root)
}
