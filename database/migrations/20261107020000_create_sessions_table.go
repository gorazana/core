package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/gorazana/core/facades"
)

type CreateSessionsTable struct{}

func (*CreateSessionsTable) Signature() string { return "20261107020000_create_sessions_table" }

// Connection keeps the migration aligned with the configured session SQL connection.
func (*CreateSessionsTable) Connection() string {
	connection := facades.Config().GetString("session.drivers.database.connection")
	if connection == "" {
		return facades.Config().GetString("database.default")
	}
	return connection
}

func (*CreateSessionsTable) Up() error {
	if facades.Schema().HasTable("sessions") {
		return nil
	}
	return facades.Schema().Create("sessions", func(table schema.Blueprint) {
		table.String("id", 255)
		table.Primary("id")
		table.Text("payload")
		table.BigInteger("last_activity")
		table.Index("last_activity")
	})
}

func (*CreateSessionsTable) Down() error { return facades.Schema().DropIfExists("sessions") }
