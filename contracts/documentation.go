// Documentation owns document profiles and template-pack capabilities. Neutral
// read schemas and sources are declared separately; import/export is unchanged.
//
// Contract          Binding key              Implemented by  Used by
// DocumentRegistry  DocumentRegistryBinding  Documentation   modules that ship template packs
// DocumentRenderer  DocumentRendererBinding  Documentation   optional; Receivables, Payroll, Payables, Pipelines (one document for one record)
package contracts

import (
	"context"
	"errors"
)

const (
	DocumentRegistryBinding = "documentation.registry"
	DocumentRendererBinding = "documentation.renderer"
)

// Document kinds are the neutral layout families Documentation designs. A
// template pack chooses one for each template.
const (
	DocumentKindIDCard      = "id_card"
	DocumentKindList        = "list"
	DocumentKindReport      = "report"
	DocumentKindCertificate = "certificate"
	DocumentKindLetter      = "letter"
	DocumentKindCustom      = "custom"
	// DocumentSubjectNone marks a static template (letters, custom
	// documents) that is about no record.
	DocumentSubjectNone = "none"
	// DocumentSubjectPerson is the core pack's subject: a person, as the
	// Directory and Access sources supply one.
	DocumentSubjectPerson = "person"
)

// DocumentSubjectField is one value of a subject's vocabulary. Sample is
// clearly fictitious data for previews.
type DocumentSubjectField struct {
	Key    string
	Labels map[string]string
	// Type is text, date, number, email or image.
	Type   string
	Sample string
}

// DocumentSubject is a kind of record documents are about, such as a person.
// Sources state which subjects they supply; templates name one.
type DocumentSubject struct {
	// Key is stable and lowercase, such as "person".
	Key    string
	Labels map[string]string
	Fields []DocumentSubjectField
	// Lists names repeating rows a record may carry, with their columns.
	Lists map[string][]DocumentSubjectField
}

// DocumentTemplateDefinition is one official default template. Layouts hold
// Documentation's layout JSON by locale ("en" is required); a tenant uses the
// default by deriving a template of its own, so defaults stay immutable.
type DocumentTemplateDefinition struct {
	// Key is unique across packs and recorded as the origin of derived
	// templates, such as "person_id_card".
	Key       string
	Kind      string
	Subject   string
	Names     map[string]string
	Summaries map[string]string
	Layouts   map[string][]byte
}

// DocumentTemplatePack is a set of official defaults and the subjects they
// need, registered by the module that ships them. Documentation validates
// every layout at registration and refuses the pack on any error.
type DocumentTemplatePack struct {
	// ID is stable, such as "documentation.core".
	ID        string
	Owner     string
	Labels    map[string]string
	Subjects  []DocumentSubject
	Templates []DocumentTemplateDefinition
}

// DocumentRegistry collects document template packs during boot. Read sources
// use the separate ReadSourceRegistry contract.
type DocumentRegistry interface {
	// RegisterTemplatePack adds official defaults and subjects. Subject and
	// template keys are unique across packs; a template's subject is
	// "none", defined by the pack or registered before it.
	RegisterTemplatePack(pack DocumentTemplatePack) error
	TemplatePacks() []DocumentTemplatePack
}

// DocumentProfileProvider optionally suggests document uses for a neutral read
// source. This static metadata must contain no tenant records or dynamic options.
// Discovery must be authorized before exposing sensitive module field labels.
type DocumentProfileProvider interface{ DocumentProfiles() []DocumentProfile }

// DocumentProfile relates a template vocabulary to a source schema. Kinds and
// capabilities are suggestions/requirements, not permissions or renderer support.
// Each module may register many sources, each declaring multiple profiles.
type DocumentProfile struct {
	ID                   string            `json:"id"`
	Labels               map[string]string `json:"labels"`
	Descriptions         map[string]string `json:"descriptions,omitempty"`
	TemplateSchemaID     string            `json:"template_schema_id"`
	SourceSchemaID       string            `json:"source_schema_id"`
	SourceSchemaVersion  int               `json:"source_schema_version"`
	Kinds                []string          `json:"kinds"`
	RequiredCapabilities []string          `json:"required_capabilities"`
}

var (
	// ErrDocumentApprovalRequired: the template prints official seals or
	// signatures and the account may not approve its own batch, so the
	// document cannot be rendered unattended.
	ErrDocumentApprovalRequired = errors.New("documentation: the document needs approval before it is generated")
	// ErrDocumentNotRenderable: the template is not published, the source or
	// record is unavailable or denied, or the layout reports a blocking issue.
	ErrDocumentNotRenderable = errors.New("documentation: the document cannot be rendered")
	// ErrDocumentRefConflict: the render reference was used for another
	// template, record or account.
	ErrDocumentRefConflict = errors.New("documentation: the render reference names another document")
)

// DocumentRenderRef is the caller's reference for a render: its module key
// and its own reference ("receivables", "invoice:INV-0042"). It is the
// idempotency key: a repeated render (an outbox redelivery) returns the
// same document and verification code.
type DocumentRenderRef struct {
	Module string
	Ref    string
}

// DocumentRenderRequest asks for one document about one record.
type DocumentRenderRequest struct {
	// Ref is the idempotency key; required for renders from jobs and
	// outbox handlers, optional for a render a person asks for.
	Ref DocumentRenderRef
	// TemplateID is the tenant template to use. When it is zero, TemplateKey
	// names an official default (for example "receivables_invoice") and the
	// organisation's most recently updated published template derived from
	// it is used.
	TemplateID  uint
	TemplateKey string
	// Source is the read source that supplies the record and RecordRef the
	// record; both are empty for a template about no record.
	Source    string
	RecordRef string
	// RequestedBy is the account the document is made for. Its
	// documentation and source permissions are checked now, and again on
	// every download; a job or outbox handler passes the account that
	// caused the work (the approver of a charge run, for example).
	RequestedBy uint
	// TenantName, BaseURL and Locale are printed on the document: the
	// organisation's name, the base of its /verify link, and its language.
	TenantName string
	BaseURL    string
	Locale     string
}

// RenderedDocument is a generated file and its provenance.
type RenderedDocument struct {
	// ArtifactID names the stored generation; pass it to Download.
	ArtifactID  string
	FileName    string
	ContentType string
	Content     []byte
	// VerifyCode is the public code printed on the document; VerifyURL is
	// its /verify link when a base URL was given.
	VerifyCode string
	VerifyURL  string
	TemplateID uint
	Version    int
	Pages      int
	// Checksum is the SHA-256 of Content, in hex.
	Checksum string
}

// DocumentRenderer generates one document for one record from a published
// template, in the tenant scope of ctx, synchronously (call it from a job or
// an outbox handler for anything slow). With a Ref, a repeated render
// returns the first document (a failed one is generated again); a render
// still running elsewhere, or one whose file expired, is
// ErrDocumentNotRenderable. Every render is recorded in
// Documentation's history with its verification code; files expire after
// Documentation's retention, while the verification record stays.
type DocumentRenderer interface {
	Render(ctx context.Context, request DocumentRenderRequest) (RenderedDocument, error)
	// Download returns a rendered file to the account it was made for,
	// checking that account's permissions and the source's record access
	// again.
	Download(ctx context.Context, accountID uint, artifactID string) (RenderedDocument, error)
}

// DocumentVerificationSource is an optional capability on a registered read
// source. Resolve recordRef within the trusted tenant context. This public
// check returns only a status, never a record, person or other private data.
type DocumentVerificationSource interface {
	VerificationStatus(ctx context.Context, recordRef string) (string, error)
}

// DocumentPersonRenderer is an optional capability on DocumentRendererBinding.
// Only the authenticated person's own artifact may be returned. The source
// must authorize the historical output independently of its original requester.
type DocumentPersonRenderer interface {
	DownloadForPerson(ctx context.Context, personID string, artifactID string) (RenderedDocument, error)
}

// DocumentPersonArtifactSource explicitly authorizes a single-record historical
// PDF for its subject. The source checks current subject access/permission,
// tenant, recordRef and the immutable proof captured during generation. A
// provider must refuse if the receipt includes data not accessible to that
// person. The caller cannot nominate an account or override this decision.
type DocumentPersonArtifactSource interface {
	AuthorizeArtifactForPerson(ctx context.Context, personID string, recordRef string, proof ReadArtifactAccess) error
}
