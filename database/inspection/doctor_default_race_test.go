package inspection

import (
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/goravel/framework/facades"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/module"
)

// Extend the connection-lock race coverage with the actual default inspector.
// The profile writer uses the same lock as a runtime connection registration.
func TestConnectionProfileWritesAreSerialisedWithInspection(t *testing.T) {
	singleStoreTestEnvironment(t)
	file := filepath.Join(t.TempDir(), "inspection.sqlite")
	singleStoreTestDatabase(t, file)
	singleStoreTestSQLiteConfiguration(t, file)
	cfg := facades.Config()
	inspector := Default()
	request := module.TableRequest{Installation: []string{"sample_items"}}
	var wg sync.WaitGroup
	start := make(chan struct{})
	wg.Go(func() {
		<-start
		for i := range 128 {
			unlock := database.LockConnections()
			cfg.Add(fmt.Sprintf("database.connections.runtime_%03d", i), map[string]any{"database": "unselected.sqlite"})
			unlock()
		}
	})
	wg.Go(func() {
		<-start
		for range 32 {
			got, err := inspector.InspectTables(t.Context(), request)
			if err != nil || len(got) != 1 || got[0].Err != nil || got[0].Connection != "sqlite" || !slices.Equal(got[0].Present, request.Installation) {
				t.Errorf("concurrent inspection = %#v, %v", got, err)
				return
			}
		}
	})
	close(start)
	wg.Wait()
	if got := len(database.ConnectionNames(cfg)); got != 129 {
		t.Fatalf("profile writes = %d, want 129", got)
	}
}
