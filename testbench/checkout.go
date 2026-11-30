package testbench

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

func linkDirectory(target, link string) error {
	return makeDirectoryLink(target, link, runtime.GOOS, os.Symlink, junction)
}

func makeDirectoryLink(target, link, platform string, symlink, junction func(string, string) error) error {
	if err := symlink(target, link); err != nil {
		if platform != "windows" {
			return err
		}
		if fallback := junction(target, link); fallback != nil {
			return fmt.Errorf("link %s to %s: symlink: %v; directory junction: %w", link, target, err, fallback)
		}
	}
	return nil
}

func resolveCheckout(dir string) (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err == nil {
		return resolved, nil
	}
	if !os.IsNotExist(err) {
		return "", err
	}
	hint := "pass the path to a local package checkout"
	if _, e := os.Stat(filepath.Join(cwd, "module.json")); e == nil {
		hint = "use . for the package in this directory"
	}
	if filepath.Base(dir) == dir && dir != "." && dir != ".." {
		sibling := filepath.Join("..", dir)
		if _, e := os.Stat(filepath.Join(sibling, "module.json")); e == nil {
			hint = "use " + sibling + " for the sibling checkout"
		}
	}
	return "", fmt.Errorf("package path %q does not exist relative to %s (%s): %s: %w", dir, cwd, abs, hint, err)
}
