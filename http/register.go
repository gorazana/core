package http

import (
	"context"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/facades"
)

// RegisterFields resolves only IDs already authorized by the owning register.
// An absent port or denied Directory permission omits the entire projection.
func RegisterFields(ctx context.Context, viewer uint, ids []string) ([]string, map[string]map[string]string) {
	port, err := facades.Resolve[contracts.PeopleDirectory](contracts.PeopleDirectoryBinding)
	if err != nil || port == nil {
		return nil, nil
	}
	register, ok := port.(contracts.DirectoryRegister)
	if !ok {
		return nil, nil
	}
	cols, rows, err := register.RegisterFields(ctx, viewer, ids)
	if err != nil {
		return nil, nil
	}
	return cols, rows
}
