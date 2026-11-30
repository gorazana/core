package module

// TargetMetadata declares application files published by a target package.
// Publication is explicit and owned; importing the descriptor never writes files.
type TargetMetadata struct {
	Files []TargetFileMetadata `json:"files"`
}

type TargetFileMetadata struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Template    bool   `json:"template,omitempty"`
	Executable  bool   `json:"executable,omitempty"`
}

// SyncMetadata is explicit opt-in for individual module-owned entities. It is
// declarative; the presence of metadata never starts a synchronization service.
type SyncMetadata struct {
	Entities []SyncEntityMetadata `json:"entities"`
}

type SyncEntityMetadata struct {
	Key            string `json:"key"`
	IDField        string `json:"idField"`
	RevisionField  string `json:"revisionField"`
	ConflictPolicy string `json:"conflictPolicy"`
}
