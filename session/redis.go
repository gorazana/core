package session

import (
	"errors"

	"github.com/goravel/framework/contracts/config"
	contractssession "github.com/goravel/framework/contracts/session"
	redisfacades "github.com/goravel/redis/facades"
)

// NewRedis resolves the official Goravel Redis driver, which implements session.Driver.
func NewRedis(config config.Config) (contractssession.Driver, error) {
	if config.GetInt("session.lifetime", 120) <= 0 {
		return nil, errors.New("session lifetime must be positive")
	}
	connection := config.GetString("session.drivers.redis.connection", "default")
	client, err := redisfacades.Instance(connection)
	if err != nil {
		return nil, err
	}
	// v1.18's client factory can return nil without an error after a failed PING.
	// Reject that result before it becomes a nil client inside the session driver.
	if client == nil {
		//lint:ignore ST1005 Redis is the proper name of the unavailable session backend.
		return nil, errors.New("Redis session connection is unavailable")
	}
	return redisfacades.Session("redis")
}
