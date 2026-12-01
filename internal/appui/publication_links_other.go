//go:build !windows

package appui

import (
	"os"
	"path/filepath"
)

func canonicalArtifactPath(path string) (string, error) {
	return filepath.EvalSymlinks(path)
}

func createPublicationLink(target, link string, directory bool) error {
	return os.Symlink(target, link)
}
