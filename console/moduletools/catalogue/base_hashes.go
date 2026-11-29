package catalogue

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// Base modules come with the starter, so in the starter repository their
// lock baseline is simply their current source: every file Git tracks or
// would track (untracked files not ignored) in the module folder, without
// *.generated.ts files. tygo's resources/js/types/generated.ts is source and
// is hashed: run npm run types before lock:base. Line endings count as LF. A product records those hashes at starter:init and
// module:status then shows what the product changed in a base module before
// it takes a newer starter. `go run ./tools/modules lock:base` refreshes them
// and the architecture tests (starter only) check them.

// BaseSourceFiles lists a module folder's source files as Git sees them.
func BaseSourceFiles(root, folder string) ([]string, error) {
	cmd := exec.Command("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", folder)
	cmd.Dir = root
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-files %s: %w", folder, err)
	}
	var files []string
	for _, name := range strings.Split(string(output), "\x00") {
		if name == "" {
			continue
		}
		relative := strings.TrimPrefix(name, folder+"/")
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(name))); err != nil {
			continue // deleted in the working tree, not yet staged
		}
		if !generatedTypeScript(relative) {
			files = append(files, relative)
		}
	}
	slices.Sort(files)
	return slices.Compact(files), nil
}

// BaseHashes returns the current hashes of every base module in the lock.
func BaseHashes(root string, lock Lock) (map[string]map[string]string, error) {
	out := map[string]map[string]string{}
	for _, key := range slices.Sorted(maps.Keys(lock.Modules)) {
		item := lock.Modules[key]
		if item.Origin != "base" {
			continue
		}
		folder := ModulePath(key, item)
		files, err := BaseSourceFiles(root, folder)
		if err != nil {
			return nil, err
		}
		hashes, err := HashFiles(filepath.Join(root, filepath.FromSlash(folder)), files)
		if err != nil {
			return nil, err
		}
		// A checkout with CRLF working files (core.autocrlf on Windows)
		// records and checks the LF content Git stores.
		for name := range hashes {
			data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(folder), filepath.FromSlash(name)))
			if err != nil {
				return nil, err
			}
			if !bytes.Contains(data, []byte{0}) && bytes.Contains(data, []byte("\r\n")) {
				hashes[name] = fmt.Sprintf("sha256:%x", sha256.Sum256(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))))
			}
		}
		out[key] = hashes
	}
	return out, nil
}

// StaleBaseModules lists the base modules whose recorded hashes differ from
// their current source.
func StaleBaseModules(root string) ([]string, error) {
	lock, err := readLockFile(root)
	if err != nil {
		return nil, err
	}
	current, err := BaseHashes(root, lock)
	if err != nil {
		return nil, err
	}
	var stale []string
	for _, key := range slices.Sorted(maps.Keys(current)) {
		if !maps.Equal(current[key], lock.Modules[key].Files) {
			stale = append(stale, key)
		}
	}
	return stale, nil
}

// RefreshBaseHashes records the current source hashes of the base modules
// in modules.lock.json and returns the modules that changed. For the starter
// repository only: in a product, the recorded hashes are the starter's code
// the product was created from.
func RefreshBaseHashes(root string) ([]string, error) {
	if info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(IndexFile))); err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("lock:base is for the starter repository (it has %s): a product's base module hashes are the starter code it was created from", IndexFile)
	}
	lock, err := readLockFile(root)
	if err != nil {
		return nil, err
	}
	current, err := BaseHashes(root, lock)
	if err != nil {
		return nil, err
	}
	var changed []string
	for _, key := range slices.Sorted(maps.Keys(current)) {
		item := lock.Modules[key]
		if maps.Equal(current[key], item.Files) {
			continue
		}
		item.Files = current[key]
		lock.Modules[key] = item
		changed = append(changed, key)
	}
	if len(changed) == 0 {
		return nil, nil
	}
	if err := lock.Validate(); err != nil {
		return nil, err
	}
	encoded, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return nil, err
	}
	filename := filepath.Join(root, "modules.lock.json")
	info, err := os.Stat(filename)
	if err != nil {
		return nil, err
	}
	return changed, writeFileAtomic(filename, append(encoded, '\n'), info.Mode().Perm())
}

func readLockFile(root string) (Lock, error) {
	raw, err := os.ReadFile(filepath.Join(root, "modules.lock.json"))
	if err != nil {
		return Lock{}, err
	}
	lock, err := DecodeLock(bytes.NewReader(raw))
	if err != nil {
		return Lock{}, fmt.Errorf("modules.lock.json: %w", err)
	}
	return lock, nil
}
