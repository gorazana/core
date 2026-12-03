// marks.go: ports implemented by Assessment.
//
// Contract  Binding key       Implemented by  Used by
// MarkSink  MarkSinkBinding  Assessment     Coursework and other mark sources (later)
package teaching

import (
	"context"
	"errors"
	"strings"
)

const MarkSinkBinding = "assessment.marks"

var (
	ErrMarkSourceConflict = errors.New("teaching: a mark source reference was reused with different contents")
	ErrInvalidMark        = errors.New("teaching: invalid mark input")
)

const (
	MarkStateMarked = "marked"
	MarkStateAbsent = "absent"
	MarkStateExempt = "exempt"
)

// MarkInput records an externally supplied mark in the assessment's own
// scale. Score is an exact nonnegative decimal string (never a float);
// Band is a scale-defined code for nonnumeric or coded scores. Empty State
// means marked. For absent/exempt, Score and Band must be empty.
//
// (Source, SourceRef) is the idempotency key, independent of PersonID.
// All fields, including marked-by and comment, are compared on replay:
// changing any one of them with the same key is ErrMarkSourceConflict.
// A later attempt needs a new source reference, and the Assessment owner
// decides whether it replaces the existing mark for that person.
type MarkInput struct {
	Source       string
	SourceRef    string
	AssessmentID string
	PersonID     string
	Score        string
	Band         string
	State        string
	Comment      string
	MarkedBy     string
}

// Validate checks a mark's portable wire values. Bounds and scale bands
// are validated by the owning Assessment module.
func (m MarkInput) Validate() error {
	if m.Source == "" || strings.ContainsAny(m.Source, " .:/") ||
		m.SourceRef == "" || len(m.SourceRef) > 200 ||
		m.AssessmentID == "" || m.PersonID == "" || m.MarkedBy == "" {
		return ErrInvalidMark
	}
	switch m.State {
	case "", MarkStateMarked:
		if m.Score == "" && m.Band == "" {
			return ErrInvalidMark
		}
		if m.Score != "" && !validDecimal(m.Score) {
			return ErrInvalidMark
		}
	case MarkStateAbsent, MarkStateExempt:
		if m.Score != "" || m.Band != "" {
			return ErrInvalidMark
		}
	default:
		return ErrInvalidMark
	}
	return nil
}

func validDecimal(s string) bool {
	digits, dot := 0, false
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r == '.' && !dot:
			dot = true
		default:
			return false
		}
	}
	return digits > 0
}

// MarkSink accepts trusted writes in the organisation scope of ctx. The
// caller checks its own permission before using this capability. An exact
// replay is a no-op; a changed replay returns ErrMarkSourceConflict and
// must not change a stored mark. Withdraw is idempotent; its source key
// remains reserved so a replay cannot resurrect withdrawn work.
type MarkSink interface {
	Submit(ctx context.Context, input MarkInput) error
	Withdraw(ctx context.Context, source, sourceRef string) error
}

// CohortReversalEvidence is an optional capability at MarkSinkBinding.
// It returns true for ANY retained assessment referencing a supplied cohort,
// including drafts without marks: deleting such a cohort would orphan work.
// The implementation must preserve those dependencies with a non-cascading,
// tenant-composite foreign key, so a negative read is advisory and the actual
// database deletion still refuses a dependency created concurrently.
// Callers authorize the reversal; missing capability or errors fail closed.
type CohortReversalEvidence interface {
	HasAssessmentDependencies(ctx context.Context, cohortIDs []string) (bool, error)
}
