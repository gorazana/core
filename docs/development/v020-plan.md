# Core v0.2.0 and native follow-up

The accepted baseline is a4247e69. Goravel remains exactly v1.18.0; the Go baseline is 1.26.11. Implement and commit the user's steps in order.

1. Serve a useful bare-core home page while preserving public content and installed sign-in routing. Verify GET/HEAD and composed-app behavior.
2. Set new applications' Go module to their directory basename before installing core. Verify both frontend modes and relocated paths.
3. Make new-app success output concise, retaining diagnostics on failure and suppressing generated secrets.
4. Publish and serve a valid site.webmanifest without overwriting an application's own file.
5. Add real-app add/remove commands. Resolve Go packages and runtime dependencies, register descriptors in dependency order, publish writable resources, regenerate types/glyphs, build and migrate. Refuse destructive publication/removal, preserve retained data, and roll back source changes before the migration boundary. Document private Git authentication.
6. Supply core/module translation catalogues when Localisation is absent. Keep a registered translator authoritative and preserve locale/owner filtering.
7. Port the behavioral fixes from shell Testbench 7b64488: parsed Go resolution checks, workspace isolation, refreshed generation, pre-test production build, bounded Vitest workers, and missing-host-asset repair. Retain native symlink support. Switch defender/tenancy CI to the core command and verify authenticated CI.
8. Add supported UI-kit and special-page metadata to manifests and generators, validate compatibility before installation, and retain typed page props.
9. Run focused regressions plus the complete release gates and real app/package/testbench proofs. Push core main, tag v0.2.0, and verify the published version.
10. Only after the release, execute docs/native-brief.md in its stated order, starting with the exact Wails v3.0.0 in-process Linux spike. Report and stop that follow-up if a mandatory spike fails.

Each step receives a pass/fail record, test evidence and a commit SHA. Existing unrelated working files and other repositories' product code remain untouched; defender/tenancy changes are limited to the requested CI migration.
