package featuretest

import (
	"net/http"

	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/contracts/security"
	securityfake "github.com/gorazana/core/contracts/security/fake"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/testing/fakes"
)

// SignIn opens a session of the security fake for actor in tenant's realm and
// stores it in c's server-side session through Goravel's session manager
// (no route is called). It fails the test unless app is a testing/fakes.App
// whose security.identity is the fake.
func SignIn(c *Client, app foundation.Application, tenant scope.TenantID, actor scope.ActorID) {
	c.T.Helper()
	store := fakes.Security(app)
	value, err := app.Make(security.IdentityBinding)
	if _, fake := value.(*securityfake.Identity); store == nil || err != nil || !fake {
		c.T.Fatalf("featuretest.SignIn needs security.identity bound to the security fake of testing/fakes.App (found %T, %v)", value, err)
	}
	token := store.SignIn(tenant, actor).Values[securityfake.SessionKey]
	manager := app.MakeSession()
	driver, err := manager.Driver()
	if err != nil {
		c.T.Fatalf("featuretest.SignIn: session driver: %v", err)
	}
	session, err := manager.BuildSession(driver)
	if err != nil {
		c.T.Fatalf("featuretest.SignIn: session: %v", err)
	}
	defer manager.ReleaseSession(session)
	session.Start()
	session.Put(securityfake.SessionKey, token)
	if err := session.Save(); err != nil {
		c.T.Fatalf("featuretest.SignIn: save session: %v", err)
	}
	c.Cookies[session.GetName()] = &http.Cookie{Name: session.GetName(), Value: session.GetID()}
}
