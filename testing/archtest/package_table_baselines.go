package archtest

import (
	"path"
	"strings"
)

// R29.2 records a historical table at its manifest declaration, independently
// of the source files that create it. Unlike ordinary fixed architecture debt,
// an absent or repeated table record is stale and cannot authorize a new name.
func stalePackageTableBaselines(current, baseline []finding) []finding {
	isTable := func(item finding) bool {
		// A Go receiver can also be called storage. Its source findings retain
		// normal baseline behavior; only manifest records authorize tables.
		return item.Rule == "P-3" && path.Base(strings.ReplaceAll(item.Path, `\`, "/")) == "module.json" && strings.HasPrefix(item.Symbol, "storage.")
	}
	counts := map[string]int{}
	for _, item := range current {
		if isTable(item) {
			counts[identity(item)]++
		}
	}
	var stale []finding
	for _, item := range baseline {
		if !isTable(item) {
			continue
		}
		key := identity(item)
		if counts[key] > 0 {
			counts[key]--
			continue
		}
		item.Detail = "stale table baseline: " + item.Detail
		item.Line, item.Warning = 0, false
		stale = append(stale, item)
	}
	return stale
}
