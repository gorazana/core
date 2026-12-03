package console

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
)

// DemoSeed runs selected demonstration contributions in one trusted tenant scope.
type DemoSeed struct {
	App foundation.Application
}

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
func (c *DemoSeed) Handle(ctx console.Context) (err error) {
	var activeOwner, activeName string
	defer func() {
		if failure := recover(); failure != nil {
			cause, ok := failure.(error)
			if !ok {
				cause = errors.New("demo command callback panicked")
			}
			err = cause
		}
		if err == nil {
			return
		}
		if activeName != "" {
			failure := errs.Wrap(err, errs.KindOf(err), "core.demo.seed_failed")
			failure.Params = map[string]string{"owner": activeOwner, "name": activeName}
			err = failure
		} else if _, typed := err.(*errs.Error); !typed {
			err = errs.Wrap(err, errs.KindOf(err), "core.demo.failed")
		}
	}()
	registry, err := module.Of(c.App)
	if err != nil {
		return err
	}
	observations, err := registry.Observe()
	if err != nil {
		return errs.Wrap(err, errs.Unavailable, "core.modules.unavailable")
	}
	cfg, err := demoBinding[config.Config](c.App, binding.Config)
	if err != nil {
		return err
	}
	if strings.EqualFold(strings.TrimSpace(cfg.GetString("app.env")), "production") {
		return errs.New(errs.Forbidden, "core.demo.production", "core.demo.production")
	}
	count, err := demoCount(ctx.Option("size"))
	if err != nil {
		return errs.Wrap(err, errs.Invalid, "core.demo.invalid_size")
	}
	host := strings.ToLower(strings.TrimSpace(ctx.Option("organisation")))
	if host == "" || strings.ContainsAny(host, "/:?# @") {
		return errs.New(errs.Invalid, "core.demo.invalid_domain", "core.demo.invalid_domain")
	}
	tasks, err := demoContributions(registry, observations, ctx.Option("modules"))
	if err != nil {
		return err
	}
	ops, err := demoBinding[contracts.TenantOperations](c.App, contracts.TenantOperationsBinding)
	if err != nil {
		return err
	}
	directory, err := demoBinding[contracts.TenantDirectory](c.App, contracts.TenantDirectoryBinding)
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
		activeOwner, activeName = task.owner, task.seeder.Name
		if err := task.seeder.Seed(scoped, count); err != nil {
			return err
		}
		activeOwner, activeName = "", ""
		ctx.Success("Seeded " + task.owner + " demo records")
	}
	return nil
}

type demoContribution struct {
	owner  string
	seeder database.DemoSeeder
}

func demoContributions(registry *module.Registry, observations []module.Observation, selection string) ([]demoContribution, error) {
	selected := map[string]bool{}
	if strings.TrimSpace(selection) != "" {
		for _, key := range strings.Split(selection, ",") {
			key = strings.TrimSpace(key)
			if _, ok := registry.Module(key); !ok || key == "" {
				failure := errs.New(errs.Invalid, "core.demo.unknown_module", "core.demo.unknown_module")
				failure.Params = map[string]string{"module": key}
				return nil, failure
			}
			selected[key] = true
		}
	}
	var tasks []demoContribution
	for _, observation := range observations {
		if len(selected) != 0 && !selected[observation.Module] {
			continue
		}
		for _, seed := range database.DemoSeeders.ByOwner(registry, observation.Module) {
			tasks = append(tasks, demoContribution{owner: observation.Module, seeder: seed})
		}
	}
	return tasks, nil
}

func demoBinding[T any](app foundation.Application, key string) (service T, err error) {
	var zero T
	defer func() {
		if value := recover(); value != nil {
			cause, ok := value.(error)
			if !ok {
				cause = errors.New("demo command service lookup panicked")
			}
			service, err = zero, errs.Wrap(cause, errs.Unavailable, "core.service.unavailable")
		}
	}()
	value, err := app.Make(key)
	if err != nil {
		return zero, errs.Wrap(err, errs.Unavailable, "core.service.unavailable")
	}
	service, ok := value.(T)
	if ok {
		raw := reflect.ValueOf(service)
		switch raw.Kind() {
		case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
			ok = !raw.IsNil()
		}
	}
	if !ok {
		problem := errs.New(errs.Unavailable, "core.service.unavailable", "core.service.unavailable")
		problem.Params = map[string]string{"binding": key}
		return zero, problem
	}
	return service, nil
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
