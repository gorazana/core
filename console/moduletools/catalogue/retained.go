package catalogue

import (
	"bytes"
	"fmt"
	"go/format"
	"maps"
	"slices"
	"strconv"
)

// RetiredSourcePath is the generated composition file that supplies the lock's
// retained and purged storage to Core through providers.Inputs.
const RetiredSourcePath = "bootstrap/retired.go"

// RenderRetired returns the exact gofmt-formatted bootstrap/retired.go for a
// lock. The file is deterministic, so tooling and tests compare bytes. It can
// also be written by hand: it holds nothing the lock does not record.
func RenderRetired(lock Lock) ([]byte, error) {
	if err := lock.Validate(); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.WriteString("// Code generated from the \"retired\" and \"purged\" entries of modules.lock.json. DO NOT EDIT.\n\n")
	b.WriteString("package bootstrap\n\n")
	b.WriteString("import \"github.com/gorazana/core/database\"\n\n")
	b.WriteString("// Retained describes data kept from removed modules and older installed versions.\n")
	b.WriteString("// Core contributes these records; construction opens no connection or table.\n")
	if len(lock.Retired)+len(lock.Purged) == 0 {
		b.WriteString("func Retained() []database.Retained { return nil }\n")
	} else {
		b.WriteString("func Retained() []database.Retained {\nreturn []database.Retained{\n")
		keys := map[string]bool{}
		for key := range lock.Retired {
			keys[key] = true
		}
		for key := range lock.Purged {
			keys[key] = true
		}
		write := func(key string, installation, scoped, migrations []string, purged bool) {
			fmt.Fprintf(&b, "{\nModule: %s,\n", strconv.Quote(key))
			fmt.Fprintf(&b, "Installation: %s,\nScoped: %s,\n", retainedNamesLiteral(installation), retainedNamesLiteral(scoped))
			fmt.Fprintf(&b, "ScopedMigrations: %s,\n", retainedNamesLiteral(migrations))
			if purged {
				b.WriteString("Purged: true,\n")
			}
			b.WriteString("},\n")
		}
		for _, key := range slices.Sorted(maps.Keys(keys)) {
			if item, ok := lock.Retired[key]; ok {
				write(key, item.Tables.Installation, item.Tables.Tenant, item.Migrations.Tenant, false)
			}
			if item, ok := lock.Purged[key]; ok {
				write(key, nil, item.Tables, nil, true)
			}
		}
		b.WriteString("}\n}\n")
	}
	return format.Source(b.Bytes())
}

func retainedNamesLiteral(names []string) string {
	if len(names) == 0 {
		return "nil"
	}
	var out bytes.Buffer
	out.WriteString("[]string{")
	for i, name := range names {
		if i > 0 {
			out.WriteString(", ")
		}
		out.WriteString(strconv.Quote(name))
	}
	out.WriteString("}")
	return out.String()
}
