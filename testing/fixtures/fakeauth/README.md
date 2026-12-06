# Synthetic identity provider

`fakeauth` is a small, **test-only** implementation of core's identity contracts.
It proves that Tenancy can resolve accounts, provision a tenant owner, authorize
requests, and seed permission catalogues through an alternative provider. All
state lives in memory. No database tables, authentication routes, sessions,
password hashes, or email delivery belong to this fixture.

The provider refuses registration unless **both** `FAKEAUTH_TEST_ONLY=1` and
the application configuration `app.env=testing` are present. Set `APP_ENV=testing`
for normal Goravel configuration. It has no production mode. Its temporary
password strings are deliberately predictable, are never accepted by a login
endpoint, and only exercise the owner-provisioning response contract.

## Composition

This is a separate Go module at
`github.com/gorazana/core/testdata/fakeauth`, pinned to core **v0.4.0**, Goravel
**v1.18.0**, and Go **1.26.11**. It is a checkout fixture: nested modules are
excluded from core's published module archive. Clone core when using it; it
does not need a separate repository or a release tag.

From the core checkout, with a sibling Tenancy checkout:

```bash
export APP_ENV=testing FAKEAUTH_TEST_ONLY=1
go run ./cmd/gorazana testbench init --core .
go run ./cmd/gorazana testbench add ./testing/fixtures/fakeauth ../tenancy
go run ./cmd/gorazana testbench test ./testing/fixtures/fakeauth
go run ./cmd/gorazana testbench test ../tenancy
```

The module key is `fakeauth`, and `Module()` returns a `module.New` descriptor.
Its schema-2 manifest requires core `^0.8.0`, declares no UI pages, and advertises
the following capabilities at interface version `1.0`:

| Binding | Fixture capability |
| --- | --- |
| `security.landlord_accounts` | `LandlordAccounts` and `LandlordAccountDirectory` |
| `security.tenant_accounts` | `TenantAccounts` |
| `security.current_identity` | `CurrentIdentity` |
| `security.permission_checker` | `PermissionChecker` and `LandlordPermissionCatalogue` |
| `security.tenant_permissions` | `TenantPermissionInstaller` |
| `workspace.actors` | `WorkspaceActors`, for core's signed-in shell |
| `fakeauth.fixture` | The same `*Fixture`, for controlled test setup |

Resolve `fakeauth.fixture` after boot to prepare a scenario. A manually composed
test can instead use `&fakeauth.Provider{Fixture: fakeauth.New()}`. Every binding
resolves the same fixture instance. Installing multiple identity providers in
one application remains a duplicate-binding error.

`workspace.actors` is the established public core presentation contract. Its
exact shared name is recorded in manifest ownership metadata. Profiles contain
only the active account's name, email, and ID in the trusted realm; empty role
labels confer no permission. `FindByEmail` uses the same realm boundary.

## Controlled accounts and identities

`New()` supplies two active, synthetic landlord accounts: `OperatorID` (41,
`operator@fakeauth.test`) and `SecondID` (42, `second@fakeauth.test`). Neither has
permission grants. `PutLandlord` changes account data, and `DeleteLandlord`
simulates deletion. The directory returns requested existing accounts with
their exact status; it omits zero, missing, and deleted IDs. Only the explicit
status `active` authenticates or authorizes an account. Updating or deleting an
account invalidates already issued identity claims.

For a direct contract or use-case test:

```go
fixture := fakeauth.New()
ctx := fixture.WithIdentity(context.Background(), fakeauth.OperatorID)
if err := fixture.Grant(ctx, fakeauth.OperatorID, "tenancy.tenants.create"); err != nil {
    t.Fatal(err)
}
```

For an HTTP test using the installed fixture:

```go
fixture, err := facades.Resolve[*fakeauth.Fixture](fakeauth.FixtureBinding)
if err != nil {
    t.Fatal(err)
}
ctx := fixture.WithIdentity(context.Background(), fakeauth.OperatorID)
request := httptest.NewRequestWithContext(ctx, "GET", "http://localhost/api/admin/tenants", nil)
```

These helpers attach a private identity claim to a **trusted test context**;
they do not read HTTP headers or bypass route authorization. An unclaimed
request remains anonymous. The claim is bound to the issuing fixture, account
revision, and realm. A landlord claim cannot authenticate a tenant request.

Tenant account operations require a resolved nonzero `scope.From(ctx).Tenant`. Each tenant
gets its own synthetic owner with ID 1, making accidental cross-tenant grants
observable. `WithIdentity` uses the scope already present in its context;
`WithTenantIdentity(ctx, tenantID, ownerID)` prepares an HTTP claim before
Tenancy's host middleware supplies the actual scope. The helper never installs
a scope. Identity resolution refuses a mismatched tenant. Resetting an owner
password invalidates its earlier identity claims.

## Permission catalogues

The provider declares its private identity context key through
`module.SensitiveContext`. Call `registry.Providers(app.MakeConfig())` before
provider registration, so the registry installs the log exclusion before any
fixture or application provider can log with context. The declaration resolves
no service and reads no configuration.

Landlord seeding takes an explicit owner and final `security.Permission` items,
validates the complete batch, and records definitions without authorizing anyone. Tests grant
individual named abilities with `Grant`; there is no allow-all administrator.
The landlord catalogue capability lets normal core permission seeders and the
workspace shell run without an identity provider's SQL schema.

Tenant installation accepts only names and owners declared in the registered
tenant catalogue. The provider binds its owning application before use;
`InstallRegistered` reads that application's `module.Of(app)` registry through
`security.Declarations` by default. `TenantOnly` (the zero value) and `Everywhere`
enter the tenant catalogue; `InstallationOnly` does not. Missing or invalid
registries return an error without installing or granting permissions. A unit
test can set `Fixture.Registered` before concurrent use.
Installation is idempotent; `grantOwner=true` grants only that tenant's owner.
Pruning removes the selected module's definitions and grants in one realm.
The `fakeauth`, `access`, and `tenancy` catalogues are protected from pruning.
The fixture models direct grants, so prune counts use `UserGrants`; it has no
role schema.

Tenancy's provider-independent scenarios use these contracts. Tests of an
actual provider's login, password-change pages, session persistence, or database
schema belong to that provider's integration composition. This fixture does
not pretend to implement those features.

## Verify the fixture itself

From this directory, use an uncommitted alternate modfile to select the local
core checkout while preserving the published requirements in `go.mod`:

```bash
fixture_check=$(mktemp -d)
core_checkout=$(cd ../../.. && pwd)
cp go.mod "$fixture_check/local.mod"
cp go.sum "$fixture_check/local.sum"
go mod edit -modfile="$fixture_check/local.mod" -replace="github.com/gorazana/core=$core_checkout"
go test -modfile="$fixture_check/local.mod" -count=1 ./...
go vet -modfile="$fixture_check/local.mod" ./...
```

Contract tests cover active/inactive/deleted account lookup, realm and fixture
isolation, owner lifecycle and claim invalidation, explicit grants, catalogue
installation and pruning, cancellation, startup guards, and manifest parity
with the live descriptor. Registration is exercised with no SQL, auth, or
router service available. The broader Tenancy testbench proves integration
with the real application and database lifecycle.
