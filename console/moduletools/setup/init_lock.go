package setup

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	modulecatalogue "github.com/gorazana/core/console/moduletools/catalogue"
)

const initModuleLockFilename = "modules.lock.json"

type initModuleLock struct {
	document modulecatalogue.Lock
	original []byte
	mode     os.FileMode
}

// Old products may have no lock. A present lock must be a valid regular file,
// including when Git's tracked-file rewrite would otherwise skip it.
func loadInitModuleLock(root string) (*initModuleLock, error) {
	filename := filepath.Join(root, initModuleLockFilename)
	info, err := os.Lstat(filename)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("must be a regular file; symlinks are not allowed")
	}
	raw, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}
	document, err := modulecatalogue.DecodeLock(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	return &initModuleLock{document: document, original: raw, mode: info.Mode().Perm()}, nil
}

func (l *initModuleLock) planRename(modulePath string, changes []*plannedRewrite, source modulecatalogue.LockSource) (*plannedRewrite, error) {
	changed := l.document.ModulePath != modulePath
	if changed && source != (modulecatalogue.LockSource{}) && source != l.document.Source {
		// The product records the starter revision it was created from:
		// module:add fetches its catalogue from there.
		l.document.Source = source
	}
	l.document.ModulePath = modulePath
	byPath := make(map[string]*plannedRewrite, len(changes))
	for _, change := range changes {
		byPath[change.relative] = change
	}
	for key, installed := range l.document.Modules {
		for relative, baseline := range installed.Files {
			filename := filepath.ToSlash(filepath.Join("modules", installed.Group, key, filepath.FromSlash(relative)))
			change := byPath[filename]
			if change == nil || initModuleFileHash(change.original) != baseline {
				continue
			}
			// Only a known rewrite of pristine bytes advances the baseline.
			// Customized, deleted and unchanged files keep their recorded hashes.
			installed.Files[relative] = initModuleFileHash(change.content)
			changed = true
		}
		l.document.Modules[key] = installed
	}
	if !changed {
		return nil, nil
	}
	if err := l.document.Validate(); err != nil {
		return nil, err
	}
	content, err := json.MarshalIndent(l.document, "", "  ")
	if err != nil {
		return nil, err
	}
	content = append(content, '\n')
	return &plannedRewrite{relative: initModuleLockFilename, original: l.original, content: content, mode: l.mode}, nil
}

func initModuleFileHash(content []byte) string {
	return fmt.Sprintf("sha256:%x", sha256.Sum256(content))
}

// starterSource is the starter revision a checkout is at, as the product's
// catalogue source: the origin URL (without credentials; the recorded URL
// when there is none), the release tag at HEAD or else the commit, and the
// commit. It is zero when HEAD holds no catalogue/catalogue.json (nothing to
// fetch modules from) or the checkout is not a Git repository.
func starterSource(root string, recorded modulecatalogue.LockSource) modulecatalogue.LockSource {
	git := func(args ...string) (string, bool) {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		output, err := cmd.Output()
		return strings.TrimSpace(string(output)), err == nil
	}
	if _, ok := git("cat-file", "-e", "HEAD:"+modulecatalogue.IndexFile); !ok {
		return modulecatalogue.LockSource{}
	}
	commit, ok := git("rev-parse", "HEAD")
	if !ok {
		return modulecatalogue.LockSource{}
	}
	ref := commit
	if tag, ok := git("describe", "--exact-match", "--tags", "HEAD"); ok && tag != "" {
		ref = tag
	}
	location := recorded.URL
	if origin, ok := git("remote", "get-url", "origin"); ok && origin != "" {
		location = origin
		if parsed, err := url.Parse(origin); err == nil && parsed.User != nil {
			parsed.User = nil
			location = parsed.String()
		}
	}
	if location == "" {
		return modulecatalogue.LockSource{}
	}
	return modulecatalogue.LockSource{URL: location, Ref: ref, Commit: commit}
}
