package appui

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestBareUIHookKeepsOwnershipAndRollbackProtection(t *testing.T) {
	for _, scenario := range []string{"edited Core hook", "unrecorded hook", "late preparation failure"} {
		t.Run(scenario, func(t *testing.T) {
			root := installFixture(t, "npm")
			name := filepath.Join(root, "bootstrap/ui.go")
			original, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			failure := ""
			switch scenario {
			case "edited Core hook":
				writeFixture(t, root, "bootstrap/ui.go", string(original)+"\n// Keep this application edit.\n")
			case "unrecorded hook":
				raw, err := os.ReadFile(filepath.Join(root, "modules.lock.json"))
				if err != nil {
					t.Fatal(err)
				}
				lock, err := jsonObject(raw, "Core lock")
				if err != nil {
					t.Fatal(err)
				}
				delete(lock["publication"].(map[string]any)["files"].(map[string]any), "bootstrap/ui.go")
				raw, err = encodeJSON(lock)
				if err != nil {
					t.Fatal(err)
				}
				writeFixture(t, root, "modules.lock.json", string(raw))
			case "late preparation failure":
				failure = "npm run build"
			}
			before, err := sourceTree(root, nil)
			if err != nil {
				t.Fatal(err)
			}
			var calls []string
			_, err = Use(context.Background(), Options{Dir: root, Kit: "react", Run: fixtureRunner(t, "npm", &calls, failure), Output: io.Discard})
			if failure == "" {
				if err == nil || !strings.Contains(err.Error(), "bootstrap/ui.go is app-owned or has local edits") || len(calls) != 0 {
					t.Fatalf("unowned hook was not refused before tools: calls=%v, err=%v", calls, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), "controlled preparation failure") {
				t.Fatalf("late kit preparation did not exercise rollback: %v", err)
			}
			after, err := sourceTree(root, nil)
			if err != nil || !reflect.DeepEqual(before, after) {
				t.Fatalf("refused kit changed the application or its ownership: %v", err)
			}
			if _, err := os.Stat(filepath.Join(root, LockName)); !os.IsNotExist(err) {
				t.Fatalf("failed kit published ownership: %v", err)
			}
		})
	}
}
