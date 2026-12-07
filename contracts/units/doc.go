// Package units defines the optional directory of units inside a tenant:
// organisations, departments, teams or any other node a provider defines
// (ADR-18, ADR-20 R10, ADR-23 R46). Core never names a kind. Without a bound
// Directory the tenant is the only unit: scope.Unit stays "" and
// database.UnitFilter filters through security.Permissions.Where alone.
//
// Layer: L1
package units
