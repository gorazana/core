package moduleops

import (
	"context"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAddUIRefusalPrecedesPlanAndApply(t *testing.T) {
	for _, scenario := range []string{"missing named page", "unsupported", "untracked page"} {
		for _, apply := range []bool{false, true} {
			t.Run(scenario+map[bool]string{false: "/plan", true: "/apply"}[apply], func(t *testing.T) {
				source := newProduct(t, "example.test/source", fixtureModules...)
				root := newProduct(t, productPath, fixtureModules[0])
				// Journal pulls ledger as a dependency; its UI must be checked too.
				manifest := manifestFor(fixtureModules[1])
				manifest.UI = map[string][]string{"react": {"Designer"}}
				want := "Designer"
				if scenario == "unsupported" {
					manifest.UI, want = map[string][]string{"vue": {}}, "react"
				}
				raw, err := json.Marshal(manifest)
				if err != nil {
					t.Fatal(err)
				}
				writeFile(t, source, "modules/records/ledger/module.json", raw)
				writeFile(t, source, "modules/records/ledger/ui/react/Other.tsx", []byte("export default null\n"))
				if scenario == "untracked page" {
					for _, args := range [][]string{{"init", "-q", source}, {"-C", source, "add", "."}} {
						if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
							t.Fatalf("git fixture: %v: %s", err, out)
						}
					}
					writeFile(t, source, "modules/records/ledger/ui/react/Designer.tsx", []byte("export default null\n"))
				}
				before := snapshotTree(t, root)
				tools := &fakeTools{}
				_, err = Add(context.Background(), AddDeps{Root: root, Tools: tools}, AddOptions{From: filepath.Join(source, "modules/records/journal"), Apply: apply})
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("UI refusal = %v, want %q", err, want)
				}
				sameTree(t, before, snapshotTree(t, root))
				if len(tools.calls) != 0 {
					t.Fatalf("UI refusal ran tools: %v", tools.calls)
				}
			})
		}
	}
}
