// comments.go: comment threads on records owned by other modules,
// implemented by Comments.
//
// Contract           Binding key         Implemented by  Used by
// Discussions        DiscussionsBinding  Comments        owning modules (RegisterSubject in Boot, Link on their pages)
// DiscussionSubject  (registry entry)    owning module   Comments (access at every read and write)
// CanViewEach        (optional field)    owning module   Comments via DiscussionSubject.Viewers (notices)
//
// Comments never decides who may see a record: the module that owns the
// subject does, each time a thread is read, written, notified about or an
// attachment is downloaded, so access changes apply immediately. Owners
// register with an optional provider (core/module.OptionalProvider) and
// carry on without discussions when Comments is absent. An owner whose
// CanView is costly per call may also set CanViewEach, the batch form that
// Comments uses for the people it notifies (PERF-F16b).
package contracts

import (
	"context"
	"errors"
)

const DiscussionsBinding = "comments.discussions"

// ErrDiscussionSubject reports a subject that is malformed or registered twice.
var ErrDiscussionSubject = errors.New("invalid or duplicate discussion subject")

// DiscussionSubject is a kind of record that people may discuss. Every
// function runs in the tenant of ctx and must answer for the given viewer
// (not the request's user): Comments also asks about people it would notify.
type DiscussionSubject struct {
	// Type is "<module>.<name>" (lowercase letters, digits, underscores),
	// for example "directory.person"; the module segment must be the owner.
	Type string
	// CanView reports that viewer may see the record, and so its discussion.
	CanView func(ctx context.Context, viewer uint, id string) bool
	// CanViewEach is the optional batch form of CanView: for each viewer the
	// answer must equal CanView(ctx, viewer, id). A viewer missing from the
	// map is not allowed. Return an error, and Comments asks CanView per
	// viewer. Runs in the tenant of ctx; keep no state between calls.
	CanViewEach func(ctx context.Context, viewers []uint, id string) (map[uint]bool, error)
	// CanComment reports that viewer may write in its discussion; it is
	// only asked when CanView holds.
	CanComment func(ctx context.Context, viewer uint, id string) bool
	// Title names the record for a viewer who may see it.
	Title func(ctx context.Context, id string) string
	// Link is the owner's page for the record.
	Link func(id string) string
}

// Discussions is bound by Comments.
type Discussions interface {
	// RegisterSubject adds a subject type; call it during Boot.
	RegisterSubject(subject DiscussionSubject) error
	// Link returns the discussion page path for viewer, or "" when Comments
	// is disabled for the tenant, the viewer may not use it, or the subject
	// does not let the viewer see the record.
	Link(ctx context.Context, viewer uint, subjectType, id string) string
}

// Viewers answers CanView for every distinct non-zero viewer: one
// CanViewEach call when the owner offers it and more than one viewer is
// asked, otherwise (or when the batch fails) one CanView per viewer. Only
// the viewers asked are in the map; a missing one is false.
func (s DiscussionSubject) Viewers(ctx context.Context, viewers []uint, id string) map[uint]bool {
	out := map[uint]bool{}
	seen := make(map[uint]bool, len(viewers))
	distinct := make([]uint, 0, len(viewers))
	for _, v := range viewers {
		if v != 0 && !seen[v] {
			seen[v] = true
			distinct = append(distinct, v)
		}
	}
	if len(distinct) == 0 {
		return out
	}
	if s.CanViewEach != nil && len(distinct) > 1 {
		if answers, err := s.CanViewEach(ctx, distinct, id); err == nil {
			for _, v := range distinct {
				out[v] = answers[v]
			}
			return out
		}
	}
	for _, v := range distinct {
		out[v] = s.CanView != nil && s.CanView(ctx, v, id)
	}
	return out
}
