# Core descriptor fixture

`core.module.json` is an exact copy of `providers/module.json` from core PR #75,
commit `68d6f8647d92ee31e7cc7acc008ecda651eb8869`:

https://github.com/gorazana/core/blob/68d6f8647d92ee31e7cc7acc008ecda651eb8869/providers/module.json

The R13 naming concern is stacked on the registry and range concerns, before the
composition concern is merged. This fixture tests the real descriptor's acceptance
by `Decode`, `Validate` and JSON Schema without reconstructing its metadata. The
provider composition test also checks the live descriptor against `CoreVersion`
when the R14 concern is composed.
