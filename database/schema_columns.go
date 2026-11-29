// Package database holds shared persistence infrastructure, not business entities.
package database

import (
	"fmt"
	"strings"

	"github.com/goravel/framework/contracts/database/schema"
)

// ColumnExists preserves introspection errors instead of treating them as a
// missing column. Goravel SQLite v1.18 scans the composite-PK ordinal into bool;
// querying the column name directly avoids that driver bug without vendor edits.
func ColumnExists(s schema.Schema, table, column string) (bool, error) {
	orm := s.Orm()
	if orm.Config().Driver == "SQLite" {
		pool, err := orm.DB()
		if err != nil {
			return false, err
		}
		if pool == nil {
			return false, fmt.Errorf("schema has no SQL pool")
		}
		name := orm.Config().Prefix + strings.ReplaceAll(table, ".", "__")
		var count int
		err = pool.QueryRow("SELECT COUNT(*) FROM pragma_table_xinfo(?) WHERE name = ?", name, column).Scan(&count)
		return count > 0, err
	}
	columns, err := s.GetColumns(table)
	if err != nil {
		return false, err
	}
	for _, item := range columns {
		if item.Name == column {
			return true, nil
		}
	}
	return false, nil
}
