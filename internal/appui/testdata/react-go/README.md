# Pinned React kit Go fixture

The five described-module source files below are copied without changes from
the published UI Step-5 checkpoint
`15a08f8cbd4a24dce795f45ae18b31e5da51ca85`. The embedded `module.json` declares
schema 2 and Core `^0.8.0`. The provider registers its route, page, permission
declaration and translations through the owning application's registry. The
host test reads those registered pages through `ui.Pages.ByOwner`; its existing
DTO, route, schema and named-variant assertions are retained.

Following ADR-22 R24, the permission uses
`Available: security.InstallationOnly`. The historical fixture declared this
permission only in the installation catalogue; `Everywhere` would broaden its
availability. The upstream regression requires the exact `InstallationOnly`
value. The copied permission name, label, Gate and ordinary grant flow are
unchanged.

The kit contracts and both `go.mod` files remain byte-identical to the earlier
UI installation candidate `b216d7202cede706406aff8d38e17519a9f546e6`. Their Core
`v0.7.0` requirement is a retained dependency pin awaiting C3's composed
Step-5 update; it does not make these new fixture sources compatible with
released Core `v0.7.0`.

A4's R24 follow-up changes the copied permission to its ruled availability.
C3's consumer follow-up uses the
application-bound module and UI registries, finalized named routes and selected
`ui.RouteKeys` contributions; it no longer reads `module.UIInputs`. The copied
installer inputs and immutable UI selection use checkpoint
`acefdff6838c9c26c676699be73ae50d5121ff8e` (see the parent fixture README).
At that checkpoint `kit/contract/catalog.go` (`BuildID` `0.3.0`) and
`fixture/module.go` (core defines the Gate ability of each declared permission)
are byte-identical copies of `contract/catalog.go` and
`fixtures/described-module/module.go`.
The application bootstrap, coherent Core dependency pins and the exact
published-Core compile leg still need the composed target. The existing
`current` and `v0.7.0` host test cases remain visible and failing pending that
integration; this fixture does not claim the new APIs work on v0.7.0. Full
generated-host verification is therefore pending. At the original A4 slice's base
`734efc0ad702ec888ada9b145aad24c3017b4205`, the bounded `current` case fails while
compiling the copied fixture: the base has the old `module.New` and
`authz.RegisterPermissions` signatures and lacks `module.For` and `uihttp.Of`.

The initial copied fixture at Core
`09a875d45593da6a8ce924ee69656057e11574ce` built with Go `1.26.11` against the published Core source
checkpoint `f707e3a1c2d8c59fc9f8a5a530fb0e86d3a7b38a` using an external modfile.
An isolated check of the changed host-test registration setup also passed
through `ui.Compile` and page lookup against that source. These are historical,
pre-R24 checks: that published Core source still exposes the replaced permission
field and cannot verify the `Available` conversion. Fresh Go execution requires
B4's published R24 contract; complete host acceptance requires C3's composed
bootstrap and dependency target. The historical checks do not
establish generated-host, public Git installation, browser or cohort
acceptance. The
[upstream Step-5 regressions](https://github.com/gorazana/ui-react/blob/15a08f8cbd4a24dce795f45ae18b31e5da51ca85/fixtures/described-module/module_test.go)
exercise the real manifest, app-bound registration, Gate, UI and data consumers.

After the composed host test is restored, set `GORAZANA_UI_HOST_EXPORT` to an
absolute, nonexistent directory when running
`TestGeneratedHostContractsCompileAndDecodeRealApplication`. The export keeps
the original generated imports, the real described-module contracts, and the
working Core frontend sources. It deliberately does not substitute renderer
interfaces or a fake npm package: install the actual built and packed kit at the
composed checkpoint, then use the application Vite plugin and strict TypeScript
configuration to check the consumer.

Step-5 scope: https://github.com/gorazana/ui-react/blob/15a08f8cbd4a24dce795f45ae18b31e5da51ca85/docs/phase4/A4-STEP5.md

## Retained kit contracts and dependency files

Source: `b216d7202cede706406aff8d38e17519a9f546e6`.

| Local path | Upstream path | Git blob |
| --- | --- | --- |
| `kit/go.mod` | `go.mod` | `ad3f088ba3995299da8888019f220f845303429c` |
| `kit/contract/catalog.go` | `contract/catalog.go` | `ff5c3b4f4f614e60abd340fe24bd65fb6ba9aeac` |
| `kit/contract/fields.go` | `contract/fields.go` | `e15f51edd7ff0dcf262fdb7cbb5a2ab5fc310051` |
| `fixture/go.mod` | `fixtures/described-module/go.mod` | `7ec2e14d66e386ff491cf414c03cb0a3e46cd9a9` |

## Step-5 described-module source

Source: `15a08f8cbd4a24dce795f45ae18b31e5da51ca85`.

| Local path | Upstream path | Git blob |
| --- | --- | --- |
| `fixture/descriptions.go` | `fixtures/described-module/descriptions.go` | `10f4e9c408916601e94d06a13e3b65ed4b775a19` |
| `fixture/records.go` | `fixtures/described-module/records.go` | `51af70cf7a8b78a31e076a82818656e5b9427c99` |
| `fixture/module.go` | `fixtures/described-module/module.go` | `6d289956f757da7e45cc32cbac51d85e00cb71b4` |
| `fixture/module.json` | `fixtures/described-module/module.json` | `11ac2f0a12b3f1017690ed8d0346cdd07eb357e5` |
| `fixture/resources/lang/en.json` | `fixtures/described-module/resources/lang/en.json` | `0506961aecc52ffc716ad46bf7ce1c6fd0680410` |

## Content-only Help frontend handoff

UI [#3](https://github.com/gorazana/ui-react/pull/3), source `fd82cf536779a32277a5325751ddc566ff4e9c28`, replaces checklist/guide/progress clients with a content-only article reader. `resources/js/components/Help` and Core's Help/Home/Status pages now consume `HelpItemView`, `WorkspaceHelpProps`, and the authorized `HelpArticleView{key,title,html,toc}` contract from `http/help.go`. The copied Help implementation keeps abort-on-navigation/scope-change, server-driven authorization for contextual links, and the existing restricted HTML renderer. The complete UI source and standalone checks remain distinguished from the pending C5 composed-target TypeScript and generated-application acceptance. This frontend change does not alter the Go fixture snapshots above.
