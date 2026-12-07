package http

import (
	"context"
	"net/url"

	kernelscope "github.com/gorazana/core/kernel/scope"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/facades"
)

// CalendarSetupURL points to the default calendar when available, or to
// the calendar catalogue to create/select one. Only authorized callers may
// receive a setup destination. The Reference service retains tenant scoping.
func CalendarSetupURL(ctx context.Context, allowed bool) string {
	if !allowed {
		return ""
	}
	if kernelscope.From(ctx).Tenant == 0 {
		return ""
	}
	calendars, err := facades.Resolve[contracts.BusinessCalendars](contracts.BusinessCalendarsBinding)
	if err != nil || calendars == nil {
		return ""
	}
	if id, err := calendars.ForUnit(ctx, ""); err == nil && id != "" {
		return "/reference/calendars/" + url.PathEscape(id) + "/periods"
	}
	return "/reference/calendars"
}
