package moduleops

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// module:update merges three trees file by file: the installed baseline,
// the local tree and the upstream version, each as module:add renders it at
// the module's place. A file only one side changed takes that side; a file
// both sides changed is merged line by line (git merge-file); anything else
// both sides changed is a conflict. Local edits are never overwritten: a
// conflict refuses the update unless the operator asked for markers.

// Merge outcomes, per file.
const (
	mergeKeep     = "keep"     // changed locally only: the local edit stays
	mergeUpdate   = "update"   // changed upstream only: the upstream file replaces an unedited one
	mergeAdd      = "add"      // new upstream
	mergeDelete   = "delete"   // deleted upstream, unedited locally
	mergeSame     = "same"     // both sides made the same change
	mergeMerged   = "merge"    // both changed different lines: merged
	mergeConflict = "conflict" // both changed the same lines, or one deleted what the other changed
)

// Conflict marker labels; module:update --continue looks for them.
const (
	markerLocal    = "<<<<<<< local"
	markerUpstream = ">>>>>>> upstream"
	// sidecarSuffix holds the upstream version of a file that cannot carry
	// markers (binary, or deleted on one side).
	sidecarSuffix = ".upstream"
)

// fileMerge is the outcome for one file. data and mode are what the file
// becomes (remove: it is deleted); for a conflict, data holds the file with
// markers (text) or the local file, and sidecar the upstream file.
type fileMerge struct {
	Path    string `json:"path"`
	Action  string `json:"action"`
	Reason  string `json:"reason,omitempty"`
	data    []byte
	mode    os.FileMode
	remove  bool
	write   bool
	sidecar []byte
}

// textMerger merges one text file: conflicts is true when the result holds
// markers.
type textMerger func(ctx context.Context, base, local, upstream []byte, labels [3]string) (merged []byte, conflicts bool, err error)

// mergeTrees decides every file in the union of the three trees, in path
// order. Files no side changed are left out.
func mergeTrees(ctx context.Context, base, local, upstream map[string]treeFile, merge textMerger, labels [3]string) ([]fileMerge, error) {
	paths := map[string]bool{}
	for _, tree := range []map[string]treeFile{base, local, upstream} {
		for name := range tree {
			paths[name] = true
		}
	}
	var out []fileMerge
	for _, name := range slices.Sorted(maps.Keys(paths)) {
		b, inBase := base[name]
		l, inLocal := local[name]
		u, inUpstream := upstream[name]
		same := func(x treeFile, xok bool, y treeFile, yok bool) bool {
			return xok == yok && (!xok || bytes.Equal(x.data, y.data))
		}
		switch {
		case same(l, inLocal, u, inUpstream):
			if !same(l, inLocal, b, inBase) {
				out = append(out, fileMerge{Path: name, Action: mergeSame})
			}
		case same(b, inBase, l, inLocal):
			switch {
			case !inUpstream:
				out = append(out, fileMerge{Path: name, Action: mergeDelete, remove: true, write: true})
			case !inLocal:
				out = append(out, fileMerge{Path: name, Action: mergeAdd, data: u.data, mode: u.mode, write: true})
			default:
				out = append(out, fileMerge{Path: name, Action: mergeUpdate, data: u.data, mode: u.mode, write: true})
			}
		case same(b, inBase, u, inUpstream):
			out = append(out, fileMerge{Path: name, Action: mergeKeep})
		case inLocal && inUpstream && !binary(b.data) && !binary(l.data) && !binary(u.data):
			// Both changed (or both added) a text file: merge the lines.
			merged, conflicts, err := merge(ctx, b.data, l.data, u.data, labels)
			if err != nil {
				return nil, fmt.Errorf("merge %s: %w", name, err)
			}
			if conflicts {
				reason := "both sides changed the same lines"
				if !inBase {
					reason = "both sides added this file with different content"
				}
				out = append(out, fileMerge{Path: name, Action: mergeConflict, Reason: reason, data: merged, mode: l.mode, write: true})
				continue
			}
			out = append(out, fileMerge{Path: name, Action: mergeMerged, data: merged, mode: l.mode, write: true})
		default:
			conflict := fileMerge{Path: name, Action: mergeConflict}
			switch {
			case !inLocal:
				conflict.Reason = "deleted locally, changed upstream"
				conflict.sidecar = u.data
			case !inUpstream:
				conflict.Reason = "changed locally, deleted upstream"
			default:
				conflict.Reason = "a binary file changed on both sides"
				conflict.sidecar = u.data
			}
			out = append(out, conflict)
		}
	}
	return out, nil
}

func binary(data []byte) bool {
	return bytes.IndexByte(data, 0) >= 0
}

// conflicts lists the paths of conflicting files.
func conflicts(merges []fileMerge) []string {
	var out []string
	for _, item := range merges {
		if item.Action == mergeConflict {
			out = append(out, item.Path)
		}
	}
	return out
}

// gitMerge merges with git merge-file (diff3 style), the merge Git itself
// uses, without reading any Git configuration.
func gitMerge(ctx context.Context, base, local, upstream []byte, labels [3]string) ([]byte, bool, error) {
	dir, err := os.MkdirTemp("", "module-merge-")
	if err != nil {
		return nil, false, err
	}
	defer os.RemoveAll(dir)
	names := [3]string{"local", "base", "upstream"}
	for index, data := range [][]byte{local, base, upstream} {
		if err := os.WriteFile(filepath.Join(dir, names[index]), data, 0o600); err != nil {
			return nil, false, err
		}
	}
	cmd := exec.CommandContext(ctx, "git", "merge-file", "-p", "--diff3",
		"-L", labels[0], "-L", labels[1], "-L", labels[2], names[0], names[1], names[2])
	cmd.Dir = dir
	cmd.Env = gitEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return stdout.Bytes(), false, nil
	case errors.As(err, &exit) && exit.ExitCode() > 0 && exit.ExitCode() < 128:
		// The exit status counts the conflicts.
		return stdout.Bytes(), true, nil
	default:
		return nil, false, fmt.Errorf("git merge-file: %w\n%s", err, strings.TrimSpace(stderr.String()))
	}
}

// gitEnv runs Git without the user's or system configuration, so merges and
// diffs read the same everywhere.
func gitEnv() []string {
	return append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
}

// unresolved lists the files of a pending update that still hold conflict
// markers or an upstream sidecar.
func unresolved(moduleDir string, files []string) ([]string, error) {
	var out []string
	for _, name := range files {
		filename := filepath.Join(moduleDir, filepath.FromSlash(name))
		if _, err := os.Lstat(filename + sidecarSuffix); err == nil {
			out = append(out, name+sidecarSuffix+" (delete it once "+name+" is resolved)")
		}
		data, err := os.ReadFile(filename)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, markerLocal) || strings.HasPrefix(line, markerUpstream) {
				out = append(out, name+" (conflict markers)")
				break
			}
		}
	}
	return out, nil
}

// folderClashes turns into a conflict every file the merge would write where
// a folder of the same name keeps files (upstream turned a folder into a
// file, but local files stay in it), or below a file that stays (upstream
// turned a file into a folder the product still has as a file).
func folderClashes(local map[string]treeFile, merges []fileMerge) []fileMerge {
	final := map[string]bool{}
	for name := range local {
		final[name] = true
	}
	for _, item := range merges {
		switch {
		case !item.write:
		case item.remove:
			delete(final, item.Path)
		default:
			final[item.Path] = true
		}
	}
	out := slices.Clone(merges)
	for index, item := range out {
		if !item.write || item.remove {
			continue
		}
		reason, sidecar := "", item.data
		for name := range final {
			if strings.HasPrefix(name, item.Path+"/") {
				reason = "upstream turns the folder " + item.Path + " into a file, but " + name + " stays in it"
				break
			}
		}
		for parent := path.Dir(item.Path); reason == "" && parent != "."; parent = path.Dir(parent) {
			if final[parent] {
				reason, sidecar = "upstream adds "+item.Path+" below "+parent+", which stays a file here", nil
			}
		}
		if reason != "" {
			out[index] = fileMerge{Path: item.Path, Action: mergeConflict, Reason: reason, sidecar: sidecar}
		}
	}
	return out
}
