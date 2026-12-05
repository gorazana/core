package moduleops

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
)

func TestModuleUpdateMissingCaptureAndVerificationAreTransactional(t *testing.T) {
	for _, failAt := range []int{0, 1, 2} {
		t.Run([]string{"success", "old child failure", "new child failure"}[failAt], func(t *testing.T) {
			source, bare, product := upgradeFixture(t)
			setVersion(t, source, "catalogue/records/ledger", "1.1.0")
			release(t, source, bare, "v1.1.0")
			lock := readLock(t, product)
			entry := lock.Modules["ledger"]
			entry.Observed = nil
			lock.Modules["ledger"] = entry
			writeLock(t, product, lock)
			before := snapshotTree(t, product)
			var versions []string
			tools := &fakeTools{observe: func(_ context.Context, root string) (map[string]catalogue.Registrations, error) {
				versions = append(versions, readLock(t, root).Modules["ledger"].Version)
				if failAt == len(versions) {
					return nil, errors.New("capture failed")
				}
				name := "foreign.old"
				if len(versions) == 2 {
					name = "foreign.new"
				}
				return map[string]catalogue.Registrations{"ledger": {ObservedModule: catalogue.ObservedModule{Names: []string{name}, Migrations: catalogue.ScopedNames{Installation: []string{}, Tenant: []string{}}}, Seeders: []string{"LedgerDatabaseSeeder"}}}, nil
			}}
			report, err := Update(t.Context(), UpdateDeps{Root: product, Tools: tools}, UpdateOptions{Keys: []string{"ledger"}, To: "v1.1.0", Apply: true, Today: "2026-12-01"})
			if failAt != 0 {
				if err == nil || report.Applied || len(versions) != failAt {
					t.Fatalf("failed capture committed: %+v %v %v", report, err, versions)
				}
				sameWithoutCache(t, before, snapshotTree(t, product))
				return
			}
			if err != nil || !slices.Equal(versions, []string{"1.0.0", "1.1.0"}) {
				t.Fatalf("captures used wrong sources: %v %v", versions, err)
			}
			got := readLock(t, product)
			if !slices.Equal(got.Modules["ledger"].Observed.Names, []string{"foreign.new"}) || !slices.Equal(got.Retired["ledger"].Names, []string{"foreign.old"}) || !slices.Equal(report.Next, []string{"go run . artisan migrate", "go run . artisan modules:apply", "go run . artisan tenant:migrate --all"}) {
				t.Fatalf("captured/remaining facts wrong: %+v %+v", got, report)
			}
		})
	}
}

func TestModuleRemoveUsesLockedFactsAndStopsBeforePurgeOnMissingCapture(t *testing.T) {
	for _, captured := range []bool{false, true} {
		root := newProduct(t, productPath, fixtureModules...)
		lock := readLock(t, root)
		if captured {
			entry := lock.Modules["journal"]
			entry.Observed = &catalogue.ObservedModule{Names: []string{"previous.actual"}, Migrations: catalogue.ScopedNames{Installation: []string{}, Tenant: []string{}}}
			lock.Modules["journal"] = entry
			writeLock(t, root, lock)
		}
		tools := &fakeTools{observe: func(context.Context, string) (map[string]catalogue.Registrations, error) {
			return nil, errors.New("capture unavailable")
		}}
		options := RemoveOptions{Key: "journal", Data: KeepData, Apply: true, Today: "2026-12-01"}
		if !captured {
			options.Data, options.Confirm = DeleteData, "purge journal"
		}
		_, err := Remove(t.Context(), removeDeps(root, tools), options)
		if captured {
			if err != nil || !slices.Equal(readLock(t, root).Retired["journal"].Names, []string{"previous.actual"}) {
				t.Fatalf("locked facts not retained: %v", err)
			}
			continue
		}
		if err == nil || len(tools.calls) != 0 {
			t.Fatalf("destructive phase preceded observation: %v %v", tools.calls, err)
		}
		if _, err := os.Stat(filepath.Join(root, "modules/records/journal/module.json")); err != nil {
			t.Fatal(err)
		}
	}
}
