# Gorazana core

The enterprise core for [Goravel](https://www.goravel.dev/) 1.18: composition
root, module registry and lifecycle, tenant-aware persistence foundations,
HTTP and Inertia response handling, shared contracts, permission
infrastructure, module tooling and the shared React UI kit with design
tokens. **It contains no module.** Identity, tenancy, settings, licensing and
every business capability are separate packages under `github.com/gorazana/*`
(`defender`, `tenancy`, `settings`, `licensing`, `features`, ...).

## Turn a Goravel app into a Gorazana app

```bash
# in a fresh Goravel 1.18 application
go run github.com/gorazana/core/cmd/gorazana@latest install --dry-run
go run github.com/gorazana/core/cmd/gorazana@latest install
cp .env.example .env && go run . artisan key:generate
go run . artisan migrate
npm ci && npm run types && npm run glyphs && npm run build
```

The installer moves the files it replaces (`main.go`, `bootstrap/`, `config/`,
`app/`, `routes/`, `database/`, `resources/`, `tests/` and the frontend
tooling) to `.gorazana-backup/<time>/`, writes the core composition root with an
empty module list, publishes the UI kit to `core/resources` and requires this
module. The bare app boots, migrates and serves; `/login` appears once an
identity package (gorazana/defender) is installed.

## Make a package

```bash
go run github.com/gorazana/core/cmd/gorazana@latest new-package <key> --group <group>
```

writes a standalone package in the module format (`module.go`, `module.json`,
providers, contracts, domain, use cases, ORM entities/mappers/repositories,
tenant migrations, HTTP, routes, React page, tests) with CI that runs it on
[gorazana/testbench](https://github.com/gorazana/testbench).

## Layout

| Path | What |
| --- | --- |
| `module/` | Module descriptors, registry, phases, lifecycle collection |
| `contracts/`, `blocks/` | Framework-free ports and shared types |
| `facades/`, `database/`, `http/`, `session/`, `authz/` | Goravel adapters and foundations |
| `workspace/` | Launcher, preferences and workspace pages |
| `console/` | Core commands and module tooling (`make:module`, `module:*`) |
| `resources/` | UI kit, design tokens, language files, brand placeholders |
| `installer/`, `cmd/gorazana` | Installer and package generator |
| `stubs/` | Application files the installer writes |

Status: v0.1 extracted from elcomware/enterprise-starter at
`d1e7d9d1`. The UI kit is published as-is; a redesigned UI comes later.
