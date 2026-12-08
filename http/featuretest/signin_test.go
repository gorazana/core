package featuretest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"
	foundationjson "github.com/goravel/framework/foundation/json"
	frameworksession "github.com/goravel/framework/session"

	"github.com/gorazana/core/contracts/security"
	securityfake "github.com/gorazana/core/contracts/security/fake"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/testing/fakes"
)

func sessionApp(t *testing.T, opts ...fakes.Option) (foundation.Application, *frameworksession.Manager) {
	t.Helper()
	app := fakes.App(t, opts...)
	cfg := app.MakeConfig()
	for key, value := range map[string]any{"session.default": "file", "session.files": t.TempDir(), "session.cookie": "fixture_session", "session.gc_interval": -1, "session.drivers.file.driver": "file"} {
		cfg.Add(key, value)
	}
	manager := frameworksession.NewManager(cfg, foundationjson.New())
	app.Instance(binding.Session, manager)
	return app, manager
}

// readSession reads the session the client's cookie names, as StartSession would.
func readSession(t *testing.T, manager *frameworksession.Manager, c *Client) string {
	t.Helper()
	cookie := c.Cookies["fixture_session"]
	if cookie == nil {
		t.Fatalf("no session cookie: %v", c.Cookies)
	}
	driver, err := manager.Driver()
	if err != nil {
		t.Fatal(err)
	}
	session, err := manager.BuildSession(driver, cookie.Value)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.ReleaseSession(session)
	session.Start()
	value, _ := session.Get(securityfake.SessionKey).(string)
	return value
}

func TestSignInOpensAFakeSessionThatAuthenticatesOnlyItsGrants(t *testing.T) {
	app, manager := sessionApp(t)
	store := fakes.Security(app)
	ctx := scope.WithTenant(t.Context(), 1)
	if _, err := securityfake.NewCatalogue(store).Sync(ctx, "notes", []security.Permission{{Name: "notes.items.view", Label: "notes.view"}, {Name: "notes.items.edit", Label: "notes.edit"}}); err != nil {
		t.Fatal(err)
	}
	invited, err := securityfake.NewAccounts(store).Invite(ctx, security.Invitation{Name: "Member", Email: "member@example.test", Grant: []string{"notes.items.view"}})
	if err != nil {
		t.Fatal(err)
	}
	member := invited.Account
	c := &Client{T: t, Cookies: map[string]*http.Cookie{}}
	SignIn(c, app, 1, member)
	token := readSession(t, manager, c)
	identity, _ := app.Make(security.IdentityBinding)
	actor, err := identity.(security.Identity).Authenticate(ctx, &securityfake.Request{Values: map[string]string{securityfake.SessionKey: token}})
	if err != nil || actor.ID != member {
		t.Fatalf("signed-in session authenticates %+v, %v", actor, err)
	}
	permissions, _ := app.Make(security.PermissionsBinding)
	signedIn := scope.WithActor(ctx, actor)
	for name, want := range map[string]bool{"notes.items.view": true, "notes.items.edit": false} {
		if ok, err := permissions.(security.Permissions).Allows(signedIn, name); ok != want || err != nil {
			t.Fatalf("%s = %v, %v; want %v", name, ok, err, want)
		}
	}
	if _, err := identity.(security.Identity).Authenticate(scope.WithTenant(t.Context(), 2), &securityfake.Request{Values: map[string]string{securityfake.SessionKey: token}}); err == nil {
		t.Fatal("a tenant-1 session authenticated in tenant 2")
	}
}

func TestSignInRefusesAnApplicationWithoutTheSecurityFake(t *testing.T) {
	if mode := os.Getenv("FEATURETEST_SIGNIN_REFUSAL"); mode != "" {
		app, _ := sessionApp(t, fakes.Open())
		if mode == "other" {
			app, _ = sessionApp(t)
			app.Instance(security.IdentityBinding, otherIdentity{})
		}
		SignIn(&Client{T: t, Cookies: map[string]*http.Cookie{}}, app, 1, 7)
		return
	}
	for _, mode := range []string{"open", "other"} {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestSignInRefusesAnApplicationWithoutTheSecurityFake$", "-test.count=1")
		cmd.Env = append(os.Environ(), "FEATURETEST_SIGNIN_REFUSAL="+mode)
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), "security.identity") {
			t.Fatalf("%s: SignIn did not fail naming security.identity: %v\n%s", mode, err, out)
		}
	}
}

type otherIdentity struct{ security.Identity }

func TestFeaturetestSourceNamesNoPassword(t *testing.T) {
	password := regexp.MustCompile(`(?i)password`)
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.Ident:
				if password.MatchString(n.Name) {
					t.Errorf("%s: identifier %s", file, n.Name)
				}
			case *ast.BasicLit:
				if value, err := strconv.Unquote(n.Value); err == nil && password.MatchString(value) {
					t.Errorf("%s: literal %q", file, value)
				}
			}
			return true
		})
	}
}
