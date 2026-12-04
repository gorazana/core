package moduleops

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
)

// Both Prune's explicit undo/close path and the other commands' shared
// rollback must keep the original source and its journal when another
// process takes the original path before rollback can restore it.
func TestModuleRollbackKeepsConflictingSourceRecoverable(t *testing.T) {
	for _, action := range []struct {
		name string
		run  func(*testing.T, string, func()) error
	}{
		{"prune", func(t *testing.T, root string, obstruct func()) error {
			failure := errors.New("verification could not complete")
			report, err := Prune(t.Context(), PruneDeps{
				Root: root,
				Regenerate: func(context.Context, string) error {
					obstruct()
					return failure
				},
			}, PruneOptions{Remove: []string{"journal"}, Apply: true})
			if !errors.Is(err, failure) || report.Applied {
				t.Fatalf("failed prune lost its original cause or reported success: %v", err)
			}
			return err
		}},
		{"remove", func(t *testing.T, root string, obstruct func()) error {
			tools := &fakeTools{failVerify: true, onVerify: func(string) { obstruct() }}
			report, err := Remove(t.Context(), removeDeps(root, tools), RemoveOptions{
				Key: "journal", Data: KeepData, Apply: true, Today: "2026-12-04",
			})
			if report.Applied {
				t.Fatal("failed removal reported success")
			}
			return err
		}},
	} {
		t.Run(action.name, func(t *testing.T) {
			root := newProduct(t, productPath, fixtureModules...)
			before := snapshotTree(t, root)
			const modulePath = "modules/records/journal"
			source := filepath.Join(root, filepath.FromSlash(modulePath))
			original := snapshotTree(t, source)
			const independent = "keep this independently created source\n"
			if err := action.run(t, root, func() {
				writeFile(t, root, modulePath+"/independent.txt", []byte(independent))
			}); err == nil {
				t.Fatal("obstructed rollback succeeded")
			}

			journals, err := catalogue.PendingJournals(root)
			if err != nil || len(journals) != 1 {
				t.Fatalf("incomplete rollback discarded the recovery journal: %v, %v", journals, err)
			}
			raw, err := os.ReadFile(journals[0])
			if err != nil {
				t.Fatal(err)
			}
			var saved journal
			if err := json.Unmarshal(raw, &saved); err != nil {
				t.Fatalf("retained journal is unreadable: %v", err)
			}
			staged := ""
			for _, move := range saved.Renames {
				if move[0] == modulePath {
					staged = filepath.Join(root, filepath.FromSlash(move[1]))
				}
			}
			if staged == "" {
				t.Fatal("retained journal lost the original source's recovery move")
			}
			sameTree(t, original, snapshotTree(t, staged))
			if data, err := os.ReadFile(filepath.Join(source, "independent.txt")); err != nil || string(data) != independent {
				t.Fatalf("rollback changed the independent source: %q, %v", data, err)
			}
			guard := filepath.Join(root, "modules", generatorLock)
			if _, err := os.Lstat(guard); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("incomplete rollback did not release its generator lock: %v", err)
			}
			retained := snapshotTree(t, root)
			for _, recovery := range []struct {
				name string
				run  func(*testing.T) error
			}{
				{"next begin", func(t *testing.T) error {
					session, err := begin(root)
					if session != nil {
						_ = session.close()
						t.Fatal("another session began before the conflict was resolved")
					}
					return err
				}},
				{"ordinary recovery", func(*testing.T) error { _, err := Recover(root, false); return err }},
				{"forced recovery", func(*testing.T) error { _, err := Recover(root, true); return err }},
			} {
				t.Run(recovery.name, func(t *testing.T) {
					if err := recovery.run(t); err == nil {
						t.Fatal("recovery overwrote a still-obstructed source path")
					}
					sameTree(t, retained, snapshotTree(t, root))
					if _, err := os.Lstat(guard); !errors.Is(err, os.ErrNotExist) {
						t.Fatalf("refused recovery retained its generator lock: %v", err)
					}
				})
			}

			// Resolve the obstruction without deleting either version, then
			// let the ordinary recovery restore the original transaction.
			aside := filepath.Join(t.TempDir(), "independent-source")
			if err := os.Rename(source, aside); err != nil {
				t.Fatal(err)
			}
			if notes, err := Recover(root, false); err != nil || len(notes) != 1 {
				t.Fatalf("retained transaction could not be recovered: %v, %v", notes, err)
			}
			sameTree(t, before, snapshotTree(t, root))
			if data, err := os.ReadFile(filepath.Join(aside, "independent.txt")); err != nil || string(data) != independent {
				t.Fatalf("successful recovery changed the preserved independent source: %q, %v", data, err)
			}
			if notes, err := Recover(root, false); err != nil || len(notes) != 0 {
				t.Fatalf("completed recovery left a pending transaction: %v, %v", notes, err)
			}
		})
	}
}
