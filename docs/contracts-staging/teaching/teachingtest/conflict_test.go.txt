package teachingtest

import (
	"context"
	"errors"
	"testing"

	"github.com/gorazana/core/contracts/teaching"
)

// TestMarkChangedReplayPreservesOriginal proves a conflicting source cannot
// mutate the first accepted mark, even if only a comment or actor changes.
func TestMarkChangedReplayPreservesOriginal(t *testing.T) {
	fake := NewMarks()
	original := sourceMark()
	ctx := context.Background()
	if err := fake.Submit(ctx, original); err != nil {
		t.Fatal(err)
	}
	changed := original
	changed.Comment = "a different comment"
	if err := fake.Submit(ctx, changed); !errors.Is(err, teaching.ErrMarkSourceConflict) {
		t.Fatalf("conflicting replay = %v, want ErrMarkSourceConflict", err)
	}
	stored, found, withdrawn := fake.Snapshot(original.Source, original.SourceRef)
	if !found || withdrawn || stored != original || fake.Count() != 1 {
		t.Fatalf("conflicting replay changed original: %+v found=%v withdrawn=%v count=%d", stored, found, withdrawn, fake.Count())
	}
}

// TestWithdrawThenSubmitNeverResurrects checks that an exact replay after a
// withdrawal cannot turn an inactive source into an active mark.
func TestWithdrawThenSubmitNeverResurrects(t *testing.T) {
	fake := NewMarks()
	original := sourceMark()
	ctx := context.Background()
	if err := fake.Submit(ctx, original); err != nil {
		t.Fatal(err)
	}
	if err := fake.Withdraw(ctx, original.Source, original.SourceRef); err != nil {
		t.Fatal(err)
	}
	if err := fake.Submit(ctx, original); err != nil {
		t.Fatalf("exact replay after withdrawal = %v", err)
	}
	stored, found, withdrawn := fake.Snapshot(original.Source, original.SourceRef)
	if !found || !withdrawn || stored != original || fake.Count() != 1 {
		t.Fatalf("withdrawn mark resurrected: %+v found=%v withdrawn=%v count=%d", stored, found, withdrawn, fake.Count())
	}
}
