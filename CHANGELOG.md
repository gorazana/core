# Changelog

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
