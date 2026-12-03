// api.go: optional credentials capability owned by API.
//
// Contract       Binding           Implemented by  Consumers
// APICredentials APICredentialsBinding API          core HTTP, Access adapters
package contracts

import (
	"context"
	"errors"

	"github.com/gorazana/core/contracts/security"
)

const APICredentialsBinding = "api.credentials"
const APIPermissionCatalogueBinding = "access.api_permission_catalogue"

// APIPermissionCatalogue exposes an active human's currently granted
// definitions, for explicitly selecting delegable token scopes in either realm.
// Access owns this read; API never imports Access persistence or domain types.
type APIPermissionCatalogue interface {
	Available(context.Context, uint) ([]security.Permission, error)
}

var ErrAPIUnavailable = errors.New("API authentication is temporarily unavailable")
var ErrAPIRateLimited = errors.New("API token rate limit exceeded")

// Service-account identities are disjoint from ordinary member and support IDs.
const APIIdentityBase uint = ServiceIdentityBase

func IsAPIIdentity(id uint) bool { return IsServiceIdentity(id) }

// APIActor identifies a verified bearer principal. Personal tokens retain the
// person's ID; service accounts use a distinct identity with a human owner.
// Neither the secret nor its verifier belongs in a request context.
type APIActor struct {
	ID      uint
	OwnerID uint
	Name    string
	Prefix  string
}

// APICredentials is optional. Absence never enables bearer authentication.
// Current and Allows re-read credential state and current grants; callers must
// not memoise authorization across requests. Authenticate records use and
// applies a fail-closed rate limit before returning an actor.
type APICredentials interface {
	Authenticate(context.Context, string, string) (APIActor, error)
	Current(context.Context, string) (APIActor, error)
	Allows(context.Context, string, uint, string) (bool, error)
}
