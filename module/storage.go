package module

import (
	"strings"

	"github.com/gorazana/core/kernel/errs"
)

// reservedTables are store metadata core owns outside every storage list: no
// manifest, core's included, may list them (ADR-23 R61.2). The name equals
// database.ScopedMigrationsTable (asserted where both are imported).
var reservedTables = map[string]bool{"core_scoped_migrations": true}

// Ownership follows the declared physical name, independently of its spelling
// or storage scope. Package architecture checks own the table prefix rule. A
// reserved table is refused with core.manifest.reserved_table.
func (p *providerPlan) checkTableOwnership() {
	claims := map[string]map[string]bool{}
	for _, owner := range capabilityKeys(p.state.manifests) {
		storage := p.state.manifests[owner].Storage
		for _, tables := range [][]string{storage.Installation, storage.Scoped} {
			for _, table := range tables {
				if reservedTables[table] {
					p.issues = append(p.issues, capabilityIssue(owner, -1, table,
						errs.New(errs.Invalid, "core.manifest.reserved_table", "core.manifest.reserved_table"),
						map[string]string{"table": table, "module": owner}, nil))
					continue
				}
				if claims[table] == nil {
					claims[table] = map[string]bool{}
				}
				claims[table][owner] = true
			}
		}
	}
	for _, table := range capabilityKeys(claims) {
		owners := capabilityKeys(claims[table])
		if len(owners) > 1 {
			p.issues = append(p.issues, capabilityIssue(owners[0], -1, table,
				errs.New(errs.Invalid, "core.storage.duplicate_table", "core.storage.duplicate_table"),
				map[string]string{"table": table, "modules": strings.Join(owners, ",")}, nil))
		}
	}
}
