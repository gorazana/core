// privacy.go: data-protection coordination, implemented by Privacy.
//
// Contract              Binding key              Implemented by  Used by
// PrivacyRegistry       PrivacyRegistryBinding   Privacy         source modules (register providers in Boot)
// PersonalDataProvider  (registry entry)         source module   Privacy (export, erasure, holds)
// PrivacyConsents       PrivacyConsentsBinding   Privacy         modules asking for current consent or restriction
//
// Privacy coordinates; source modules own their personal data. A provider
// exports, erases and reports holds for the data its own module keeps, in
// the tenant of the context, without importing Privacy. Consumers resolve
// the bindings and carry on when Privacy is absent.
package contracts

import (
	"context"
	"errors"
	"strconv"
	"time"
)

const (
	PrivacyRegistryBinding = "privacy.registry"
	PrivacyConsentsBinding = "privacy.consents"
)

// Subject kinds.
const (
	// PrivacySubjectAccount is a tenant member account; ID is its decimal ID.
	PrivacySubjectAccount = "account"
)

// Erasure modes.
const (
	// PrivacyAnonymise keeps records the module needs for integrity but
	// removes or replaces what identifies the person.
	PrivacyAnonymise = "anonymise"
	// PrivacyDelete removes records where the module can; a module that must
	// keep a record anonymises it instead and says so in its report.
	PrivacyDelete = "delete"
)

// ErrPersonalDataUnsupported is returned for a subject kind a provider does
// not handle.
var ErrPersonalDataUnsupported = errors.New("the provider does not handle this subject kind")

// PrivacySubject is the person a request is about.
type PrivacySubject struct {
	Kind string
	ID   string
}

// AccountSubject is the subject for a tenant member account.
func AccountSubject(id uint) PrivacySubject {
	return PrivacySubject{Kind: PrivacySubjectAccount, ID: strconv.FormatUint(uint64(id), 10)}
}

// AccountID returns the account of an account subject, or 0.
func (s PrivacySubject) AccountID() uint {
	if s.Kind != PrivacySubjectAccount {
		return 0
	}
	n, err := strconv.ParseUint(s.ID, 10, 64)
	if err != nil {
		return 0
	}
	return uint(n)
}

// PersonalDataFile is one file of an export, such as "profile.json".
// Names are plain (letters, digits, dot, dash, underscore); Privacy places
// them under the provider's key in the package.
type PersonalDataFile struct {
	Name      string
	MediaType string
	Data      []byte
}

// PersonalDataReport says what an erasure did, without personal values.
// Codes are stable catalogue keys of the owning module, such as
// "messages.privacy_content_removed".
type PersonalDataReport struct {
	Mode string
	// Records counts records changed or removed by this run; a repeated run
	// reports 0 when nothing was left to do.
	Records int
	// Retained counts records kept on purpose (integrity, evidence, holds).
	Retained int
	Codes    []string
}

// PersonalDataHold blocks erasure while it stands (a legal hold, a
// retention obligation). Code is a catalogue key of the owning module.
type PersonalDataHold struct {
	Code  string
	Count int
	Until time.Time // zero when open-ended
}

// PersonalDataProvider is registered by the module that owns the data. Every
// function runs inside the tenant scope of ctx, as background work: it must
// not depend on a request or the caller's permissions, and Erase must be
// idempotent.
type PersonalDataProvider struct {
	Key    string // "<module>.<name>"
	Labels map[string]string
	Kinds  []string
	// Order sorts erasure: lower first. Identity (the account itself) erases
	// last so the others can still find the person.
	Order  int
	Export func(ctx context.Context, subject PrivacySubject) ([]PersonalDataFile, error)
	Erase  func(ctx context.Context, subject PrivacySubject, mode string) (PersonalDataReport, error)
	// Holds may be nil when the module has none.
	Holds func(ctx context.Context, subject PrivacySubject) ([]PersonalDataHold, error)
}

// Handles reports whether the provider handles a subject kind.
func (p PersonalDataProvider) Handles(kind string) bool {
	for _, k := range p.Kinds {
		if k == kind {
			return true
		}
	}
	return false
}

// Label returns the provider label for locale, falling back to English.
func (p PersonalDataProvider) Label(locale string) string {
	if label := p.Labels[locale]; label != "" {
		return label
	}
	if label := p.Labels["en"]; label != "" {
		return label
	}
	return p.Key
}

// PrivacyRegistry holds the providers; register during Boot.
type PrivacyRegistry interface {
	RegisterPersonalData(provider PersonalDataProvider) error
	PersonalData() []PersonalDataProvider
}

// ConsentState is a person's latest consent decision for a purpose.
type ConsentState struct {
	Purpose string
	// Recorded is false when the person never decided.
	Recorded bool
	Given    bool
	// NoticeVersion is the notice the decision was made on; CurrentVersion
	// is the purpose's latest notice.
	NoticeVersion  int
	CurrentVersion int
	Source         string
	RecordedAt     time.Time
}

// Valid reports consent given on the current notice.
func (s ConsentState) Valid() bool {
	return s.Recorded && s.Given && s.NoticeVersion == s.CurrentVersion && s.CurrentVersion > 0
}

// PrivacyConsents answers other modules, in the tenant of ctx.
type PrivacyConsents interface {
	// Current returns the latest decision of an account for a purpose key.
	Current(ctx context.Context, accountID uint, purpose string) (ConsentState, error)
	// Restricted reports an active restriction of processing for an account.
	Restricted(ctx context.Context, accountID uint) (bool, error)
}
