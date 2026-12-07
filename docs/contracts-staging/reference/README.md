# reference staging

The intended owner is the Gorazana `reference` package. These files preserve the original core sources for the move (ADR-24 R86: no reference in any repository; deleted from core in v0.9.0).

The following files are preserved byte for byte from the core v0.9.0 candidate (draft #179). They are design source, not compiled packages or forwarding APIs.

| Original core path | Staged source |
| --- | --- |
| `contracts/reference.go` | [contracts/reference.go.txt](contracts/reference.go.txt) |
| `http/calendar_setup.go` | [http/calendar_setup.go.txt](http/calendar_setup.go.txt) |

`CalendarSetupURL` was the only reader of `contracts.BusinessCalendars`, and nothing called it.
