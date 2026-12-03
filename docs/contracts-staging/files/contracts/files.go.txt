// files.go: tenant files, implemented by Files.
//
// Contract     Binding key         Implemented by  Used by
// FileStore    FileStoreBinding    Files           owner modules (their own uploads)
// FileSnapshots FileSnapshotsBinding Files          Backup
// FileRestores  FileRestoresBinding  Files           Backup
// FileScanner  FileScannerBinding  a product       Files (optional upload scanning)
// Owner modules declare what they accept and who may read with
// core/module.FilePolicies; access to a file is the owner's decision.
package contracts

import (
	"context"
	"errors"
	"io"
	"time"
)

const (
	FileStoreBinding   = "files.store"
	FileScannerBinding = "files.scanner"
)

// File statuses.
const (
	FileReady       = "ready"
	FileQuarantined = "quarantined"
	FileDeleted     = "deleted"
)

// FilePolicy is an owner's rules: what may be stored and who may read or
// change its files. Owner is "<module>.<kind>", e.g. "documentation.assets".
type FilePolicy struct {
	Owner    string
	Types    []string // media types accepted, checked from content
	MaxBytes int64
	// CanRead and CanWrite decide access for the request; nil denies.
	CanRead  func(ctx context.Context, file FileInfo) bool
	CanWrite func(ctx context.Context, file FileInfo) bool
}

// FileInfo describes a stored file; storage keys are never exposed.
type FileInfo struct {
	ID         string    `json:"id"`
	Owner      string    `json:"owner"`
	OwnerRef   string    `json:"owner_ref"`
	Name       string    `json:"name"`
	MediaType  string    `json:"media_type"`
	Size       int64     `json:"size"`
	SHA256     string    `json:"sha256"`
	Status     string    `json:"status"`
	ScanStatus string    `json:"scan_status"`
	Version    int       `json:"version"`
	LegalHold  bool      `json:"legal_hold"`
	CreatedBy  uint      `json:"created_by"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// FileVersion is one stored content of a file.
type FileVersion struct {
	Version   int       `json:"version"`
	Size      int64     `json:"size"`
	SHA256    string    `json:"sha256"`
	MediaType string    `json:"media_type"`
	CreatedBy uint      `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}

// FileUpload is new content. The media type is detected from Data; Name
// is sanitised and its extension follows the detected type.
type FileUpload struct {
	Owner      string
	OwnerRef   string
	Name       string
	Data       []byte
	UploadedBy uint
}

var (
	ErrFileNotFound  = errors.New("file not found")
	ErrFileRejected  = errors.New("file rejected")
	ErrFileQuota     = errors.New("storage quota exceeded")
	ErrFileHeld      = errors.New("file is under legal hold")
	ErrFileForbidden = errors.New("not allowed to access this file")
)

// FileStore keeps files in the tenant of the request's trusted scope.
type FileStore interface {
	Put(ctx context.Context, upload FileUpload) (FileInfo, error)
	// PutVersion adds content to an existing file as its new current version.
	PutVersion(ctx context.Context, id string, upload FileUpload) (FileInfo, error)
	Get(ctx context.Context, id string) (FileInfo, error)
	// Open returns a version's content (0 is the current one) of a ready file.
	Open(ctx context.Context, id string, version int) (FileInfo, []byte, error)
	Versions(ctx context.Context, id string) ([]FileVersion, error)
	// Delete moves a file to the trash; Purge removes it for good.
	Delete(ctx context.Context, id string) error
	Restore(ctx context.Context, id string) error
	Purge(ctx context.Context, id string) error
}

// FileStreamUpload is an owner-generated export. Write must return any write error.
type FileStreamUpload struct {
	Owner, OwnerRef, Name string
	UploadedBy            uint
	Write                 func(io.Writer) error
}

// FileStreamStore is an optional capability of FileStoreBinding for bounded
// owner-generated exports. It applies the same file policies and quotas.
type FileStreamStore interface {
	PutStream(context.Context, FileStreamUpload) (FileInfo, error)
}

// FileStreamScanner is an optional capability of a configured FileScanner.
// The reader is positioned at the start and valid only during the call.
type FileStreamScanner interface {
	ScanStream(context.Context, string, string, io.Reader) (bool, string, error)
}

// FileScanner inspects uploads; a product binds one (for example an
// antivirus adapter). Not clean means quarantined.
type FileScanner interface {
	Scan(ctx context.Context, name, mediaType string, data []byte) (clean bool, reason string, err error)
}

// FileSnapshotsBinding resolves Files' privileged archive export capability.
const FileSnapshotsBinding = "files.snapshots"

// FileSnapshot describes one version, including trashed/quarantined content.
// FileID and Version identify metadata already in the tenant table snapshot.
// No storage key or public download URL crosses this boundary.
type FileSnapshot struct {
	FileID  string
	Version int
	Size    int64
	SHA256  string
}

// FileSnapshots streams every stored version inside a trusted tenant scope.
// Callers must already hold the exclusive tenant operation lock through the
// entire callback. Export checks each stream against the stored size and hash;
// consumers must read each stream to EOF before returning. Backup authorizes
// the landlord caller independently; end-user owner policies do not apply.
type FileSnapshots interface {
	// Check refuses unsupported storage drivers before a job or snapshot starts.
	Check(ctx context.Context) error
	Export(ctx context.Context, consume func(FileSnapshot, io.Reader) error) error
}

// ErrFileSnapshotDriver has a stable code for translated refusal at adapters.
var ErrFileSnapshotDriver = errors.New("files.snapshot_driver_unsupported")

const FileRestoresBinding = "files.restores"

// FileRestores validates archive file metadata before any target mutation and
// stages/publishes streams only inside a trusted, exclusively locked target.
type FileRestores interface {
	Check(context.Context) error
	Validate(context.Context, uint, TenantRestoreSource, []FileSnapshot) error
	Begin(context.Context, string) (FileRestoreSession, error)
}
type FileRestoreSession interface {
	Stage(context.Context, FileSnapshot, io.Reader) error
	RewriteRow(context.Context, TenantTableDefinition, []TenantSnapshotValue) error
	Publish(context.Context) error
	Verify(context.Context, []FileSnapshot) error
	Remove(context.Context) error
}
