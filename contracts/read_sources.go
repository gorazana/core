package contracts

import (
	"context"
	"encoding/json"
	"errors"
	"io"
)

const ReadSourceRegistryBinding = "read_sources.registry"

var (
	ErrReadAccessDenied     = errors.New("the owning module denied access to these records")
	ErrReadRecordNotFound   = errors.New("read record not found")
	ErrReadMediaUnavailable = errors.New("read media unavailable")
	ErrReadUnsupported      = errors.New("read schema or capability is unsupported")
)

// ReadActor identifies the caller within the trusted tenant context. Every
// provider operation must check both tenant scope and its owning permissions.
type ReadActor struct{ UserID uint }

// ReadSourceSchema is static provider metadata. No tenant-derived labels,
// options, real samples or secrets belong here. Discovery is not authorization.
// SourceID identifies the provider; embedded ID/Version identify its data schema.
// Rich types may be described even when a particular consumer cannot use them;
// consumers must explicitly reject unsupported shapes instead of flattening.
type ReadSourceSchema struct {
	DataSchema
	SourceID     string
	Owner        string
	Filters      []ReadFilter
	Ability      string
	MaxBatch     int
	Capabilities []string
}

type ReadFilter struct {
	Key    string
	Labels map[string]string
}
type ReadFilterOption struct {
	Value  string
	Labels map[string]string
}

type ReadQuery struct {
	Search  string
	Filters map[string]string
	Page    int
	PerPage int
	// Fields selects root payload keys, not expressions or SQL projections.
	Fields []string
}

// ReadRecord values follow Schema field kinds. Media is an opaque string and
// collections are JSON arrays of typed values, not parallel untyped maps.
// Ref is opaque and must always be resolved again within the current tenant.
type ReadRecord struct {
	Ref    string
	Label  string
	Values map[string]DataValue
}
type ReadPage struct {
	Records []ReadRecord
	Total   int
}

// ReadSource is read-only. It promises no import, mutation, document rendering,
// filter-option lookup or media access. Narrow extensions are asserted only by
// consumers needing them. Missing required extensions fail explicitly.
type ReadSource interface {
	Schema() ReadSourceSchema
	Search(context.Context, ReadActor, ReadQuery) (ReadPage, error)
	Resolve(context.Context, ReadActor, []string, []string) ([]ReadRecord, error)
}

// SourceFilters returns dynamic options through the same actor/tenant checks.
type SourceFilters interface {
	FilterOptions(context.Context, ReadActor, string) ([]ReadFilterOption, error)
}

// SourceMedia opens an opaque provider-controlled media reference. No arbitrary
// URL fetching or authorization inheritance from schema discovery is allowed.
type SourceMedia interface {
	OpenMedia(context.Context, ReadActor, string) (io.ReadCloser, string, error)
}

// ReadSourceRegistry permits each module to register multiple independent
// sources. It is separate from document profiles/packs and Data import/export.
type ReadSourceRegistry interface {
	RegisterSource(ReadSource) error
	Sources() []ReadSource
	Source(string) (ReadSource, bool)
}

// ReadArtifactAccess is a provider-owned authorization receipt for persisted
// output. Proof contains access metadata, never source values. Consumers persist
// it unchanged and must fail closed if the provider cannot validate it.
type ReadArtifactAccess struct {
	SourceID      string          `json:"source_id"`
	SchemaID      string          `json:"schema_id"`
	SchemaVersion int             `json:"schema_version"`
	PolicyVersion int             `json:"policy_version"`
	Proof         json.RawMessage `json:"proof"`
}

// ArtifactSource explicitly supports saved outputs. ResolveArtifact captures
// access requirements with the data read, including conditional field access.
// AuthorizeArtifact rechecks those requirements for the current actor and tenant.
// ReadSource alone never grants permission to keep serving a historical output.
type ArtifactSource interface {
	ResolveArtifact(context.Context, ReadActor, []string, []string) ([]ReadRecord, ReadArtifactAccess, error)
	AuthorizeArtifact(context.Context, ReadActor, ReadArtifactAccess) error
}
