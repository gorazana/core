package authz

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	contractsorm "github.com/goravel/framework/contracts/database/orm"
	contractsfoundation "github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/foundation"
	corecontracts "github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/facades"
	"github.com/gorazana/core/kernel/errs"
	"time"
)

// SeedPermissions persists a module-owned catalogue in the shared authorization store.
func SeedPermissions(owner string, definitions []security.Permission) error {
	// Reject the entire catalogue before writing any of it.
	if err := validatePermissions(owner, definitions); err != nil {
		return err
	}
	app := facades.App()
	catalogue, err := identityCatalogue(app)
	if err != nil {
		return err
	}
	if catalogue != nil {
		return catalogue.SeedLandlordPermissions(context.Background(), owner, definitions)
	}
	return permissionORM(app).Transaction(func(tx contractsorm.Query) error {
		for _, definition := range definitions {
			var existing []permissionRecord
			if err := tx.Where("name = ?", definition.Name).Limit(1).Get(&existing); err != nil {
				return err
			}
			if len(existing) > 0 {
				if existing[0].Module != owner {
					return fmt.Errorf("permission %q is already owned by module %q", definition.Name, existing[0].Module)
				}
				if existing[0].Description == definition.Label {
					continue
				}
			}
			var permission permissionRecord
			if err := tx.UpdateOrCreate(&permission, map[string]any{"name": definition.Name}, map[string]any{"module": owner, "description": definition.Label}); err != nil {
				return err
			}
		}
		return nil
	})
}

// permissionName is <module>.<resource>.<action> (PERM-01).
var permissionName = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`)
var moduleName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// ValidPermissionName reports whether name is a three-segment
// <module>.<resource>.<action> permission whose first segment is module.
// Every catalogue, installer and ability registry uses this one rule.
func ValidPermissionName(name, module string) bool {
	if len(name) > 100 || len(module) > 100 || !permissionName.MatchString(name) || !moduleName.MatchString(module) {
		return false
	}
	owner, _, _ := strings.Cut(name, ".")
	return owner == module
}

func validatePermissions(owner string, definitions []security.Permission) error {
	seen := make(map[string]struct{}, len(definitions))
	for _, definition := range definitions {
		if !ValidPermissionName(definition.Name, owner) || len(definition.Label) > 255 || strings.TrimSpace(definition.Label) == "" {
			return fmt.Errorf("invalid permission definition %q", definition.Name)
		}
		if _, exists := seen[definition.Name]; exists {
			return fmt.Errorf("duplicate permission definition %q", definition.Name)
		}
		seen[definition.Name] = struct{}{}
	}
	return nil
}

// LandlordPermissionNames lists the permissions installed in the landlord
// (platform) catalogue, so the platform shell can tell tenant-only apps from
// apps that also open on the landlord host.
func LandlordPermissionNames(ctx context.Context) (map[string]bool, error) {
	app := facades.App()
	catalogue, err := identityCatalogue(app)
	if err != nil {
		return nil, err
	}
	if catalogue != nil {
		return catalogue.LandlordPermissionNames(ctx)
	}
	var names []string
	if err := permissionORM(app).WithContext(ctx).Query().Model(&permissionRecord{}).Pluck("name", &names); err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(names))
	for _, name := range names {
		out[name] = true
	}
	return out, nil
}

// Older identity providers use the established SQL catalogue. Providers with
// independent storage supply the optional catalogue on their checker instead.
func identityCatalogue(app contractsfoundation.Application) (corecontracts.LandlordPermissionCatalogue, error) {
	if missingPermissionDependency(app) {
		return nil, errs.New(errs.Invalid, "core.authz.invalid_permission_registration", "core.errors.invalid")
	}
	value, err := app.Make(corecontracts.PermissionCheckerBinding)
	if err != nil {
		var missing *foundation.BindingNotFoundError
		if errors.As(err, &missing) && missing.Key == corecontracts.PermissionCheckerBinding {
			return nil, nil
		}
		return nil, err
	}
	catalogue, _ := value.(corecontracts.LandlordPermissionCatalogue)
	return catalogue, nil
}

// This private persistence shape avoids importing a feature module into core.
type permissionRecord struct {
	ID          uint `gorm:"primaryKey"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Name        string
	Module      string
	Description string
}

func (*permissionRecord) TableName() string { return "permissions" }
