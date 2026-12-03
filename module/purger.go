package module

import (
	"context"

	"github.com/gorazana/core/kernel/scope"
)

// Purger is implemented by a Module that keeps records about other modules.
// Purge may return partial reports together with a classified error.
type Purger interface {
	Purge(ctx context.Context, req PurgeRequest) ([]PurgeReport, error)
}

// PurgeRequest selects another module's records for counting or deletion.
type PurgeRequest struct {
	Module     string
	Names      []string       // Registered names recorded in the lock.
	ExactNames bool           // Match only Names, never the module key prefix.
	Tenant     scope.TenantID // Zero for installation rows; otherwise the caller holds the tenant's operation lock.
	Apply      bool           // False counts only.
	Files      bool           // Delete stored files too; otherwise count them only.
}

// PurgeReport reports counted or deleted records under the purger's owned key.
type PurgeReport struct {
	Key   string // "<owner>.<what>".
	Label string // Translation key describing the rows.
	Rows  int64
	Files int64
}
