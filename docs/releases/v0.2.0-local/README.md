# v0.2.0 local release proof

Verified core commit: `43ef75145bcf198e9592e9b4ecafb1871d5600bf`. Git tree: `5941f1b3cf9c57eb57be4767d153b32531365011`.

The owner designated local verification as the release gate. Hosted CI was not used as a release prerequisite.

## Clean-directory proof

```sh
go run github.com/gorazana/core/cmd/gorazana@main new myapp
cd myapp
gorazana add defender
go vet ./...
go test -count=1 ./...
npm run lint
npm run test -- --maxWorkers=2 --minWorkers=1
```

All commands passed. `gorazana` was installed from the same exact core pseudo-version as the `@main` command.

- Go module is `myapp`; Goravel framework is exactly `v1.18.0`; no `replace` directives.
- Creation cloned Goravel `v1.18.0`, installed core, generated the key, migrated, installed npm dependencies, generated types/glyphs, and built the frontend.
- Bare GET and HEAD `/`: 200, no redirect. `/public/site.webmanifest` and all three icons: 200. Unknown route: 404.
- `add defender` automatically acquired Tenancy, registered Access before Tenancy, published frontend sources, generated types/glyphs, built, and migrated.
- Generated-app Go vet and uncached tests: pass, including logging configuration and browser-runner packages.
- N25 lint: zero findings.
- Vitest: 126 files passed; 915 tests passed, one conditional chart-token skip, zero failures.
- Core's five affected local suites passed uncached: installer, appinit, apppackages, CLI, testbench.
- Browser Chromium 158.0.8127.0 / Playwright 1.65.0: `/login` 200 and visible **Sign in**; a synthetic seeded account signed in, reached `/dashboard`, and matched `/api/me` 200. Zero browser errors and zero CSP violations.
- Production CSP remained `default-src 'self'; base-uri 'self'; object-src 'none'; frame-ancestors 'none'; form-action 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; font-src 'self'`.

## Source provenance and limits

Linux's private Go dependencies came from a task-local module mirror populated through authenticated GitHub reads/artifacts. Complete Git trees were verified before canonical Go module ZIP creation. This exercised exact consumer commands and module resolution without source replacements; it does not prove direct private Git authentication on Linux.

Core ZIP SHA-256: `0f23a82d72e1dc2df3d5fbda7518e0807ec2a5383aa821662ad9355e5d72f45b`.

Defender: `99d56a01271fbdac00198703d22aee017593aa8c`, tree `b7728d46d22d6c49d615efe21e19ee1edbab85b5`.
Tenancy: `533a1fe9b1d2fafe937f615c27979a6cc74427cf`, tree `848389f1c65bfb8e5dd50010df35719b389ef6e0`.

An earlier Windows attempt authenticated to private Git and reached key generation, then failed. The device disconnected before diagnosis. It is not claimed as a successful Windows runtime proof. Windows cross-build checks passed separately.

## Fixes included

| Item | Introducing core commit(s) |
|---|---|
| Bare-core home | `f8f4d348e3c644017c05990afc446fd5da15f612` |
| `new myapp` module naming | `4495d839a831d682bdc1316433934d816f1f9f65`; generated logging-test correction `43ef75145bcf198e9592e9b4ecafb1871d5600bf` |
| Quiet creation output | `0748b288964bece142f6e2cebb31813f4acc101a` |
| Web manifest and icons | `15ff55bbb4c521db4d9cd3735f1f5662e81ce969` |
| Real-app add/remove and private Git docs | `73f729366833aa1fa5cbbe4f23842007131e6f4d`; reactivation `16ed6e7c9c93039149bff2aa0d14fba7fe541882`; automatic Tenancy `d1c1f42884a3dbcbadeecd7b1ce9151a53d78974` |
| Module catalogue fallback | `b0c0963dd97b8b3791511552edb4d8db947d295a`; empty-catalogue guard `4706e2783704d2efff261346b8581789b98c9905` |
| A1 testbench port | `78d434afe6c878d73122db104d7e3cd987af9502` |
| React UI metadata and generators | `ec923dc1d035613e094dbc208b2bb1e5923c3b4d` |

Defender CI switched to the core CLI in `2e3058777d7523de82f5549e1c24bfc3f9577269`; Tenancy in `36ba8a1d85e97171f6706c3425193fb0a027f160`. Both current source snapshots retain that command.

The final logging regression first reproduced the stale app-local-key assumption, then proved the generated test resolves the selected core dependency and still rejects a nonexistent key. Independent review also verified a local checkout path containing brackets.

Native work is limited to brief step 1 and has a separate report. This proof does not claim native acceptance.
