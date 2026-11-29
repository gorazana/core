// targets.go: the conversion target registry, consumed by Pipelines.
//
// Contract           Binding key                       Implemented by                                             Used by
// ConversionTarget   none (registered, not bound)      the module that owns the record (participants, receivables, people, directory)  Pipelines
// ConversionTargets  none (core/module.ConversionTargetReader)  core/module registry  Pipelines
//
// A target converts a pipeline entry into a record of its
// owner: "participants.admit", "receivables.customer", "people.worker",
// "directory.person". The idempotency contract is the target's: Convert
// stores the request key under a per-tenant unique constraint in the same
// transaction as the record, and returns the existing record (Created
// false) when it sees the key again. pipelinestest.ConversionTargetContract
// is the shared test every registered target must pass.
package pipelines

import (
	"context"
	"errors"
	"regexp"
	"strings"
)

var (
	// ErrUnknownTarget: no target is registered under the key.
	ErrUnknownTarget = errors.New("pipelines: unknown conversion target")
	// ErrInvalidTarget: the definition's key, module or inputs are invalid.
	ErrInvalidTarget = errors.New("pipelines: invalid conversion target")
	// ErrDuplicateTarget: the key is registered already (fakes; the
	// core/module registry reports it at boot).
	ErrDuplicateTarget = errors.New("pipelines: conversion target registered twice")
)

// Subject kinds a target accepts.
const (
	SubjectPerson       = "person"
	SubjectOrganisation = "organisation"
)

// ConversionInput is a value the target needs beyond the entry (a level,
// an intake, a start date), asked of the person who converts.
type ConversionInput struct {
	Key string
	// Labels by locale; "en" is required.
	Labels map[string]string
	// Type is text, date, number, choice or yes/no (the core fields types).
	Type     string
	Required bool
	// Options are the choice values, or a code list name as "list:<name>".
	Options []string
}

// TargetDefinition describes a target.
type TargetDefinition struct {
	// Key is "<module>.<name>" and unique.
	Key    string
	Module string
	// Labels by locale; "en" is required.
	Labels       map[string]string
	SubjectKinds []string
	Inputs       []ConversionInput
}

var targetKey = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`)

// Validate checks the key's shape and owner, the labels and the inputs.
func (d TargetDefinition) Validate() error {
	if !targetKey.MatchString(d.Key) || d.Module == "" || !strings.HasPrefix(d.Key, d.Module+".") {
		return ErrInvalidTarget
	}
	if d.Labels["en"] == "" || len(d.SubjectKinds) == 0 {
		return ErrInvalidTarget
	}
	seen := map[string]bool{}
	for _, input := range d.Inputs {
		if input.Key == "" || seen[input.Key] || input.Labels["en"] == "" || input.Type == "" {
			return ErrInvalidTarget
		}
		seen[input.Key] = true
	}
	return nil
}

// ConversionRequest is one conversion of one entry into one target.
type ConversionRequest struct {
	// Key is the idempotency key, "pipelines:<entry>:<target>".
	Key         string
	PipelineKey string
	EntryID     string
	// SubjectID is the Directory person (or organisation) being converted;
	// ContactID and PayerID are optional related Directory people.
	SubjectID string
	ContactID string
	PayerID   string
	Inputs    map[string]string
	// Actor is the account that confirmed the conversion (0 for an automatic one).
	Actor uint
}

// ConversionResult is the record the target created or found.
type ConversionResult struct {
	// RecordRef is the owner's identifier of the record.
	RecordRef string
	// URL is the record's page, for a link on the entry.
	URL     string
	Created bool
}

// ConversionTarget is implemented by the module that owns the record.
// Convert and Lookup run in the tenant scope of ctx.
type ConversionTarget interface {
	Definition() TargetDefinition
	// Convert creates the record once per Key (see the file comment).
	Convert(ctx context.Context, request ConversionRequest) (ConversionResult, error)
	// Lookup finds the record a key created, for a reply that was lost.
	Lookup(ctx context.Context, key string) (recordRef string, found bool, err error)
}

// ConversionTargets is the read side of the registry: owners declare their
// targets with core/module.ConversionTargets in their provider's Register,
// and Pipelines reads them with core/module.Current().ConversionTargetReader().
type ConversionTargets interface {
	Target(key string) (ConversionTarget, bool)
	// Targets lists the registered targets ordered by key.
	Targets() []ConversionTarget
}
