package contracts

import (
	"context"
	"errors"
	"slices"
	"testing"
)

type loopNotifier struct {
	notified  []string
	cancelled []string
	failOn    map[string]error
}

func (n *loopNotifier) Notify(_ context.Context, notice Notice) error {
	n.notified = append(n.notified, notice.DedupeKey)
	return n.failOn[notice.DedupeKey]
}

func (n *loopNotifier) Cancel(_ context.Context, source string) error {
	n.cancelled = append(n.cancelled, source)
	return n.failOn[source]
}

type shortBatch struct{ loopNotifier }

func (shortBatch) NotifyEach(context.Context, []Notice) []error { return nil }
func (shortBatch) CancelEach(context.Context, []string) error   { return nil }

func TestNotifyEachFallbackAlignsErrors(t *testing.T) {
	boom := errors.New("boom")
	n := &loopNotifier{failOn: map[string]error{"b": boom}}
	errs := NotifyEach(context.Background(), n, []Notice{{DedupeKey: "a"}, {DedupeKey: "b"}, {DedupeKey: "c"}})
	if len(errs) != 3 || errs[0] != nil || !errors.Is(errs[1], boom) || errs[2] != nil {
		t.Fatalf("errs = %v", errs)
	}
	if !slices.Equal(n.notified, []string{"a", "b", "c"}) {
		t.Fatalf("every notice must be tried: %v", n.notified)
	}
	// A batch that breaks the alignment rule fails every notice, never
	// silently drops some.
	errs = NotifyEach(context.Background(), &shortBatch{}, []Notice{{}, {}})
	if len(errs) != 2 || errs[0] == nil || errs[1] == nil {
		t.Fatalf("misaligned = %v", errs)
	}
}

func TestCancelEachStopsAtFirstError(t *testing.T) {
	boom := errors.New("boom")
	n := &loopNotifier{failOn: map[string]error{"b": boom}}
	if err := CancelEach(context.Background(), n, []string{"a", "", "a", "b", "c"}); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if !slices.Equal(n.cancelled, []string{"a", "b"}) {
		t.Fatalf("cancelled = %v", n.cancelled)
	}
	if err := CancelEach(context.Background(), n, []string{"", ""}); err != nil || len(n.cancelled) != 2 {
		t.Fatalf("empty sources = %v %v", err, n.cancelled)
	}
}
