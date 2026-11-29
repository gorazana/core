package contracts

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
)

// emailActors answers FindByEmail from a fixed address book, counting calls.
type emailActors struct {
	book  map[string]uint
	fail  map[string]error
	calls []string
}

func (a *emailActors) Find(context.Context, uint) (*WorkspaceActor, error) { return nil, nil }

func (a *emailActors) FindByEmail(_ context.Context, email string) (*WorkspaceActor, error) {
	a.calls = append(a.calls, email)
	if err := a.fail[email]; err != nil {
		return nil, err
	}
	if id, ok := a.book[email]; ok {
		return &WorkspaceActor{ID: id, Name: "N" + email, Email: email}, nil
	}
	return nil, nil
}

// batchEmailActors adds FindEachByEmail, which may add an unasked key.
type batchEmailActors struct {
	emailActors
	batches [][]string
	err     error
}

func (a *batchEmailActors) FindEachByEmail(_ context.Context, emails []string) (map[string]WorkspaceActorName, error) {
	a.batches = append(a.batches, slices.Clone(emails))
	if a.err != nil {
		return nil, a.err
	}
	out := map[string]WorkspaceActorName{"extra@example.test": {ID: 99}}
	for _, email := range emails {
		if id, ok := a.book[email]; ok {
			out[email] = WorkspaceActorName{ID: id, Name: "N" + email, Email: email}
		}
	}
	return out, nil
}

func TestActorsByEmailFallback(t *testing.T) {
	ctx := context.Background()
	if got, err := ActorsByEmail(ctx, nil, []string{"a@example.test"}); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("nil actors = %v %v", got, err)
	}
	boom := errors.New("boom")
	actors := &emailActors{book: map[string]uint{"a@example.test": 1, "b@example.test": 2}, fail: map[string]error{"c@example.test": boom, "d@example.test": errors.New("later")}}
	if got, err := ActorsByEmail(ctx, actors, []string{"", "  "}); err != nil || got == nil || len(got) != 0 || len(actors.calls) != 0 {
		t.Fatalf("empty = %v %v calls %v", got, err, actors.calls)
	}
	got, err := ActorsByEmail(ctx, actors, []string{" A@Example.test ", "a@example.test", "c@example.test", "unknown@example.test", "d@example.test", "B@example.TEST"})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the first error", err)
	}
	if !reflect.DeepEqual(actors.calls, []string{"a@example.test", "c@example.test", "unknown@example.test", "d@example.test", "b@example.test"}) {
		t.Fatalf("calls = %v", actors.calls)
	}
	want := map[string]WorkspaceActorName{
		"a@example.test": {ID: 1, Name: "Na@example.test", Email: "a@example.test"},
		"b@example.test": {ID: 2, Name: "Nb@example.test", Email: "b@example.test"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got = %v", got)
	}
}

func TestActorsByEmailUsesBatch(t *testing.T) {
	actors := &batchEmailActors{emailActors: emailActors{book: map[string]uint{"a@example.test": 1}}}
	got, err := ActorsByEmail(context.Background(), actors, []string{"A@example.test", "a@example.test ", "z@example.test"})
	if err != nil || len(actors.batches) != 1 || len(actors.calls) != 0 {
		t.Fatalf("err %v batches %v calls %v", err, actors.batches, actors.calls)
	}
	if !reflect.DeepEqual(actors.batches[0], []string{"a@example.test", "z@example.test"}) {
		t.Fatalf("asked %v", actors.batches[0])
	}
	if len(got) != 1 || got["a@example.test"].ID != 1 {
		t.Fatalf("got = %v (extra keys must be ignored)", got)
	}
	// One address still uses the batch.
	if _, err := ActorsByEmail(context.Background(), actors, []string{"a@example.test"}); err != nil || len(actors.batches) != 2 || len(actors.calls) != 0 {
		t.Fatalf("single: batches %v calls %v", actors.batches, actors.calls)
	}
}

func TestActorsByEmailBatchErrorRetriesPerEmail(t *testing.T) {
	actors := &batchEmailActors{emailActors: emailActors{book: map[string]uint{"a@example.test": 1, "b@example.test": 2}}, err: errors.New("down")}
	got, err := ActorsByEmail(context.Background(), actors, []string{"a@example.test", "b@example.test", "c@example.test"})
	if err != nil || len(actors.batches) != 1 || len(actors.calls) != 3 {
		t.Fatalf("err %v batches %d calls %v", err, len(actors.batches), actors.calls)
	}
	if len(got) != 2 || got["b@example.test"].ID != 2 {
		t.Fatalf("got = %v", got)
	}
}
