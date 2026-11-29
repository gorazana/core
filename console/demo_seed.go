package console

import (
	"context"
	"fmt"
	"strings"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/facades"
	"github.com/gorazana/core/module"
)

type DemoSeed struct{}

func (*DemoSeed) Signature() string { return "demo:seed" }
func (*DemoSeed) Description() string {
	return "Seed synthetic demo records in one existing non-production organisation"
}
func (*DemoSeed) Extend() command.Extend {
	return command.Extend{Category: "starter", Flags: []command.Flag{
		&command.StringFlag{Name: "organisation", Usage: "Exact registered organisation domain"},
		&command.StringFlag{Name: "modules", Usage: "Comma-separated installed module keys (default: all installed demo seeders)"},
		&command.StringFlag{Name: "size", Usage: "small or medium (default: small)"},
	}}
}
func demoCount(size string) (int, error) {
	switch size {
	case "", "small":
		return 5, nil
	case "medium":
		return 25, nil
	default:
		return 0, fmt.Errorf("size must be small or medium")
	}
}
func (*DemoSeed) Handle(ctx console.Context) error {
	if strings.EqualFold(strings.TrimSpace(facades.Config().GetString("app.env")), "production") {
		return fmt.Errorf("demo:seed refuses APP_ENV=production")
	}
	count, err := demoCount(ctx.Option("size"))
	if err != nil {
		return err
	}
	host := strings.ToLower(strings.TrimSpace(ctx.Option("organisation")))
	if host == "" || strings.ContainsAny(host, "/:?# @") {
		return fmt.Errorf("provide an exact registered domain with --organisation")
	}
	tasks, err := module.Current().DemoTasks(ctx.Option("modules"))
	if err != nil {
		return err
	}
	ops, err := facades.Resolve[contracts.TenantOperations](contracts.TenantOperationsBinding)
	if err != nil {
		return err
	}
	directory, err := facades.Resolve[contracts.TenantDirectory](contracts.TenantDirectoryBinding)
	if err != nil {
		return err
	}
	ids, err := ops.Tenants(ctx)
	if err != nil {
		return err
	}
	tenant, err := demoTenant(ctx, directory, ids, host)
	if err != nil {
		return err
	}
	scoped, release, err := ops.EnterTenant(ctx, tenant)
	if err != nil {
		return err
	}
	defer release()
	if len(tasks) == 0 {
		ctx.Info("No selected installed module ships scoped demo data.")
		return nil
	}
	for _, task := range tasks {
		if err := task.Seeder.SeedDemo(scoped, count); err != nil {
			return fmt.Errorf("%s: %w", task.Signature, err)
		}
		ctx.Success("Seeded " + task.Owner + " demo records")
	}
	return nil
}
func demoTenant(ctx context.Context, directory contracts.TenantDirectory, ids []uint, host string) (uint, error) {
	var selected uint
	for start := 0; start < len(ids); start += 100 {
		end := min(start+100, len(ids))
		rows, err := directory.Tenants(ctx, ids[start:end])
		if err != nil {
			return 0, err
		}
		for id, row := range rows {
			for _, domain := range row.Domains {
				if strings.EqualFold(domain, host) {
					if row.Status != "active" || selected != 0 && selected != id {
						return 0, fmt.Errorf("organisation unavailable or ambiguous")
					}
					selected = id
				}
			}
		}
	}
	if selected == 0 {
		return 0, fmt.Errorf("organisation domain not found")
	}
	return selected, nil
}
