package setup

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"

	modulecatalogue "github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/module"
)

// This file removes what only the starter needs (its plan history, examples
// and load tooling) from a new product. The list is starter-only.txt; kept
// Markdown marks starter-only prose with block markers that are removed too.

//go:embed starter-only.txt
var starterOnlyManifest string

// Markers around starter-only lines in kept Markdown files. Each stands on a
// line of its own; the lines between them and the markers are removed.
const (
	StarterOnlyBegin = "<!-- starter-only -->"
	StarterOnlyEnd   = "<!-- /starter-only -->"
)

// StarterPath is one manifest entry.
type StarterPath struct {
	Path   string // relative, slash-separated; a trailing slash marks a directory
	Reason string
}

// CleanupReport lists what the cleanup removes (or removed) and which kept
// Markdown files lose starter-only blocks, relative to the root.
type CleanupReport struct {
	Removed []string
	Edited  []string
}

// Empty reports whether there is nothing to do.
func (r CleanupReport) Empty() bool { return len(r.Removed) == 0 && len(r.Edited) == 0 }

// StarterOnly returns the validated manifest.
func StarterOnly() ([]StarterPath, error) { return parseManifest(starterOnlyManifest) }

func starterPaths(root string) ([]StarterPath, error) {
	entries, err := StarterOnly()
	if err != nil {
		return nil, err
	}
	dirs, err := module.Directories(root)
	if err != nil {
		return nil, err
	}
	var generators []string
	for _, dir := range dirs {
		name, err := filepath.Rel(root, filepath.Join(dir, "tests/loadtest"))
		if err != nil {
			return nil, err
		}
		generators = append(generators, filepath.ToSlash(name)+"/")
	}
	sort.Strings(generators)
	for _, generator := range generators {
		entries = append(entries, StarterPath{Path: generator, Reason: "Starter-only synthetic load-test generator"})
	}
	return entries, nil
}

// PlanCleanup reports what Cleanup would remove and edit, without writing.
func PlanCleanup(root string) (CleanupReport, error) {
	entries, err := starterPaths(root)
	if err != nil {
		return CleanupReport{}, err
	}
	return cleanup(root, entries, false)
}

// Cleanup removes the starter-only paths that exist under root and strips
// starter-only blocks from tracked Markdown files. It is idempotent, never
// leaves root and never follows a symbolic link.
func Cleanup(root string) (CleanupReport, error) {
	entries, err := starterPaths(root)
	if err != nil {
		return CleanupReport{}, err
	}
	return cleanup(root, entries, true)
}

func parseManifest(manifest string) ([]StarterPath, error) {
	var entries []StarterPath
	for i, line := range strings.Split(manifest, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		entry := StarterPath{Path: fields[0], Reason: strings.Join(fields[1:], " ")}
		if entry.Reason == "" {
			return nil, fmt.Errorf("starter-only manifest line %d: %s has no reason", i+1, entry.Path)
		}
		if err := validEntry(entry.Path); err != nil {
			return nil, fmt.Errorf("starter-only manifest line %d: %w", i+1, err)
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// validEntry accepts only a clean relative path below the root.
func validEntry(p string) error {
	trimmed := strings.TrimSuffix(p, "/")
	switch {
	case trimmed == "" || trimmed == ".":
		return fmt.Errorf("%q names the repository root", p)
	case strings.Contains(p, `\`) || path.IsAbs(p) || filepath.IsAbs(p) || filepath.VolumeName(p) != "":
		return fmt.Errorf("%q is not a relative slash-separated path", p)
	case path.Clean(trimmed) != trimmed:
		return fmt.Errorf("%q is not a clean path", p)
	}
	for _, segment := range strings.Split(trimmed, "/") {
		if segment == ".." || segment == "." {
			return fmt.Errorf("%q leaves the repository", p)
		}
	}
	return nil
}

// locate returns the entry's absolute path, or "" when it does not exist. It
// refuses an entry whose parent directories pass through a symbolic link, so
// a removal can never reach outside root.
func locate(root, rel string) (string, error) {
	if err := validEntry(rel); err != nil {
		return "", err
	}
	segments := strings.Split(strings.TrimSuffix(rel, "/"), "/")
	current := root
	for i, segment := range segments {
		current = filepath.Join(current, segment)
		info, err := os.Lstat(current)
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		last := i == len(segments)-1
		if !last && info.Mode()&fs.ModeSymlink != 0 {
			return "", fmt.Errorf("%s: %s is a symbolic link; refusing to remove through it", rel, path.Join(segments[:i+1]...))
		}
		if !last && !info.IsDir() {
			return "", nil
		}
	}
	return current, nil
}

func cleanup(root string, entries []StarterPath, write bool) (CleanupReport, error) {
	var report CleanupReport
	for _, entry := range entries {
		full, err := locate(root, entry.Path)
		if err != nil {
			return report, err
		}
		if full == "" {
			continue
		}
		report.Removed = append(report.Removed, entry.Path)
		if !write {
			continue
		}
		info, err := os.Lstat(full)
		if err != nil {
			return report, err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			err = os.Remove(full) // the link only, never its target
		} else {
			err = os.RemoveAll(full)
		}
		if err != nil {
			return report, fmt.Errorf("remove %s: %w", entry.Path, err)
		}
		removeEmptyParents(root, filepath.Dir(full))
	}
	stripped := map[string][2][]byte{}
	files, err := markdownFiles(root)
	if err != nil {
		return report, err
	}
	for _, rel := range files {
		if underAny(rel, entries) {
			continue
		}
		full := filepath.Join(root, filepath.FromSlash(rel))
		info, err := os.Lstat(full)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		original, err := os.ReadFile(full)
		if err != nil {
			return report, err
		}
		text, err := StripStarterBlocks(string(original))
		if err != nil {
			return report, fmt.Errorf("%s: %w", rel, err)
		}
		if text == string(original) {
			continue
		}
		report.Edited = append(report.Edited, rel)
		if write {
			if err := os.WriteFile(full, []byte(text), info.Mode().Perm()); err != nil {
				return report, err
			}
			stripped[rel] = [2][]byte{original, []byte(text)}
		}
	}
	if write && len(report.Removed)+len(stripped) > 0 {
		if err := updateLockAfterCleanup(root, entries, stripped); err != nil {
			return report, err
		}
	}
	return report, nil
}

// removeEmptyParents removes directories left empty by a removal, up to but
// not including root.
func removeEmptyParents(root, dir string) {
	for {
		rel, err := filepath.Rel(root, dir)
		if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
			return
		}
		if os.Remove(dir) != nil { // fails unless empty
			return
		}
		dir = filepath.Dir(dir)
	}
}

func underAny(rel string, entries []StarterPath) bool {
	for _, e := range entries {
		p := strings.TrimSuffix(e.Path, "/")
		if rel == p || strings.HasPrefix(rel, p+"/") {
			return true
		}
	}
	return false
}

// markdownFiles lists tracked Markdown files.
func markdownFiles(root string) ([]string, error) {
	cmd := exec.Command("git", "ls-files", "-z", "--", "*.md")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-files: %w", err)
	}
	var files []string
	for _, f := range strings.Split(string(out), "\x00") {
		if f != "" && !strings.HasPrefix(f, "node_modules/") {
			files = append(files, filepath.ToSlash(f))
		}
	}
	return files, nil
}

// StripStarterBlocks removes every starter-only block, markers included. A
// marker counts only on a line of its own (so documents can quote one). A
// blank line left doubled by the removal is dropped. Unbalanced or nested
// markers are an error, so a typo never removes the rest of a file.
func StripStarterBlocks(s string) (string, error) {
	if !strings.Contains(s, StarterOnlyBegin) && !strings.Contains(s, StarterOnlyEnd) {
		return s, nil
	}
	lines := strings.SplitAfter(s, "\n")
	var out []string
	inside, start := false, 0
	for i, line := range lines {
		marker := strings.TrimSpace(line)
		switch {
		case marker == StarterOnlyBegin:
			if inside {
				return s, fmt.Errorf("line %d: nested %s (opened on line %d)", i+1, StarterOnlyBegin, start+1)
			}
			inside, start = true, i
		case marker == StarterOnlyEnd:
			if !inside {
				return s, fmt.Errorf("line %d: %s without %s", i+1, StarterOnlyEnd, StarterOnlyBegin)
			}
			inside = false
			if next := i + 1; next < len(lines) && strings.TrimSpace(lines[next]) == "" &&
				(len(out) == 0 || strings.TrimSpace(out[len(out)-1]) == "") {
				lines[next] = "" // drop the blank line the block was separated by
			}
		case !inside:
			out = append(out, line)
		}
	}
	if inside {
		return s, fmt.Errorf("line %d: %s is never closed", start+1, StarterOnlyBegin)
	}
	return strings.Join(out, ""), nil
}

// updateLockAfterCleanup keeps the installed modules' recorded baselines
// true to the product. Removed paths (a module's load-test generator, which
// module:add copied while the starter's load-test tool was still there) are
// dropped: the product does not have them, and module:add, module:diff and
// module:update render a module without them where that tool is absent. A
// base module's Markdown that lost its starter-only passages advances to the
// stripped content when it was pristine (base modules are never re-rendered;
// a catalogue module's baseline stays its rendered source, so the stripped
// file shows as a local change there).
func updateLockAfterCleanup(root string, entries []StarterPath, stripped map[string][2][]byte) error {
	filename := filepath.Join(root, "modules.lock.json")
	info, err := os.Lstat(filename)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("refusing modules.lock.json: not a regular file")
	}
	raw, err := os.ReadFile(filename)
	if err != nil {
		return err
	}
	lock, err := modulecatalogue.DecodeLock(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("modules.lock.json: %w", err)
	}
	changed := false
	for key, item := range lock.Modules {
		folder := modulecatalogue.ModulePath(key, item)
		for name, hash := range item.Files {
			if underAny(folder+"/"+name, entries) {
				delete(item.Files, name)
				changed = true
				continue
			}
			edit, ok := stripped[folder+"/"+name]
			if ok && item.Origin == "base" && hash == initModuleFileHash(edit[0]) {
				item.Files[name] = initModuleFileHash(edit[1])
				changed = true
			}
		}
	}
	if !changed {
		return nil
	}
	if err := lock.Validate(); err != nil {
		return fmt.Errorf("modules.lock.json after the cleanup: %w", err)
	}
	encoded, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filename, append(encoded, '\n'), info.Mode().Perm())
}
