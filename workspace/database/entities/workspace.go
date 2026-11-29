package entities

import (
	"time"

	"github.com/gorazana/core/database"
)

type WorkspacePin struct {
	UserID    uint   `gorm:"primaryKey"`
	AppKey    string `gorm:"primaryKey"`
	Position  int
	CreatedAt time.Time
}

func (WorkspacePin) TableName() string { return "workspace_pins" }

type WorkspaceVisit struct {
	UserID    uint   `gorm:"primaryKey"`
	AppKey    string `gorm:"primaryKey"`
	VisitedAt time.Time
}

func (WorkspaceVisit) TableName() string { return "workspace_visits" }

type WorkspaceSetting struct {
	UserID    uint `gorm:"primaryKey"`
	Settings  string
	UpdatedAt time.Time
}

func (WorkspaceSetting) TableName() string { return "workspace_settings" }

// Tenant workspace preferences (member_workspace_*), in the tenant's store.
// Times are UTC nanoseconds, as the tables have always held them.

type MemberWorkspacePin struct {
	database.TenantColumn
	UserID   uint   `gorm:"column:user_id;primaryKey;autoIncrement:false"`
	AppKey   string `gorm:"column:app_key;primaryKey"`
	Position int64  `gorm:"column:position"`
}

func (MemberWorkspacePin) TableName() string { return "member_workspace_pins" }

type MemberWorkspaceVisit struct {
	database.TenantColumn
	UserID    uint   `gorm:"column:user_id;primaryKey;autoIncrement:false"`
	AppKey    string `gorm:"column:app_key;primaryKey"`
	VisitedAt int64  `gorm:"column:visited_at"`
}

func (MemberWorkspaceVisit) TableName() string { return "member_workspace_visits" }

type MemberWorkspaceSetting struct {
	database.TenantColumn
	UserID    uint   `gorm:"column:user_id;primaryKey;autoIncrement:false"`
	Settings  string `gorm:"column:settings"`
	UpdatedAt int64  `gorm:"column:updated_at;autoUpdateTime:false"`
}

func (MemberWorkspaceSetting) TableName() string { return "member_workspace_settings" }
