package database

import (
	"strings"

	contractsorm "github.com/goravel/framework/contracts/database/orm"

	"github.com/gorazana/core/module"
)

// OwnedBy returns a WHERE condition and its arguments matching the rows whose
// column holds a registry name of the purged module: every name under
// "<module>." and the module's exact extra names. column is a fixed column
// name written by the caller, never input.
//
// "_" is a LIKE wildcard and module keys may contain it, so the prefix is
// escaped: purging "pay_roll" must not match "payXroll.runs".
func OwnedBy(column string, purge module.PurgeRequest) (string, []any) {
	if purge.Module == "" {
		return "1 = 0", nil
	}
	if purge.ExactNames {
		return exactNames(column, purge)
	}
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(purge.Module)
	condition, args := column+` LIKE ? ESCAPE '\'`, []any{escaped + ".%"}
	if len(purge.Names) > 0 {
		condition, args = "("+condition+" OR "+column+" IN ?)", append(args, purge.Names)
	}
	return condition, args
}

// CountOrDelete counts the rows a purge query matches (apply false) or
// deletes them (apply true) and returns that number. model is the query's
// entity, passed to Delete.
func CountOrDelete(query contractsorm.Query, model any, apply bool) (int64, error) {
	return countOrDelete(query, model, apply)
}

// PurgeTenantTable is CountOrDelete for one of the handler owner's tenant
// tables matched by OwnedBy(column), counting nothing when the owner's own
// tables are gone (it was purged itself and is still installed).
func PurgeTenantTable(t TenantDB, column string, model TenantOwned, purge module.PurgeRequest) (int64, error) {
	present, err := t.HasTable(tableOf(model))
	if err != nil || !present {
		return 0, err
	}
	condition, args := OwnedBy(column, purge)
	return countOrDelete(t.Model(model).Where(condition, args...), model, purge.Apply)
}

// PurgeLandlordTable is PurgeTenantTable for a central table.
func PurgeLandlordTable(query func() contractsorm.Query, column string, model any, purge module.PurgeRequest) (int64, error) {
	present, err := HasLandlordTable(query(), tableOf(model))
	if err != nil || !present {
		return 0, err
	}
	condition, args := OwnedBy(column, purge)
	return countOrDelete(query().Model(model).Where(condition, args...), model, purge.Apply)
}

func countOrDelete(query contractsorm.Query, model any, apply bool) (int64, error) {
	if !apply {
		return query.Count()
	}
	result, err := query.Delete(model)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected, nil
}

// HasTable reports whether the tenant's connection holds a table. A purge
// handler of an installed module whose own tables were purged before its
// removal checks this, so purging another module is not blocked by it.
func (t TenantDB) HasTable(table string) (bool, error) {
	return tableOn(t.query, t.Name(table))
}

// HasLandlordTable is HasTable for a central query.
func HasLandlordTable(query contractsorm.Query, table string) (bool, error) {
	return tableOn(query, table)
}

func tableOn(query contractsorm.Query, physical string) (bool, error) {
	statement := "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?"
	if strings.Contains(strings.ToLower(query.Driver()), "postgres") {
		statement = "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = ?"
	}
	var count int64
	if err := query.Raw(statement, physical).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

// OwnedApp is OwnedBy for launcher app keys, which are "<module>" or
// "<module>-…" (core/module ownership rules), plus the exact recorded names.
func OwnedApp(column string, purge module.PurgeRequest) (string, []any) {
	if purge.Module == "" {
		return "1 = 0", nil
	}
	if purge.ExactNames {
		return exactNames(column, purge)
	}
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(purge.Module)
	condition := "(" + column + ` = ? OR ` + column + ` LIKE ? ESCAPE '\'`
	args := []any{purge.Module, escaped + "-%"}
	if len(purge.Names) > 0 {
		condition, args = condition+" OR "+column+" IN ?", append(args, purge.Names)
	}
	return condition + ")", args
}

// exactNames matches only the recorded names (none: nothing).
func exactNames(column string, purge module.PurgeRequest) (string, []any) {
	if len(purge.Names) == 0 {
		return "1 = 0", nil
	}
	return column + " IN ?", []any{purge.Names}
}

// tableOf is an entity's table (Goravel's TableName convention).
func tableOf(model any) string {
	if named, ok := model.(interface{ TableName() string }); ok {
		return named.TableName()
	}
	return ""
}
