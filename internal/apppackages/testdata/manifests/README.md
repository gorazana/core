# Published manifest fixtures

These schema-2 descriptors are copied without normalization from the exact
published source below. Tests verify their SHA-256 before passing the bytes to
the live package reader.

| Fixture | Published source | SHA-256 |
| --- | --- | --- |
| `defender.json` | [Defender `86f2035`](https://github.com/gorazana/defender/blob/86f203553e410683b29fb0360f33df886ff226fa/module.json) | `9c20fd65858abf3db7dc049cd634aea7fa4a195582322922940c2f0932bf3263` |
| `security-provider-r29.json` | [Defender `5dec932`](https://github.com/gorazana/defender/blob/5dec932780757b9b69afd22cd7c174d7c42bfc00/module.json) (PR #2, ADR-22 R29.2 preflight) | `b59470f399eee0945e65afdad8af970ff4e88b82598b2485b24d2c19fd834af0` |
| `tenancy.json` | [Tenancy `b788bc6`](https://github.com/gorazana/tenancy/blob/b788bc6fbc9f8c97cd29af4037c2007c32a80488/module.json) | `6ebc695d6c04c6dc541824b8a33d673ff0f895399f320923d7819bef0f886799` |
| `native.json` | [Native `71b52ef`](https://github.com/gorazana/native/blob/71b52ef50715527b60a8a3f786e3292bdca3f460/module.json) | `4a6622ebde0f360c45060a5e25b88d1aa1de71efc3a16503bceb0439f4664170` |

`fakeauth.json` is the existing historical schema-1 fixture. The live reader
rejects it; historical conversion belongs to `internal/upgradepkg`.
