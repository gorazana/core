// backup.go: read-only backup monitoring, owned and implemented by Backup.
//
// Contract          Binding key              Implemented by  Used by
// BackupStatistics  BackupStatisticsBinding  Backup          Health (optional, platform only)
// TenantBackups     TenantBackupsBinding     Backup          core/console module:purge (optional)
package contracts

import (
	"context"
	"time"
)

const BackupStatisticsBinding = "backup.statistics"

// BackupStatistics exposes safe monitoring facts only: never archive contents,
// object keys, filesystem paths or encryption material.
type BackupStatistics interface {
	// Summary includes every non-archived tenant, including those without a
	// successful backup or verification. staleDays must be positive.
	Summary(ctx context.Context, staleDays int) (BackupSummary, error)
}

type TenantBackupStatistics struct {
	TenantID            uint
	LastBackup          time.Time // zero means unknown
	LastVerifiedRestore time.Time // zero means unknown; successful verify-only run
}

type BackupSummary struct {
	Tenants   []TenantBackupStatistics
	StaleDays int
	AsOf      time.Time
	// StaleTenants counts tenants with either known timestamp older than the
	// window. MissingTenants counts tenants missing either timestamp; a tenant
	// can occur in both counts. Missing data is never evidence of success.
	StaleTenants   int
	MissingTenants int
}

// TenantBackupsBinding resolves TenantBackups. Backup binds it.
const TenantBackupsBinding = "backup.tenant_backups"

// TenantBackups takes one organisation's encrypted backup now, before a
// destructive operator tool continues. operatorID is the platform operator
// the tool runs for; Backup rechecks that operator's explicit backup
// permission and records them as the archive's creator. operationID names
// the run, letters, digits, "_" and "-" only; repeating it returns the
// archive it already produced. The capability is optional: without it the
// tool must be told explicitly to continue without a snapshot.
type TenantBackups interface {
	Backup(ctx context.Context, operatorID, tenantID uint, operationID string) (archiveID string, err error)
}
