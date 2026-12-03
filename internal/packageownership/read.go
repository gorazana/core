package packageownership

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Read through directory handles after checking each metadata entry. Discovery
// deliberately permits linked package leaves; ownership metadata never does.
func readMetadata(root string) ([]byte, error) {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	rootInfo, err := os.Lstat(absolute)
	if err != nil {
		return nil, err
	}
	if !rootInfo.IsDir() {
		return nil, fmt.Errorf("read %s: application root must be a real directory", Path)
	}
	bounded, err := os.OpenRoot(absolute)
	if err != nil {
		return nil, err
	}
	defer bounded.Close()
	if err := sameDirectory(bounded, rootInfo); err != nil {
		return nil, err
	}
	directory, filename := filepath.Split(filepath.FromSlash(Path))
	directory = filepath.Clean(directory)
	directoryInfo, err := bounded.Lstat(directory)
	if err != nil {
		return nil, err
	}
	if !directoryInfo.IsDir() {
		return nil, fmt.Errorf("read %s: metadata directory must be a real directory", Path)
	}
	metadata, err := bounded.OpenRoot(directory)
	if err != nil {
		return nil, err
	}
	defer metadata.Close()
	if err := sameDirectory(metadata, directoryInfo); err != nil {
		return nil, err
	}
	info, err := metadata.Lstat(filename)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("read %s: metadata must be a regular file", Path)
	}
	file, err := metadata.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return nil, fmt.Errorf("read %s: metadata changed while opening", Path)
	}
	raw, readErr := io.ReadAll(file)
	return raw, errors.Join(readErr, file.Close())
}

func sameDirectory(root *os.Root, expected os.FileInfo) error {
	actual, err := root.Stat(".")
	if err != nil {
		return err
	}
	if !actual.IsDir() || !os.SameFile(expected, actual) {
		return fmt.Errorf("read %s: directory changed while opening", Path)
	}
	return nil
}
