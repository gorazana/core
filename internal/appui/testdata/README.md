# React installer contract fixture

Source: gorazana/ui-react at `d4cd580804eb8ba35229fead91023d3774d76e63`.

The base manifest, validation and Vite modules, client manifest, package metadata,
and templates are copied from that exact published candidate. `dist/install.json`
is materialized from its base and shipped client manifest using the same published
schema-1 rule: add the client contract digest to the installer and each plugin.
This fixture tests the real manifest and binding validation contract; it is not a
prepared production renderer package or evidence of a remote Git installation.

Contract: https://github.com/gorazana/ui-react/blob/d4cd580804eb8ba35229fead91023d3774d76e63/docs/phase4/C1-HANDOFF.md

# Application ownership fixture

`react/application-lock.json` models the complete application lock shape for
the pinned candidate. Its 92 file hashes are deterministic placeholders
(`sha256("fixture content for " + path + "\n")`) for transaction tests, and
its Go pseudo-version is a test value. It is not an installation proof or a
lock to copy into an application. Tests replace the hashes for files whose
before/after bytes they exercise.
