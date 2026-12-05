package moduleops

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gorazana/core/kernel/errs"
)

func TestPrunePreservesPrivateCallbackCausesAndMetadata(t *testing.T) {
	classified := errs.New(errs.Unavailable, "test.prune.retry", "retry verification")
	classified.Params = map[string]string{"operation": "verify"}
	classified.Fields = []errs.Field{{Path: "source", Code: "busy", Message: "source.busy"}}
	classified.After = time.Second
	for _, tc := range []struct {
		name  string
		cause error
		kind  errs.Kind
		code  string
	}{
		{"plain", errors.New("private-prune-value"), errs.Internal, "core.module.prune_verification"},
		{"structured", fmt.Errorf("private-prune-value: %w", classified), errs.Unavailable, classified.Code},
		{"deadline", fmt.Errorf("private-prune-value: %w", context.DeadlineExceeded), errs.Timeout, "core.module.prune_verification"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := newProduct(t, productPath, fixtureModules...)
			before := snapshotTree(t, root)
			var calls []string
			report, err := Prune(t.Context(), pruneDeps(root, &calls, tc.cause), PruneOptions{Remove: []string{"journal"}, Apply: true})
			typed, ok := err.(*errs.Error)
			if !ok || typed.Kind != tc.kind || typed.Code != tc.code || !errors.Is(err, tc.cause) || report.Applied {
				t.Fatalf("callback failure lost classification/cause: %#v, %v", report, err)
			}
			if strings.Contains(err.Error(), "private-prune-value") || !strings.Contains(err.Error(), "verification failed") || !strings.Contains(err.Error(), "changes were rolled back") {
				t.Fatalf("unsafe or missing rollback diagnostic: %v", err)
			}
			if tc.name == "structured" && (!errors.Is(err, classified) || !reflect.DeepEqual(typed.Params, classified.Params) || !reflect.DeepEqual(typed.Fields, classified.Fields) || typed.After != classified.After || !strings.Contains(typed.Message, classified.Message)) {
				t.Fatalf("callback metadata was lost: %#v", typed)
			}
			sameTree(t, before, snapshotTree(t, root))
		})
	}
}

func TestPruneReportsIncompleteRollbackWithoutExposingCause(t *testing.T) {
	root := newProduct(t, productPath, fixtureModules...)
	cause := errors.New("private-prune-value")
	const obstruction = "keep this independently created file"
	deps := PruneDeps{
		Root: root,
		Regenerate: func(context.Context, string) error {
			// Prune moved this module into its stage. An independent change
			// now owns the original path; recovery must not overwrite it.
			name := filepath.Join(root, "modules", "records", "journal")
			if err := os.MkdirAll(name, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(name, "keep.txt"), []byte(obstruction), 0o600); err != nil {
				t.Fatal(err)
			}
			return cause
		},
	}
	report, err := Prune(t.Context(), deps, PruneOptions{Remove: []string{"journal"}, Apply: true})
	typed, ok := err.(*errs.Error)
	if !ok || typed.Kind != errs.Internal || typed.Code != "core.module.prune_failed" || !errors.Is(err, cause) || report.Applied {
		t.Fatalf("failed recovery lost typed/cause evidence: %v", err)
	}
	if !strings.Contains(err.Error(), "rollback could not complete") || strings.Contains(err.Error(), "changes were rolled back") || strings.Contains(err.Error(), "private-prune-value") {
		t.Fatalf("rollback failure was hidden or exposed its private cause: %v", err)
	}
	data, readErr := os.ReadFile(filepath.Join(root, "modules", "records", "journal", "keep.txt"))
	if readErr != nil || string(data) != obstruction {
		t.Fatalf("recovery overwrote an independent change: %q, %v", data, readErr)
	}
}

func TestPruneInvalidSelectionRemainsReadOnlyAndTyped(t *testing.T) {
	root := newProduct(t, productPath, fixtureModules...)
	before := snapshotTree(t, root)
	var calls []string
	_, err := Prune(t.Context(), pruneDeps(root, &calls, nil), PruneOptions{Remove: []string{"access"}, Apply: true})
	typed, ok := err.(*errs.Error)
	if !ok || typed.Kind != errs.Invalid || typed.Code != "core.module.prune_invalid" || !strings.Contains(err.Error(), "protected module") || len(calls) != 0 {
		t.Fatalf("protected-module guard lost its safe typed diagnostic: %v", err)
	}
	sameTree(t, before, snapshotTree(t, root))
}
