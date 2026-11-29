package contracts

import (
	"context"
	"errors"
	"slices"
	"testing"
)

type allowsChecker struct {
	calls  []uint
	errFor map[uint]error
	allow  map[uint]bool
}

func (c *allowsChecker) Allows(_ context.Context, user uint, _ string) (bool, error) {
	c.calls = append(c.calls, user)
	if err := c.errFor[user]; err != nil {
		return false, err
	}
	return c.allow[user], nil
}

type batchChecker struct {
	allowsChecker
	batches [][]uint
	err     error
}

func (c *batchChecker) AllowsEach(_ context.Context, users []uint, _ string) (map[uint]bool, error) {
	c.batches = append(c.batches, slices.Clone(users))
	if c.err != nil {
		return nil, c.err
	}
	out := map[uint]bool{}
	for _, u := range users {
		if c.allow[u] {
			out[u] = true
		}
	}
	return out, nil
}

// PERF-F15a: AllowsEach drops 0 and repeated users; per-user fallback keeps
// the first error and answers an erroring user false.
func TestAllowsEachFallback(t *testing.T) {
	first, second := errors.New("first"), errors.New("second")
	c := &allowsChecker{allow: map[uint]bool{1: true, 3: true}, errFor: map[uint]error{2: first, 4: second}}
	got, err := AllowsEach(context.Background(), c, []uint{0, 1, 2, 1, 3, 4, 2}, "x.y.z")
	if !errors.Is(err, first) {
		t.Fatalf("err = %v, want first", err)
	}
	if !slices.Equal(c.calls, []uint{1, 2, 3, 4}) {
		t.Fatalf("calls = %v", c.calls)
	}
	if !got[1] || got[2] || !got[3] || got[4] || len(got) != 4 {
		t.Fatalf("answers = %v", got)
	}

	b := &batchChecker{allowsChecker: allowsChecker{allow: map[uint]bool{5: true}}}
	got, err = AllowsEach(context.Background(), b, []uint{5, 6, 5, 0}, "x.y.z")
	if err != nil || len(b.batches) != 1 || !slices.Equal(b.batches[0], []uint{5, 6}) || len(b.calls) != 0 || !got[5] || got[6] || len(got) != 2 {
		t.Fatalf("batch = %v %v batches %v calls %v", got, err, b.batches, b.calls)
	}
	b.err = errors.New("batch down")
	got, err = AllowsEach(context.Background(), b, []uint{5, 6}, "x.y.z")
	if err != nil || !slices.Equal(b.calls, []uint{5, 6}) || !got[5] || got[6] {
		t.Fatalf("batch retry = %v %v calls %v", got, err, b.calls)
	}
	// One user uses Allows, which fills the checker's request cache.
	b.err, b.batches, b.calls = nil, nil, nil
	if got, err := AllowsEach(context.Background(), b, []uint{5, 0, 5}, "x.y.z"); err != nil || len(b.batches) != 0 || !slices.Equal(b.calls, []uint{5}) || !got[5] {
		t.Fatalf("one user = %v %v batches %v calls %v", got, err, b.batches, b.calls)
	}
	if got, err := AllowsEach(context.Background(), nil, []uint{1}, "x.y.z"); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("nil checker = %v %v", got, err)
	}
}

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
