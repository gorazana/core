# Build an invoices package and install it in an app

You will create two sibling directories. `myapp/` is the application you will run. `invoices/` is an independently versioned Go package that supplies a permission-checked Items page at `/invoices`. Its private test app lives under `invoices/.testbench/app/`. The package can be developed and tested before anyone installs it.

The walkthrough uses Bash or Git Bash, Go **1.26.11**, Goravel **v1.18.0**, Node.js **22**, npm, tygo **v0.2.21** and the **v0.6.0** Gorazana CLI. Complete [machine setup and Git authentication](../README.md#set-up-your-machine) first. The publication step requires permission to create a repository and push a tag. Commands using `@v0.6.0` and Defender `@v0.3.0` require those tags to be available to your account.

## 1. Start with a bare application

From a clean working directory, choose the GitHub owner that will publish your package. Use your own account or an organisation you control in place of `myorg`. Keep the same terminal open so the variables remain available.

```bash
ORG=myorg
WORK="$(pwd)"
gorazana doctor
gorazana new myapp --no-interaction
cd myapp
gorazana serve -v
```

Open **http://127.0.0.1:3000/**. The bare homepage shows that the host boots before you install identity, tenancy or business packages. Stop it with Ctrl+C.

## 2. Generate the package alongside the app

```bash
cd "$WORK"
gorazana new-package invoices --org "$ORG"
cd invoices
go mod tidy
go test ./...
```

Open `go.mod` and check the module path is `github.com/<your-owner>/invoices`. Open `module.json`: the key is `invoices`, and the package declares its compatible core range, permissions and service bindings. The package serves the tenant realm, the default: its permissions are `TenantOnly`, its scoped migration creates the `invoices_items` table in each organisation's store, and its repository reads and writes through `database.Scoped`, so every query is limited to the organisation in scope. It works unchanged with core alone, with an identity provider alone, and with a tenancy provider; on an installation host its page answers 404.

Trace one request through `routes/web.go`, the HTTP controller, `usecases/items.go` and `database/repositories/items.go`. The list use case requires `invoices.items.view`; saving requires `invoices.items.edit`. Change the domain and use-case tests when replacing the sample item fields with your invoice rules. Ordinary `go test ./...` skips directories starting with an underscore, including the app-dependent feature tests.

## 3. Run the package in its own app

From `invoices/`:

```bash
gorazana testbench init --version v0.6.0
gorazana testbench add .
gorazana testbench test .
gorazana testbench serve -v
```

Open **http://127.0.0.1:3000/invoices**. You should see the package's Items page or empty state. The bench links the current checkout, supplies a test identity with the package's declared permissions, builds the frontend and runs the feature tests from `_testbench/feature/` inside the app. No Defender or Tenancy checkout is needed for this standalone run. Production apps select actual contract providers.

Stop the server with Ctrl+C. The disposable app can stay in place for another test run, or you can remove it:

```bash
gorazana testbench reset
```

## 4. Publish the version you tested

Create a new, empty private GitHub repository named **invoices** owned by `$ORG`. In its **Settings → Secrets and variables → Actions**, add the repository secret **GORAZANA_CI_TOKEN** with read access to the private dependencies used by the generated workflow. GitHub Free private repositories need their own repository secrets. The bench's local app is excluded by the package's generated `.gitignore`.

From `invoices/`, review the generated files and push the first commit:

```bash
git init -b main
git add .
git status --short
git commit -m "Add invoices module and standalone bench tests"
git remote add origin "https://github.com/$ORG/invoices.git"
git push -u origin main
```

When the repository's CI passes for that commit, tag **that tested commit**. If you continued editing locally, use its Git SHA in place of `HEAD`.

```bash
git tag -a v0.1.0 HEAD -m "Invoices v0.1.0"
git push origin refs/tags/v0.1.0
```

## 5. Install the published package in myapp

Ensure Go fetches your private package directly as well as the Gorazana packages. Install Defender into the bare app first to supply the real identity and permission services. Then install the version you published.

```bash
cd "$WORK/myapp"
private_patterns="$(go env GOPRIVATE)"
export GOPRIVATE="${private_patterns:+$private_patterns,}github.com/$ORG/*"
gorazana add defender@v0.3.0
gorazana add "github.com/$ORG/invoices@v0.1.0"
go list -m "github.com/$ORG/invoices"
```

With `ORG=myorg` the package command is `gorazana add github.com/myorg/invoices@v0.1.0`. Check the selected version in the `go list` output, the descriptor in `bootstrap/modules.go`, the snapshot in `modules/finance/invoices/` and the entry in `modules.lock.json`. The install builds the composed app and runs migrations. A missing provider or incompatible core range is reported before installation proceeds.

For a **fresh local app**, create a development administrator and seed the declared permissions. Supply your own password at the hidden prompt:

```bash
export AUTH_SEED_EMAIL=owner@example.test
read -rs -p 'Local administrator password: ' AUTH_SEED_PASSWORD
echo
export AUTH_SEED_PASSWORD
go run . artisan db:seed
unset AUTH_SEED_PASSWORD AUTH_SEED_EMAIL
gorazana serve -v
```

Visit **http://127.0.0.1:3000/login**, sign in, and open **/invoices**. If your account lacks access, grant its role `invoices.items.view` using the installed identity provider. Declarative package permissions make grants available to the host; installing a package does not grant them to every user. The completed app uses the tagged package from Go modules and its own SQLite database. The bench account and its data are separate.

## Try the installation variant

A platform-level package, such as an operator console, serves the installation realm instead. Stop the app and run the following from the same workspace. Its permissions are `InstallationOnly` and its rows live in installation tables (`database.Installation`). It serves only applications whose tenancy provider gives them an installation host; with core alone or an identity provider alone its page answers 404 on every host, which is safe.

```bash
cd "$WORK"
gorazana new-package console --org "$ORG" --installation
cd console
gorazana testbench init --version v0.6.0
gorazana testbench add .
gorazana testbench test .
```

To exercise real providers on the bench, add their local checkouts alongside the package in one call. For example, from `invoices/` with sibling Defender and Tenancy repositories, run `gorazana testbench add ../defender ../tenancy .`. The bench reports which contracts are now provided by real packages.

For future maintenance, start an app update with `gorazana upgrade --to <released-version> --dry-run`. A core-major migration in a package uses `gorazana upgrade-package --to v2` once the target major exists. [Upgrade behavior and release policy](../README.md#upgrade-an-app)
