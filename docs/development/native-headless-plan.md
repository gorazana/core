# Native headless implementation

The owner authorized native brief steps 2–4 after the neutral identity release. Core v0.4.0 is published at d04a766143e2611f1666ac6b865210a16336c2e1; Defender and Tenancy v0.2.0 are published at 4899dc31ac6923ce66bc9120f9332c56f45686f1 and ed22977787fe5b212006c96f5a1abf48039fd3be.

## Boundaries

- Keep Goravel v1.18.0 and Wails v3.0.0 exactly.
- Preserve ordinary web startup. Add a configured second entry point, not different module implementations for each mode.
- The Core HTTP helper exposes the same decorated application handler as the web runner. Embedded startup disables only the HTTP listener and preserves background runners.
- Target options apply before provider construction. Native initialization runs before host config package initializers through a native-tagged config import of an app-owned initialization package.
- Native modes are local, client, remote-db, and synced. Client never boots the backend. Local/synced use OS application-data SQLite; remote-db uses PostgreSQL; all use appropriate settings/cache paths.
- Native origin mapping must validate an exact origin and the pinned default tenant without weakening sessions, CSRF, permissions, or CSP.
- Module target templates are declarative. Package addition owns generated app files, refuses unmanaged collisions, rolls back failed verification, and removes only unchanged owned files.
- Sync remains a documented design and a deliberately small headless proof: durable tenant outbox, stable IDs/revisions, explicit module/entity opt-in, server permission checks, two devices and one conflict. File content uses a separate future transfer protocol.

## Work and ownership

1. Add tested Core handler, target configuration, lifecycle and optional in-process job hooks.
2. Add target manifest/publication support to real-app package management and the testbench.
3. Implement the Native descriptor, preparation and handler adapter, tagged Wails entry templates, build files/icons, README and Linux CI.
4. Implement Core outbox primitives and the Native sync design/proof.
5. Verify a generated application headlessly: real `/login` through an in-process recorder, no TCP listener; background worker lifecycle; mode/path/origin failure cases; native add/remove ownership; Linux compilation and sync proof.
6. Publish a small tested Core hooks PR and Native main. Repository creation/access must be verified; do not invent a successful push.

## Deferred by the owner

No Wails window, WebView session/origin demonstration, interactive form/upload, remote-client window, PostgreSQL window, screenshots, interactive development startup, packaged GUI timing, or mobile execution is claimed. Brief step 1 window checks and step 5 await the owner's online desktop. Local gates are the release gate; do not wait for hosted CI.
