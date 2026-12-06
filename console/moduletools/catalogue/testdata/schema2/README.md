# Published schema-2 descriptor authority

`core.json` is the exact `providers/module.json` at Core source
`d6a2aa9cc46fbff53d30b6656c36666d5083bb18` (PR #75):
https://github.com/gorazana/core/blob/d6a2aa9cc46fbff53d30b6656c36666d5083bb18/providers/module.json

The tests decode this descriptor with `module/manifest.Decode`. Package release
`0.8.0` is distinct from its declared capability interface versions `1.0`.
This fixture is source metadata, not a fabricated runtime provider or proof that
any provider was selected, configured or registered.
