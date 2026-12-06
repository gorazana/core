package pipelinestest

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"testing"

	"github.com/gorazana/core/contracts/pipelines"
)

// Registry is an in-memory ConversionTargets.
type Registry struct {
	mu      sync.Mutex
	targets map[string]pipelines.ConversionTarget
}

var _ pipelines.ConversionTargets = (*Registry)(nil)

func NewRegistry() *Registry { return &Registry{targets: map[string]pipelines.ConversionTarget{}} }

func (r *Registry) Register(target pipelines.ConversionTarget) error {
	definition := target.Definition()
	if err := definition.Validate(); err != nil {
		return fmt.Errorf("%w: %s", err, definition.Key)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.targets[definition.Key]; dup {
		return fmt.Errorf("%w: %s", pipelines.ErrDuplicateTarget, definition.Key)
	}
	r.targets[definition.Key] = target
	return nil
}

func (r *Registry) Target(key string) (pipelines.ConversionTarget, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	target, ok := r.targets[key]
	return target, ok
}

func (r *Registry) Targets() []pipelines.ConversionTarget {
	r.mu.Lock()
	defer r.mu.Unlock()
	keys := make([]string, 0, len(r.targets))
	for key := range r.targets {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]pipelines.ConversionTarget, 0, len(keys))
	for _, key := range keys {
		out = append(out, r.targets[key])
	}
	return out
}

// ErrLostReply simulates a conversion that committed but whose reply was lost.
var ErrLostReply = errors.New("pipelinestest: reply lost")

// Target is a fake conversion target that keeps records by key. LoseNext
// makes the next Convert commit and then fail, as a dropped connection would.
type Target struct {
	Def      pipelines.TargetDefinition
	mu       sync.Mutex
	records  map[string]string
	next     int
	LoseNext bool
}

var _ pipelines.ConversionTarget = (*Target)(nil)

// NewTarget returns a fake target for key "<module>.<name>".
func NewTarget(module, name string) *Target {
	return &Target{Def: pipelines.TargetDefinition{Key: module + "." + name, Module: module, Labels: map[string]string{"en": name}, SubjectKinds: []string{pipelines.SubjectPerson}}, records: map[string]string{}}
}

func (t *Target) Definition() pipelines.TargetDefinition { return t.Def }

func (t *Target) Convert(_ context.Context, request pipelines.ConversionRequest) (pipelines.ConversionResult, error) {
	if request.Key == "" || request.SubjectID == "" {
		return pipelines.ConversionResult{}, pipelines.ErrInvalidTarget
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if ref, ok := t.records[request.Key]; ok {
		return pipelines.ConversionResult{RecordRef: ref}, nil
	}
	t.next++
	ref := fmt.Sprintf("%s-%d", t.Def.Module, t.next)
	t.records[request.Key] = ref
	if t.LoseNext {
		t.LoseNext = false
		return pipelines.ConversionResult{}, ErrLostReply
	}
	return pipelines.ConversionResult{RecordRef: ref, Created: true}, nil
}

func (t *Target) Lookup(_ context.Context, key string) (string, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	ref, ok := t.records[key]
	return ref, ok, nil
}

// ConversionTargetContract checks the idempotency contract of a target:
// the same key converts once, Lookup finds what a key created, and another
// key creates another record. request must be valid for the target (its
// subject exists, its required inputs are set); its Key is replaced.
// loseNext, when not nil, makes the target's next Convert commit and then
// fail, to check that Lookup and a retry recover the record.
func ConversionTargetContract(t *testing.T, ctx context.Context, target pipelines.ConversionTarget, request pipelines.ConversionRequest, loseNext func()) {
	t.Helper()
	if err := target.Definition().Validate(); err != nil {
		t.Fatalf("definition: %v", err)
	}
	request.Key = "pipelines:contract-entry-1:" + target.Definition().Key
	first, err := target.Convert(ctx, request)
	if err != nil || !first.Created || first.RecordRef == "" {
		t.Fatalf("first Convert = %+v %v", first, err)
	}
	again, err := target.Convert(ctx, request)
	if err != nil || again.Created || again.RecordRef != first.RecordRef {
		t.Fatalf("a repeated Convert must return the first record: %+v %v", again, err)
	}
	ref, found, err := target.Lookup(ctx, request.Key)
	if err != nil || !found || ref != first.RecordRef {
		t.Fatalf("Lookup = %q %v %v", ref, found, err)
	}
	if _, found, err := target.Lookup(ctx, "pipelines:never:"+target.Definition().Key); err != nil || found {
		t.Fatalf("an unused key is not found: %v %v", found, err)
	}
	if loseNext == nil {
		return
	}
	loseNext()
	lost := request
	lost.Key = "pipelines:contract-entry-2:" + target.Definition().Key
	if _, err := target.Convert(ctx, lost); err == nil {
		t.Fatal("loseNext must make the next Convert fail")
	}
	ref, found, err = target.Lookup(ctx, lost.Key)
	if err != nil || !found || ref == "" || ref == first.RecordRef {
		t.Fatalf("after a lost reply Lookup must find the committed record: %q %v %v", ref, found, err)
	}
	retry, err := target.Convert(ctx, lost)
	if err != nil || retry.Created || retry.RecordRef != ref {
		t.Fatalf("a retry after a lost reply must not create again: %+v %v", retry, err)
	}
}
