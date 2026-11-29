package contracts

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type findOnlyActors struct {
	finds int
	fail  uint
}

func (f *findOnlyActors) Find(_ context.Context, id uint) (*WorkspaceActor, error) {
	f.finds++
	if id == f.fail {
		return nil, errors.New("down")
	}
	if id > 100 {
		return nil, nil
	}
	return &WorkspaceActor{ID: id, Name: "n", Email: "e"}, nil
}

func (f *findOnlyActors) FindByEmail(context.Context, string) (*WorkspaceActor, error) {
	return nil, nil
}

type batchActors struct {
	findOnlyActors
	calls int
	got   []uint
}

func (b *batchActors) Names(_ context.Context, ids []uint) (map[uint]WorkspaceActorName, error) {
	b.calls++
	b.got = append([]uint(nil), ids...)
	out := map[uint]WorkspaceActorName{}
	for _, id := range ids {
		out[id] = WorkspaceActorName{ID: id, Name: "n"}
	}
	return out, nil
}

func TestActorNamesUsesOneBatch(t *testing.T) {
	actors := &batchActors{}
	ids := []uint{0}
	for i := 0; i < 50; i++ {
		ids = append(ids, uint(1+i%10), 0)
	}
	names, err := ActorNames(context.Background(), actors, ids)
	if err != nil || len(names) != 10 {
		t.Fatalf("names = %v, %v", names, err)
	}
	if actors.calls != 1 || actors.finds != 0 {
		t.Fatalf("batch calls = %d, finds = %d", actors.calls, actors.finds)
	}
	if want := []uint{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}; !reflect.DeepEqual(actors.got, want) {
		t.Fatalf("ids = %v, want %v", actors.got, want)
	}
}

func TestActorNamesFallsBackToFind(t *testing.T) {
	actors := &findOnlyActors{fail: 3}
	names, err := ActorNames(context.Background(), actors, []uint{1, 1, 2, 3, 200, 0})
	if err == nil {
		t.Fatal("want the first error")
	}
	if actors.finds != 4 {
		t.Fatalf("finds = %d, want 4", actors.finds)
	}
	if len(names) != 2 || names[1].Label() != "n" || names[2].ID != 2 {
		t.Fatalf("names = %v", names)
	}
}

func TestActorNamesWithoutActorsOrIDs(t *testing.T) {
	for _, actors := range []WorkspaceActors{nil, &batchActors{}} {
		names, err := ActorNames(context.Background(), actors, []uint{0})
		if err != nil || names == nil || len(names) != 0 {
			t.Fatalf("names = %v, %v", names, err)
		}
	}
}

func TestActorNameLabel(t *testing.T) {
	if got := (WorkspaceActorName{Name: "Ada", Email: "a@x"}).Label(); got != "Ada" {
		t.Fatalf("label = %q", got)
	}
	if got := (WorkspaceActorName{Email: "a@x"}).Label(); got != "a@x" {
		t.Fatalf("label = %q", got)
	}
}
