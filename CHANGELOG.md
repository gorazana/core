# Changelog

## v0.8.0 (unreleased)

Step 5 moves unused business contracts and support code to their documented owners'
staging folders. The [staging migration guide](docs/guide/upgrade-v0.8.0.md) covers
all nine removed import paths and 86 removed root contracts identifiers. The
[release rule table](internal/upgradepkg/rules/v0.8.0.json) records each exact API
change and its manual migration destination. These removals ship with the full
coordinated step 5 release.

### Breaking

- `./module.OptionalProvider: removed`. Use Integration and Integrates; every listed capability must be an optional manifest requirement. See [provider integrations](docs/guide/upgrade-v0.8.0.md#integrations).
- `./module.EnabledProviders: removed`. Manually migrate to Registry.Providers and registry finalization. See [provider integrations](docs/guide/upgrade-v0.8.0.md#integrations).
- `./module.ValidateProviders: removed`. Manually migrate to Registry.Providers and registry finalization. See [provider integrations](docs/guide/upgrade-v0.8.0.md#integrations).
- `./module.ValidateRuntimeRequirements: removed`. Manually migrate to Registry.Providers and registry finalization. See [provider integrations](docs/guide/upgrade-v0.8.0.md#integrations).

- Package manifests use schema 2. `gorazana upgrade-package --to v0.8.0` converts historical schema 1 only after resolving interface versions from the ADR-20 R6 authorities; unknown schemas and unresolved versions stop before that stage writes files. See [manifest migration](docs/guide/upgrade-v0.8.0.md#manifest) and [capability authority](docs/guide/upgrade-v0.8.0.md#capabilities).
- `./module/manifest.Capability.Version: changed from string to APIVersion`. Use `manifest.APIVersion{Major: 1, Minor: 0}` for typed literals; the JSON major.minor string stays unchanged. See the [capability-version migration](docs/guide/upgrade-v0.8.0.md#capability-api-version).
- `./contracts.ActionAdapterRegistry: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.ActionAdapterRegistryBinding: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.AssignAbility: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.AssignAccount: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.AssignOrganisation: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.AssignPosition: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.AssignSite: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.AssignTeam: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.AssignUnit: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.CalendarAgendaItem: removed`. See the [calendar migration](docs/guide/upgrade-v0.8.0.md#calendar).
- `./contracts.CalendarAgendaPage: removed`. See the [calendar migration](docs/guide/upgrade-v0.8.0.md#calendar).
- `./contracts.CalendarAgendaQuery: removed`. See the [calendar migration](docs/guide/upgrade-v0.8.0.md#calendar).
- `./contracts.CalendarAgendaSource: removed`. See the [calendar migration](docs/guide/upgrade-v0.8.0.md#calendar).
- `./contracts.CalendarAgendaSources: removed`. See the [calendar migration](docs/guide/upgrade-v0.8.0.md#calendar).
- `./contracts.CalendarAgendaSourcesBinding: removed`. See the [calendar migration](docs/guide/upgrade-v0.8.0.md#calendar).
- `./contracts.CalendarOverlay: removed`. See the [calendar migration](docs/guide/upgrade-v0.8.0.md#calendar).
- `./contracts.CalendarOverlayEvent: removed`. See the [calendar migration](docs/guide/upgrade-v0.8.0.md#calendar).
- `./contracts.CalendarOverlays: removed`. See the [calendar migration](docs/guide/upgrade-v0.8.0.md#calendar).
- `./contracts.CalendarOverlaysBinding: removed`. See the [calendar migration](docs/guide/upgrade-v0.8.0.md#calendar).
- `./contracts.ContentBlockField: removed`. See the [cms migration](docs/guide/upgrade-v0.8.0.md#cms).
- `./contracts.ContentBlockItem: removed`. See the [cms migration](docs/guide/upgrade-v0.8.0.md#cms).
- `./contracts.ContentBlockType: removed`. See the [cms migration](docs/guide/upgrade-v0.8.0.md#cms).
- `./contracts.ContentBlocks: removed`. See the [cms migration](docs/guide/upgrade-v0.8.0.md#cms).
- `./contracts.ContentBlocksBinding: removed`. See the [cms migration](docs/guide/upgrade-v0.8.0.md#cms).
- `./contracts.ContentLink: removed`. See the [cms migration](docs/guide/upgrade-v0.8.0.md#cms).
- `./contracts.ContentLinkQuery: removed`. See the [cms migration](docs/guide/upgrade-v0.8.0.md#cms).
- `./contracts.ContentLinks: removed`. See the [cms migration](docs/guide/upgrade-v0.8.0.md#cms).
- `./contracts.ContentLinksBinding: removed`. See the [cms migration](docs/guide/upgrade-v0.8.0.md#cms).
- `./contracts.DiscussionSubject: removed`. See the [comments migration](docs/guide/upgrade-v0.8.0.md#comments).
- `./contracts.Discussions: removed`. See the [comments migration](docs/guide/upgrade-v0.8.0.md#comments).
- `./contracts.DiscussionsBinding: removed`. See the [comments migration](docs/guide/upgrade-v0.8.0.md#comments).
- `./contracts.ErrDiscussionSubject: removed`. See the [comments migration](docs/guide/upgrade-v0.8.0.md#comments).
- `./contracts.ErrReportAccessDenied: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ErrWorkflowConflict: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.ErrWorkflowDenied: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.ErrWorkflowUnknown: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.PublicLink: removed`. See the [cms migration](docs/guide/upgrade-v0.8.0.md#cms).
- `./contracts.PublicSite: removed`. See the [cms migration](docs/guide/upgrade-v0.8.0.md#cms).
- `./contracts.PublicSites: removed`. See the [cms migration](docs/guide/upgrade-v0.8.0.md#cms).
- `./contracts.PublicSitesBinding: removed`. See the [cms migration](docs/guide/upgrade-v0.8.0.md#cms).
- `./contracts.ReportAtLeast: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportAtMost: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportContains: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportDate: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportEquals: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportField: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportFilter: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportNumber: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportQuery: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportRegistry: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportRegistryBinding: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportRow: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportSource: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportSourceInfo: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportText: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.WorkflowAction: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowActionAdapter: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowActionRun: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowActor: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowApproval: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowApproved: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowAssignee: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowCancel: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowCancelled: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowCompleted: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowCondition: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowDecision: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowDefinition: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowDone: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowEnd: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowFinished: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowFinishedEvent: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowInstanceInfo: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowNotify: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowParameter: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowRegistry: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowRegistryBinding: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowRejected: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowStart: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowStep: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowSummary: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowSummaryField: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowTask: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowTransition: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.Workflows: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowsBinding: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `package github.com/gorazana/core/blocks/payaccount: removed`. See the [people migration](docs/guide/upgrade-v0.8.0.md#people).
- `package github.com/gorazana/core/contracts/finance/financetest: removed`. See the [finance migration](docs/guide/upgrade-v0.8.0.md#finance).
- `package github.com/gorazana/core/contracts/finance: removed`. See the [finance migration](docs/guide/upgrade-v0.8.0.md#finance).
- `package github.com/gorazana/core/contracts/services/servicestest: removed`. See the [services migration](docs/guide/upgrade-v0.8.0.md#services).
- `package github.com/gorazana/core/contracts/services: removed`. See the [services migration](docs/guide/upgrade-v0.8.0.md#services).
- `package github.com/gorazana/core/contracts/teaching/teachingtest: removed`. See the [teaching migration](docs/guide/upgrade-v0.8.0.md#teaching).
- `package github.com/gorazana/core/contracts/teaching: removed`. See the [teaching migration](docs/guide/upgrade-v0.8.0.md#teaching).
- `package github.com/gorazana/core/fieldstore: removed`. See the [customfields migration](docs/guide/upgrade-v0.8.0.md#customfields).
- `package github.com/gorazana/core/support/xlsx: removed`. See the [data-xlsx migration](docs/guide/upgrade-v0.8.0.md#data-xlsx).

## v0.7.0 (unreleased)

Step 4 replaces the former context carriers, log keys and error sentinels with
the kernel scope and typed error APIs. The [package upgrade guide](docs/guide/upgrade-v0.7.0.md)
explains the automatic correlation rewrite and the changes that need review.
The [release rule table](internal/upgradepkg/rules/v0.7.0.json) records each removal.

### Breaking

- `./contracts.ErrUnavailable: removed`. Use errors classified as `errs.Unavailable`; review creation, wrapping and matching separately.
- `./contracts.LocaleFrom: removed`. Read `scope.From(ctx).Locale` and preserve any required nonempty-locale check.
- `./contracts.TenantScope: removed`. Use `scope.TenantID` for tenant isolation and keep store selection in the provider that owns it.
- `./contracts.TenantScopeFrom: removed`. Read `scope.From(ctx).Tenant` and check store availability separately; the former boolean required both.
- `./contracts.WithLocale: removed`. Copy the existing scope, update only `Locale`, and attach it with `scope.With` while preserving the parent and evaluation order.
- `./contracts.WithTenantScope: removed`. Update tenant scope and store selection separately, retaining other scope values and the store provider's cache resets.
- `./http.CorrelationID: removed`. Use `scope.From(ctx).Correlation`; the CLI rewrites an unambiguous direct call whose result is used.
- `./http.LogCorrelation: removed`. Read correlation from request scope or the safe context returned by `http.LogContext`, according to the logging boundary.
- `./http.LogField: removed`. Adapt logging integrations to explicit scope fields instead of the former context-key type.
- `./http.LogTenant: removed`. Read the scoped tenant as `scope.TenantID`, choosing the request context or safe log context explicitly.
- `./uihttp.ErrBadRequest: removed`. Use errors classified as `errs.Invalid` and review the intentional HTTP 422 response.
- `./uihttp.ErrForbidden: removed`. Use errors classified as `errs.Forbidden` with an owned code and safe message; update matching separately.
- `./uihttp.ErrUnavailable: removed`. Use errors classified as `errs.Unavailable`, preserving causes and choosing explicit kind or code matching.
