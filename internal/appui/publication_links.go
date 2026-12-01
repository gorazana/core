package appui

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/gorazana/core/internal/corepublication"
)

type publicationOperations struct {
	rename func(string, string) error
	link   func(string, string, bool) error
	write  func(string, string, []byte, fs.FileMode) error
}

type publicationReplacement struct {
	name, originalTarget, target string
	original                     fs.FileInfo
	originalData, data           []byte
	directory                    bool
	next, saved, nextTarget      string
	prepared                     fs.FileInfo
	moved                        bool
}

type publicationReplacements struct {
	root, destination string
	entries           []publicationReplacement
}

func planPublicationLinks(root, stage string, dirs []string, publishedSources map[string]string) (*publicationReplacements, error) {
	plan := &publicationReplacements{}
	if len(dirs) == 0 {
		return plan, nil
	}
	var err error
	plan.destination, err = filepath.Abs(root)
	if err == nil {
		root, err = canonicalPublicationDestination(plan.destination)
	}
	if err != nil {
		return nil, err
	}
	stage, err = filepath.Abs(stage)
	if err == nil {
		stage, err = canonicalArtifactPath(stage)
	}
	if err != nil {
		return nil, err
	}
	stageInfo, err := os.Stat(stage)
	if err != nil {
		return nil, err
	}
	plan.root = root
	for _, dir := range dirs {
		err := filepath.WalkDir(filepath.Join(stage, filepath.FromSlash(dir)), func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.Type()&(os.ModeSymlink|os.ModeIrregular) == 0 {
				return err
			}
			// Go reports Windows junctions as irregular entries, but Readlink
			// identifies their targets without traversing the dependency tree.
			target, err := os.Readlink(path)
			if err != nil {
				if entry.Type()&os.ModeSymlink == 0 {
					return nil // Another kind of irregular filesystem entry.
				}
				return err
			}
			absolute := target
			if !filepath.IsAbs(absolute) {
				absolute = filepath.Join(filepath.Dir(path), absolute)
			}
			rel, inside, err := publicationStageTarget(stage, stageInfo, absolute)
			if err != nil {
				return err
			}
			name, err := filepath.Rel(stage, path)
			if err != nil {
				return err
			}
			next := filepath.Join(root, rel)
			if inside {
				if !publicationIncludes(dirs, rel) {
					if err := verifyPublicationSourceTarget(root, stage, rel, publishedSources); err != nil {
						return fmt.Errorf("prepared UI link %s refers to unpublished staging source: %w", path, err)
					}
				}
				if !filepath.IsAbs(target) && filepath.Join(root, filepath.Dir(name), target) == next {
					return nil // The relative link already survives the directory move.
				}
			} else {
				if filepath.IsAbs(target) {
					return nil
				}
				// An outer new-app move can change the depth of a relative
				// external link even though neither target is in the app.
				external, err := canonicalArtifactPath(absolute)
				if err != nil {
					return err
				}
				finalDirectory := filepath.Join(root, filepath.Dir(name))
				if resolved, err := canonicalArtifactPath(filepath.Join(finalDirectory, target)); err == nil && resolved == external {
					return nil
				}
				next, err = filepath.Rel(finalDirectory, external)
				if err != nil {
					return err
				}
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			// Windows loads file IDs lazily. Capture this ID before moving its path.
			if !os.SameFile(info, info) {
				return fmt.Errorf("cannot identify prepared UI link %s", path)
			}
			targetInfo, err := os.Stat(path)
			if err != nil {
				return err
			}
			plan.entries = append(plan.entries, publicationReplacement{name: name, originalTarget: target, target: next, original: info, directory: targetInfo.IsDir()})
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("plan prepared UI dependency links: %w", err)
		}
	}
	return plan, nil
}

func verifyPublicationSourceTarget(root, stage, relative string, published map[string]string) error {
	prefix := filepath.ToSlash(relative)
	expected := map[string]string{}
	for name, digest := range published {
		if name == prefix || strings.HasPrefix(name, prefix+"/") {
			expected[name] = digest
		}
	}
	staged := map[string]string{}
	err := filepath.WalkDir(filepath.Join(stage, relative), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		name, err := filepath.Rel(stage, path)
		if err != nil {
			return err
		}
		name = filepath.ToSlash(name)
		data, _, err := readSource(stage, name)
		if err == nil {
			staged[name] = corepublication.Digest(data)
		}
		return err
	})
	if err != nil {
		return err
	}
	if !maps.Equal(expected, staged) {
		return fmt.Errorf("%s differs from the planned application source", relative)
	}
	if len(staged) == 0 {
		_, existing, err := checkedPath(root, prefix)
		if err != nil || existing == nil || !existing.IsDir() {
			return fmt.Errorf("%s is not a published application directory", relative)
		}
	}
	return nil
}

func publicationStageTarget(stage string, stageInfo fs.FileInfo, target string) (string, bool, error) {
	if rel, err := filepath.Rel(stage, target); err == nil && filepath.IsLocal(rel) {
		return rel, true, nil
	}
	// Match an aliased/short-name staging ancestor without following links
	// beneath it: those may deliberately lead through another published link.
	for ancestor := filepath.Dir(target); ; ancestor = filepath.Dir(ancestor) {
		info, err := os.Stat(ancestor)
		if err == nil && os.SameFile(stageInfo, info) {
			rel, err := filepath.Rel(ancestor, target)
			return rel, err == nil && filepath.IsLocal(rel), err
		}
		if filepath.Dir(ancestor) == ancestor {
			break
		}
	}
	resolved, err := canonicalArtifactPath(target)
	if err != nil {
		return "", false, err
	}
	rel, err := filepath.Rel(stage, resolved)
	return rel, err == nil && filepath.IsLocal(rel), nil
}

func canonicalPublicationDestination(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	resolved, err := canonicalArtifactPath(absolute)
	if err == nil || !errors.Is(err, os.ErrNotExist) {
		return resolved, err
	}
	parent, err := canonicalArtifactPath(filepath.Dir(absolute))
	return filepath.Join(parent, filepath.Base(absolute)), err
}

func (plan *publicationReplacements) prepare(backup string, operations publicationOperations) error {
	if len(plan.entries) == 0 {
		return nil
	}
	dir, err := os.MkdirTemp(backup, ".gorazana-ui-links-")
	if err != nil {
		return err
	}
	for i := range plan.entries {
		link := &plan.entries[i]
		link.next, link.saved = filepath.Join(dir, fmt.Sprintf("%d.next", i)), filepath.Join(dir, fmt.Sprintf("%d.original", i))
		if link.target != "" {
			err = operations.link(link.target, link.next, link.directory)
		} else {
			err = operations.write(dir, filepath.Base(link.next), link.data, link.original.Mode().Perm())
		}
		if err != nil {
			return fmt.Errorf("prepare relocated UI artifact %s: %w", link.name, err)
		}
		link.prepared, err = os.Lstat(link.next)
		if err != nil {
			return err
		}
		if !os.SameFile(link.prepared, link.prepared) {
			return fmt.Errorf("cannot identify relocated UI link %s", link.name)
		}
		if link.target != "" {
			link.nextTarget, err = os.Readlink(link.next)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func (plan *publicationReplacements) apply(rename func(string, string) error) error {
	for i := range plan.entries {
		link := &plan.entries[i]
		path := filepath.Join(plan.root, link.name)
		if err := checkPublicationReplacement(path, link.original, link.originalTarget, link.originalData); err != nil {
			return err
		}
		if err := rename(path, link.saved); err != nil {
			return err
		}
		link.moved = true
		if err := rename(link.next, path); err != nil {
			return err
		}
	}
	return nil
}

func (plan *publicationReplacements) restore(rename func(string, string) error) error {
	var failures []error
	for i := len(plan.entries) - 1; i >= 0; i-- {
		link := &plan.entries[i]
		if !link.moved {
			continue
		}
		path := filepath.Join(plan.root, link.name)
		err := checkPublicationReplacement(path, link.prepared, link.nextTarget, link.data)
		if err == nil {
			err = rename(path, link.next)
		}
		if err == nil || errors.Is(err, os.ErrNotExist) {
			err = rename(link.saved, path)
		}
		if err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func checkPublicationReplacement(path string, expected fs.FileInfo, target string, data []byte) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !os.SameFile(expected, info) || expected.Mode() != info.Mode() {
		return fmt.Errorf("UI artifact changed during publication: %s", path)
	}
	if target != "" {
		got, err := os.Readlink(path)
		if err != nil || got != target {
			return fmt.Errorf("UI link changed during publication: %s", path)
		}
	} else {
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, data) {
			return fmt.Errorf("UI metadata changed during publication: %s", path)
		}
	}
	return nil
}
