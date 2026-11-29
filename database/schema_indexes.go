package database

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/goravel/framework/contracts/database/schema"
)

// IndexName matches the name Goravel's Blueprint.Index gives columns
// (framework@v1.18.0 database/schema/blueprint.go:714-729).
func IndexName(s schema.Schema, table string, columns ...string) string {
	name := strings.ToLower(s.Orm().Config().Prefix + table + "_" + strings.Join(columns, "_") + "_index")
	return strings.NewReplacer("-", "_", ".", "_").Replace(name)
}

// IndexExists reports whether table has the named index, returning
// introspection errors instead of treating them as absence.
func IndexExists(s schema.Schema, table, name string) (bool, error) {
	orm := s.Orm()
	if orm.Config().Driver == "SQLite" {
		pool, err := orm.DB()
		if err != nil {
			return false, err
		}
		if pool == nil {
			return false, fmt.Errorf("schema has no SQL pool")
		}
		var count int
		err = pool.QueryRow("SELECT COUNT(*) FROM pragma_index_list(?) WHERE name = ?", orm.Config().Prefix+table, name).Scan(&count)
		return count > 0, err
	}
	if orm.Config().Driver == "PostgreSQL" {
		name = postgresIdentifier(name)
	}
	indexes, err := s.GetIndexes(table)
	if err != nil {
		return false, err
	}
	for _, index := range indexes {
		if index.Name == name {
			return true, nil
		}
	}
	return false, nil
}

// postgresIdentifier truncates name the way PostgreSQL stores identifiers
// longer than NAMEDATALEN-1 (63) bytes, so long Blueprint index names match
// what GetIndexes reports.
func postgresIdentifier(name string) string {
	const limit = 63
	if len(name) <= limit {
		return name
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(name[cut]) {
		cut--
	}
	return name[:cut]
}

// EnsureIndexes adds each missing secondary index on table, so migrations
// that call it can run Up repeatedly.
func EnsureIndexes(s schema.Schema, table string, indexes ...[]string) error {
	var missing [][]string
	for _, columns := range indexes {
		exists, err := IndexExists(s, table, IndexName(s, table, columns...))
		if err != nil {
			return err
		}
		if !exists {
			missing = append(missing, columns)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return s.Table(table, func(t schema.Blueprint) {
		for _, columns := range missing {
			t.Index(columns...)
		}
	})
}

// DropIndexes removes indexes created by EnsureIndexes when present.
func DropIndexes(s schema.Schema, table string, indexes ...[]string) error {
	var present []string
	for _, columns := range indexes {
		name := IndexName(s, table, columns...)
		exists, err := IndexExists(s, table, name)
		if err != nil {
			return err
		}
		if exists {
			present = append(present, name)
		}
	}
	if len(present) == 0 {
		return nil
	}
	return s.Table(table, func(t schema.Blueprint) {
		for _, name := range present {
			t.DropIndexByName(name)
		}
	})
}
