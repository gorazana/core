# Settings declaration source

These files preserve the exact Core source immediately before the remaining
step-5 declaration helpers are removed, at commit
`9fcff66b8132f3c38b571607d58063010ff16e46`.
They are design text, not compiled packages or forwarding APIs.

The setting declaration point is `contracts/settings.Definitions`. Each declaring
module owns its values and validation; the settings provider owns storage and
editing. Automatic-account policy belongs to the identity provider. The retained
Core reader and member-account ports are replaced only in their scheduled later
steps. A complete source file here preserves context; it does not mean every
declaration in that file is removed in step 5.

Removed now: `contracts.SettingDefinition`, `SettingOption`, the ten `Setting…`
type constants, `AutoAccountSettings` and `LabelSetting`. Their original tests are
preserved with them. The surviving `blocks/labels.Normalise`, account-key and
role-name helpers, settings reader ports and their behavior remain in Core.

Use the [manual settings migration](../../guide/upgrade-v0.8.0.md#setting-declarations).
Choose the owner's supported contract and preserve its permission and effective
value behavior. Do not import these files or treat the staging folder as an API.

| Original path | Preserved source | Git blob | SHA-256 |
| --- | --- | --- | --- |
| `contracts/settings.go` | [contracts/settings.go.txt](contracts/settings.go.txt) | `78332012e64d5577fdc75f5d28bf1d786e8a7f8a` | `af3d760e7cea2a8aa096e644e84adaa4827851e95a88f826ea001239a70f5a98` |
| `contracts/access.go` | [contracts/access.go.txt](contracts/access.go.txt) | `b7f843c4c3d139eb7c11449fecd85c94f0b1219e` | `243a0ef05af7b49a7431a6a03ced6e8ff9fe6912289928a018af8432226c593b` |
| `contracts/localisation.go` | [contracts/localisation.go.txt](contracts/localisation.go.txt) | `78a64d2769744e2229fe9c1731cfddf65cdc466e` | `34933d25222db70a7ddde70ff838f83518dbbd151809599e27da8719a4791478` |
| `contracts/labels_test.go` | [contracts/labels_test.go.txt](contracts/labels_test.go.txt) | `9a668026a8864756b48624b7dc5b373326b105d0` | `372132f71c887a6d3b70c0254da618678e248e00edf481df333b988531381cb9` |
| `contracts/member_accounts_test.go` | [contracts/member_accounts_test.go.txt](contracts/member_accounts_test.go.txt) | `d23cbff544f7f53fb6e06858b4065cb8c869e974` | `b548f4af7963d66dbe59b96fad9b51beb0e778e627b0c9c108f40883d3d0a4bd` |
