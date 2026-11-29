package setup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// recordFile is where the record of one starter:init run lives, from just
// before the rename to its end: inside the Git directory, so it is never
// part of the working tree, never seen by the clean-tree check and never
// touched by an undo.
func recordFile(root string) string {
	out, err := gitOut(context.Background(), root, "rev-parse", "--git-path", "starter-init-run.json")
	name := strings.TrimSpace(string(out))
	if err != nil || name == "" {
		return filepath.Join(root, ".git", "starter-init-run.json")
	}
	if !filepath.IsAbs(name) {
		name = filepath.Join(root, name)
	}
	return name
}

// RunRecord binds a run's module plan to that run: the module path before
// and after the rename and the Git HEAD it started from. Untracked lists the
// untracked, non-ignored files that existed before the rename, which an
// undo never deletes. Plan is nil when the module step changes nothing.
type RunRecord struct {
	OldModule string      `json:"oldModule"`
	NewModule string      `json:"newModule"`
	Head      string      `json:"head"`
	Untracked []string    `json:"untracked"`
	Plan      *ModulePlan `json:"plan,omitempty"`
}

func gitOut(ctx context.Context, root string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return out, nil
}

// untracked lists untracked, non-ignored files, whatever the user's Git
// configuration says about showing them.
func untracked(ctx context.Context, root string) ([]string, error) {
	out, err := gitOut(ctx, root, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	var files []string
	for _, name := range bytes.Split(out, []byte{0}) {
		if len(name) > 0 {
			files = append(files, string(name))
		}
	}
	slices.Sort(files)
	return files, nil
}

func head(ctx context.Context, root string) string {
	out, err := gitOut(ctx, root, "rev-parse", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// SaveRun records the run before the rename. Database values are not
// recorded: they may hold secrets.
func SaveRun(root, oldModule, newModule string, plan *ModulePlan) error {
	ctx := context.Background()
	files, err := untracked(ctx, root)
	if err != nil {
		return err
	}
	record := RunRecord{OldModule: oldModule, NewModule: newModule, Head: head(ctx, root), Untracked: files}
	if plan != nil && plan.Changes() {
		copied := *plan
		copied.DBValues = nil
		record.Plan = &copied
	}
	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	file := recordFile(root)
	return writeFileAtomic(file, append(data, '\n'), 0o600)
}

func readRun(root string) (*RunRecord, error) {
	data, err := os.ReadFile(recordFile(root))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var record RunRecord
	if err := json.Unmarshal(data, &record); err != nil {
		return nil, nil // unreadable: treated as absent and replaced
	}
	return &record, nil
}

// LoadIntent returns the module plan of a run that stopped after its
// rename, or nil. A record that does not belong to this tree (another
// module path, or another HEAD: the user reset or committed since) is
// deleted, never applied.
func LoadIntent(root string) (*ModulePlan, error) {
	record, err := readRun(root)
	if err != nil || record == nil {
		return nil, err
	}
	current, _ := CurrentModule(root)
	if record.Plan == nil || record.NewModule == "" || record.NewModule != current || record.OldModule == current ||
		record.Head == "" || record.Head != head(context.Background(), root) {
		return nil, ClearIntent(root)
	}
	return record.Plan, nil
}

// ClearIntent removes the run record.
func ClearIntent(root string) error {
	err := os.Remove(recordFile(root))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// RestoreFromGit undoes this run's rename and cleanup: tracked files go
// back to HEAD (the tree was clean when the rename started), and only
// untracked files that the run created are removed. Files that were
// untracked before the run (the record's list) are never touched; without
// a record nothing untracked is removed.
func RestoreFromGit(ctx context.Context, root string) error {
	record, err := readRun(root)
	if err != nil {
		return err
	}
	if _, err := gitOut(ctx, root, "reset", "--hard", "-q", "HEAD"); err != nil {
		return err
	}
	if record == nil {
		return nil
	}
	now, err := untracked(ctx, root)
	if err != nil {
		return err
	}
	for _, name := range now {
		if slices.Contains(record.Untracked, name) {
			continue
		}
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		// Remove directories the run created and left empty.
		for dir := filepath.Dir(file); dir != root && strings.HasPrefix(dir, root); dir = filepath.Dir(dir) {
			if os.Remove(dir) != nil {
				break
			}
		}
	}
	return nil
}

func writeFileAtomic(file string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(file), ".intent-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), file)
}
