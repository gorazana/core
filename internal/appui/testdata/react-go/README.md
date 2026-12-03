# Pinned React kit Go fixture

These files are copied without source changes from gorazana/ui-react commit
`b216d7202cede706406aff8d38e17519a9f546e6` (the A4 installation candidate).

The host tests use local Go module replacements for these two modules and the
working Core tree. They compile the real kit types and described module DTOs;
they do not claim remote Git installation or browser acceptance.

The copied modules require Core `v0.7.0`, matching the installer's `^0.7.0`
compatibility floor. Generated contracts compile against both the working
Core tree and the exact released `v0.7.0`, with no Core replacement in the
released case. Both support named variants; the default and named page cases
still cover schema 1 and 2. Core `v0.3.0` is no longer a supported compile
target: these upstream module requirements would promote it to `v0.7.0`.
The installer tests instead prove that `v0.3.0`, `v0.6.3` and `v0.8.0` fail
before commands or application changes. Historical `v0.3.0` compilation
evidence remains in Git history.

The fixture's schema-1 metadata declares `Core: "^0.7.0"` separately from
`Starter: ">=0.3.0"`. Core compatibility follows the selected Go module version;
starter compatibility follows `module.StarterVersion`, which is `1.0.0` in
released Core `v0.7.0`. The
[upstream preflight regression](https://github.com/gorazana/ui-react/blob/b216d7202cede706406aff8d38e17519a9f546e6/fixtures/described-module/module_test.go)
checks the actual catalogue preflight and agreement between the descriptor and
its published `module.json`.

To retain a frontend consumer fixture, set `GORAZANA_UI_HOST_EXPORT` to an
absolute, nonexistent directory when running
`TestGeneratedHostContractsCompileAndDecodeRealApplication`. The export keeps
the original generated imports, the real described-module contracts, and the
working Core frontend sources. It deliberately does not substitute renderer
interfaces or a fake npm package: install the actual built and packed kit at the
revision below, then use the application Vite plugin and strict TypeScript
configuration to check the consumer.

Upstream handoff: https://github.com/gorazana/ui-react/blob/b216d7202cede706406aff8d38e17519a9f546e6/docs/phase4/C1-HANDOFF.md

| Local path | Upstream path | Git blob |
| --- | --- | --- |
| `kit/go.mod` | `go.mod` | `ad3f088ba3995299da8888019f220f845303429c` |
| `kit/contract/catalog.go` | `contract/catalog.go` | `ff5c3b4f4f614e60abd340fe24bd65fb6ba9aeac` |
| `kit/contract/fields.go` | `contract/fields.go` | `e15f51edd7ff0dcf262fdb7cbb5a2ab5fc310051` |
| `fixture/go.mod` | `fixtures/described-module/go.mod` | `7ec2e14d66e386ff491cf414c03cb0a3e46cd9a9` |
| `fixture/descriptions.go` | `fixtures/described-module/descriptions.go` | `6baff365963da99ebc1c87023c76025a183facd9` |
| `fixture/records.go` | `fixtures/described-module/records.go` | `bd83a8cc00bb4b5b538f187eab71a862d20ba4bb` |
| `fixture/module.go` | `fixtures/described-module/module.go` | `6b91acdff373723bacbefa73491a23fa955346a5` |
| `fixture/resources/lang/en.json` | `fixtures/described-module/resources/lang/en.json` | `6e912df3e0d8c61b2583a2183e09e6af9a81bfe2` |
