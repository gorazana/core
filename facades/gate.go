package facades

import (
	"github.com/goravel/framework/contracts/auth/access"
	"github.com/goravel/framework/contracts/http"
)

func Gate(ctx ...http.Context) access.Gate {
	gate := App().MakeGate()
	if len(ctx) > 0 && ctx[0] != nil {
		return gate.WithContext(ctx[0])
	}
	return gate
}
