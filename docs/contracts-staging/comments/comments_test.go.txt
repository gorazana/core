package contracts

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
)

// viewerSubject: viewers 1, 3 and 5 may see "r1"; the batch counts calls.
type viewerSubject struct {
	single  []uint
	batches [][]uint
	fail    error
}

func (v *viewerSubject) subject(batch bool) DiscussionSubject {
	s := DiscussionSubject{Type: "test.record", CanView: func(_ context.Context, viewer uint, _ string) bool {
		v.single = append(v.single, viewer)
		return viewer%2 == 1
	}}
	if batch {
		s.CanViewEach = func(_ context.Context, viewers []uint, _ string) (map[uint]bool, error) {
			v.batches = append(v.batches, slices.Clone(viewers))
			if v.fail != nil {
				return nil, v.fail
			}
			// Viewer 5 is left out (missing means no); 42 was not asked.
			out := map[uint]bool{42: true}
			for _, id := range viewers {
				if id != 5 {
					out[id] = id%2 == 1
				}
			}
			return out, nil
		}
	}
	return s
}

func TestDiscussionViewersFallsBackToCanView(t *testing.T) {
	v := &viewerSubject{}
	got := v.subject(false).Viewers(context.Background(), []uint{0, 1, 2, 1, 3}, "r1")
	if !reflect.DeepEqual(got, map[uint]bool{1: true, 2: false, 3: true}) {
		t.Fatalf("got = %v", got)
	}
	if !reflect.DeepEqual(v.single, []uint{1, 2, 3}) {
		t.Fatalf("CanView asked %v", v.single)
	}
	if got := v.subject(false).Viewers(context.Background(), []uint{0}, "r1"); got == nil || len(got) != 0 {
		t.Fatalf("zero only = %v", got)
	}
}

func TestDiscussionViewersUsesBatch(t *testing.T) {
	v := &viewerSubject{}
	got := v.subject(true).Viewers(context.Background(), []uint{1, 2, 5, 2, 0}, "r1")
	if !reflect.DeepEqual(got, map[uint]bool{1: true, 2: false, 5: false}) {
		t.Fatalf("got = %v", got)
	}
	if len(v.single) != 0 || len(v.batches) != 1 || !reflect.DeepEqual(v.batches[0], []uint{1, 2, 5}) {
		t.Fatalf("single %v batches %v", v.single, v.batches)
	}
	// One viewer keeps CanView.
	if got := v.subject(true).Viewers(context.Background(), []uint{3, 3}, "r1"); !got[3] || len(v.batches) != 1 || !reflect.DeepEqual(v.single, []uint{3}) {
		t.Fatalf("single viewer: got %v batches %v single %v", got, v.batches, v.single)
	}
}

func TestDiscussionViewersBatchErrorRetriesPerViewer(t *testing.T) {
	v := &viewerSubject{fail: errors.New("down")}
	got := v.subject(true).Viewers(context.Background(), []uint{1, 2, 5}, "r1")
	if !reflect.DeepEqual(got, map[uint]bool{1: true, 2: false, 5: true}) {
		t.Fatalf("got = %v", got)
	}
	if len(v.batches) != 1 || !reflect.DeepEqual(v.single, []uint{1, 2, 5}) {
		t.Fatalf("batches %v single %v", v.batches, v.single)
	}
}
