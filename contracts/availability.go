// availability.go: infrastructure availability, owned by core (PERF-F2).
//
// Contract        Binding key  Implemented by                                Used by
// ErrUnavailable  (value)      core/database.Classify, adapters wrapping it  core/http, core/authz, Access, Tenancy middleware
package contracts

import "errors"

// ErrUnavailable marks an error meaning the store could not answer: a
// database outage, a connection that could not be obtained in time, or a
// refused or broken connection. errors.Is(err, ErrUnavailable) is never a
// denial or a sign-out: core/http answers 503 with Retry-After and keeps the
// session. Ports that resolve identity or permissions (CurrentIdentity,
// PermissionChecker) return it, joined with the cause, instead of "not
// found" or "not allowed".
//
// context.Canceled means the caller went away; it is neither a denial nor
// an error worth logging.
var ErrUnavailable = errors.New("the service is temporarily unavailable")
