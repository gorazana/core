# Pinned React kit Go fixture

These files are copied without source changes from gorazana/ui-react commit
`d4cd580804eb8ba35229fead91023d3774d76e63` (the A2 installation candidate).

The host tests use local Go module replacements for these two modules and the
working Core tree. They compile the real kit types and described module DTOs;
they do not claim authenticated private-Git installation or browser acceptance.

To retain a frontend consumer fixture, set `GORAZANA_UI_HOST_EXPORT` to an
absolute, nonexistent directory when running
`TestGeneratedHostContractsCompileAndDecodeRealApplication`. The export keeps
the original generated imports, the real described-module contracts, and the
working Core frontend sources. It deliberately does not substitute renderer
interfaces or a fake npm package: install the actual built and packed kit at the
revision below, then use the application Vite plugin and strict TypeScript
configuration to check the consumer.

Upstream handoff: https://github.com/gorazana/ui-react/blob/d4cd580804eb8ba35229fead91023d3774d76e63/docs/phase4/C1-HANDOFF.md

| Local path | Upstream path | Git blob |
| --- | --- | --- |
| `kit/go.mod` | `go.mod` | `080bbb4e24818fd0e197a610482eba16a457a5d2` |
| `kit/contract/catalog.go` | `contract/catalog.go` | `ff5c3b4f4f614e60abd340fe24bd65fb6ba9aeac` |
| `kit/contract/fields.go` | `contract/fields.go` | `e15f51edd7ff0dcf262fdb7cbb5a2ab5fc310051` |
| `fixture/go.mod` | `fixtures/described-module/go.mod` | `935a1904b627891ac97e435547919c32ab824774` |
| `fixture/descriptions.go` | `fixtures/described-module/descriptions.go` | `6baff365963da99ebc1c87023c76025a183facd9` |
| `fixture/records.go` | `fixtures/described-module/records.go` | `bd83a8cc00bb4b5b538f187eab71a862d20ba4bb` |
| `fixture/module.go` | `fixtures/described-module/module.go` | `28a06fcf680b3c750b04600c5f45be4b5d3d241a` |
| `fixture/resources/lang/en.json` | `fixtures/described-module/resources/lang/en.json` | `6e912df3e0d8c61b2583a2183e09e6af9a81bfe2` |
