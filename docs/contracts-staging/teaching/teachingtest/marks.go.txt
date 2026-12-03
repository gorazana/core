package teachingtest

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/gorazana/core/contracts/teaching"
)

type markKey struct{ source, ref string }

type markRecord struct {
	input     teaching.MarkInput
	withdrawn bool
}

// Marks is an in-memory implementation that preserves every source key and
// compares the complete original request on replay, even after withdrawal.
type Marks struct {
	mu      sync.Mutex
	records map[markKey]markRecord
}

var _ teaching.MarkSink = (*Marks)(nil)

func NewMarks() *Marks { return &Marks{records: map[markKey]markRecord{}} }

func (m *Marks) Submit(_ context.Context, input teaching.MarkInput) error {
	if err := input.Validate(); err != nil {
		return err
	}
	key := markKey{input.Source, input.SourceRef}
	m.mu.Lock()
	defer m.mu.Unlock()
	if prior, ok := m.records[key]; ok {
		if prior.input != input {
			return teaching.ErrMarkSourceConflict
		}
		return nil
	}
	m.records[key] = markRecord{input: input}
	return nil
}

func (m *Marks) Withdraw(_ context.Context, source, sourceRef string) error {
	if source == "" || sourceRef == "" {
		return teaching.ErrInvalidMark
	}
	key := markKey{source, sourceRef}
	m.mu.Lock()
	defer m.mu.Unlock()
	if prior, ok := m.records[key]; ok {
		prior.withdrawn = true
		m.records[key] = prior
	}
	return nil
}

// Snapshot is a test-only observation of the fake's stored source entry.
func (m *Marks) Snapshot(source, ref string) (teaching.MarkInput, bool, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	record, found := m.records[markKey{source, ref}]
	return record.input, found, record.withdrawn
}

func (m *Marks) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.records)
}

// MarkSinkContract exercises replay, conflict, invalid-input and withdrawal
// semantics against an empty adapter with a valid assessment/person fixture.
func MarkSinkContract(t *testing.T, ctx context.Context, port teaching.MarkSink, input teaching.MarkInput) {
	t.Helper()
	if err := input.Validate(); err != nil {
		t.Fatalf("contract fixture must be valid: %v", err)
	}
	if err := port.Submit(ctx, input); err != nil {
		t.Fatalf("initial Submit: %v", err)
	}
	if err := port.Submit(ctx, input); err != nil {
		t.Fatalf("identical replay: %v", err)
	}
	mutations := []struct {
		name string
		edit func(*teaching.MarkInput)
	}{
		{"score", func(m *teaching.MarkInput) { m.Score = "8.5" }},
		{"comment", func(m *teaching.MarkInput) { m.Comment = "changed" }},
		{"person", func(m *teaching.MarkInput) { m.PersonID = "another-person" }},
		{"assessment", func(m *teaching.MarkInput) { m.AssessmentID = "another-assessment" }},
		{"actor", func(m *teaching.MarkInput) { m.MarkedBy = "another-actor" }},
	}
	for _, tc := range mutations {
		t.Run(tc.name, func(t *testing.T) {
			changed := input
			tc.edit(&changed)
			if changed == input {
				t.Fatal("fixture mutation did not change the request")
			}
			if err := port.Submit(ctx, changed); !errors.Is(err, teaching.ErrMarkSourceConflict) {
				t.Fatalf("changed replay: got %v, want ErrMarkSourceConflict", err)
			}
		})
	}
	if err := port.Submit(ctx, teaching.MarkInput{Source: "contracttest"}); !errors.Is(err, teaching.ErrInvalidMark) {
		t.Fatalf("invalid submission: got %v", err)
	}
	if err := port.Withdraw(ctx, input.Source, input.SourceRef); err != nil {
		t.Fatalf("Withdraw: %v", err)
	}
	if err := port.Withdraw(ctx, input.Source, input.SourceRef); err != nil {
		t.Fatalf("repeat Withdraw: %v", err)
	}
	if err := port.Submit(ctx, input); err != nil {
		t.Fatalf("an exact replay after withdrawal must not resurrect work: %v", err)
	}
	changed := input
	changed.Comment = "after withdrawal"
	if err := port.Submit(ctx, changed); !errors.Is(err, teaching.ErrMarkSourceConflict) {
		t.Fatalf("changed replay after withdrawal: %v", err)
	}
}
