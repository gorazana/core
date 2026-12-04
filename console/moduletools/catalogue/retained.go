package catalogue

import (
	"bytes"
	"fmt"
	"go/format"
	"maps"
	"slices"
	"strconv"

	"github.com/gorazana/core/database"
)

// RetiredSourcePath is the generated composition file that supplies the lock's
// retained and purged storage to Core through providers.Inputs.
const RetiredSourcePath = "bootstrap/retired.go"

// Retained converts the lock's retained and purged storage to runtime inputs in
// module-key order. Table and migration order is preserved, and returned slices
// are independent of the lock. Names remain in the lock for purge tooling.
func Retained(lock Lock) []database.Retained {
	names := func(in []string) []string {
		if len(in) == 0 {
			return nil
		}
		return slices.Clone(in)
	}
	keys := map[string]bool{}
	for key := range lock.Retired {
		keys[key] = true
	}
	for key := range lock.Purged {
		keys[key] = true
	}
	var out []database.Retained
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		if item, ok := lock.Retired[key]; ok {
			out = append(out, database.Retained{
				Module: key, Installation: names(item.Tables.Installation), Scoped: names(item.Tables.Tenant),
				ScopedMigrations: names(item.Migrations.Tenant),
			})
		}
		if item, ok := lock.Purged[key]; ok {
			out = append(out, database.Retained{Module: key, Scoped: names(item.Tables), Purged: true})
		}
	}
	return out
}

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
	retained := Retained(lock)
	if len(retained) == 0 {
		b.WriteString("func Retained() []database.Retained { return nil }\n")
	} else {
		b.WriteString("func Retained() []database.Retained {\nreturn []database.Retained{\n")
		for _, item := range retained {
			fmt.Fprintf(&b, "{\nModule: %s,\n", strconv.Quote(item.Module))
			fmt.Fprintf(&b, "Installation: %s,\nScoped: %s,\n", retainedNamesLiteral(item.Installation), retainedNamesLiteral(item.Scoped))
			fmt.Fprintf(&b, "ScopedMigrations: %s,\n", retainedNamesLiteral(item.ScopedMigrations))
			if item.Purged {
				b.WriteString("Purged: true,\n")
			}
			b.WriteString("},\n")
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
