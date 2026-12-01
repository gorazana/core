# ADR-06: Four realm-free security ports; open mode without identity

## Context
The five `security.*` bindings are proven replaceable at the binding level (fakeauth, bench stand-in), but they encode landlord and tenant realms and passwords (`ProvisionOwner` returns a temporary password), core hard-codes `access.dashboard.view`, `/login`, the `access` kernel key, and writes to defender's tables as a fallback. Record-level checks are not possible. Gaps: G-070 … G-073, G-077, G-080.

## Options
1. Keep the five bindings; remove only the hard-coded names.
2. Reshape into realm-free ports: `security.identity`, `security.permissions`, `security.catalogue` (optional), `security.accounts` (optional).
3. Use Goravel Auth guards directly as the identity contract.

## Decision
Option 2.
- The realm is the organisation in scope; there is no landlord/tenant pair of ports.
- No secret crosses a port. Invitation is "create an account for this email"; the provider decides how the person proves identity.
- `Permissions.Allows` takes an optional `subject.Ref` for record-level rules.
- Sign-in, sign-out and account pages are found by route key (`auth.login` …), which exists today.
- Core never touches identity tables; without a catalogue provider the declared permissions stay in memory.
- **Open mode:** when no installed module requires `security.permissions`, core runs with a system actor and allows everything, and says so at boot. This is what lets a one-package app run with core alone.
- Each port ships a fake and a contract test suite.

## Consequences
- Option 3 is rejected: Goravel Auth assumes its own user model and guards; an identity package may still use it internally.
- defender implements the four ports and takes back SSO, sign-in options, member and auto accounts, API permission catalogue.
- Old binding names stay as aliases until v1.0.0.
- Open mode is a risk if misread as "secure by default". Mitigations: loud boot warning, refusal when `APP_ENV=production` unless `core.security.open=true` is set explicitly, and an architecture test that forbids packages from relying on it. Owner decision D-6.
