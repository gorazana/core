# Identity contracts and headless native work

The release gate is local verification. Goravel remains exactly v1.18.0.

## 1. Independent identity and tenancy packages

- Keep the existing Go identity interfaces; move their public binding names to
  `security.*`. Add a batched landlord account directory on the landlord binding
  so Tenancy does not read an identity provider's tables.
- Portable manifests name neutral contracts, while the installed runtime graph
  still records the actual provider for ordering, removal and enablement checks.
  Reject missing or competing providers. Do not implicitly install Tenancy when
  the user adds Defender.
- Defender supplies the neutral contracts and remains usable in a landlord-only
  app. Tenancy removes Defender names, table joins and foreign keys, including a
  migration for existing installations.
- A test-only fakeauth provider uses independent storage and exercises Tenancy
  through the same public contracts. Verify Defender-only, Defender with Tenancy,
  and fakeauth with Tenancy on clean applications.
- Run Go vet/tests, generated frontend checks and the browser sign-in proof.
  Publish reviewed changes to each main branch, then tag core v0.4.0 and Defender
  and Tenancy v0.2.0 at the verified commits.

## 2. Native without a display

After the identity release, implement the hooks in docs/native-brief.md: handler
boot without an HTTP runner, lifecycle and in-process jobs, target data paths,
target registration and explicit mode selection. Implement the native package
and package installation integration with Wails pinned to v3.0.0. Test the local
handler, client and remote database configuration headlessly. Design sync and
prove one opt-in entity through offline creation, server acceptance, a second
device and a conflict, with tenant and permission checks at the server.

Real Wails windows, platform WebView behavior and brief step 5 remain desktop
verification tasks. Headless gates must not be reported as window proofs.

## Concurrent release adjustment

During this work, UI Phase 1 advanced core main to `aa5c7fd8a546c403e655b6eba0f49dcb034a15d9`
and published v0.3.0 there. That immutable tag is preserved. These identity
changes target the next free minor, v0.4.0; Defender and Tenancy remain v0.2.0.
