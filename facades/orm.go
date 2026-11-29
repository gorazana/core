package facades

import (
	"github.com/goravel/framework/contracts/database/orm"

	"github.com/gorazana/core/database"
)

// Orm is Goravel's ORM, adapted so request contexts never reach the database
// driver as Goravel's pooled HTTP wrapper and named connections resolve
// serially (database.SafeOrm, RACE-01).
func Orm() orm.Orm {
	return database.SafeOrm(App().MakeOrm())
}
