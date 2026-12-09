package featuretest_test

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/http/featuretest"
)

const seedChild = "FEATURETEST_SEED_CHILD"

func TestSeedBrowserRunsSeedsInOrderAndStopsAtTheFirstFatal(t *testing.T) {
	if os.Getenv(seedChild) == "1" {
		seed := func(key string, fail bool) featuretest.BrowserPackage {
			return featuretest.BrowserPackage{Key: key, Seed: func(t *testing.T, _ foundation.Application) {
				fmt.Println("seeded " + key)
				if fail {
					t.Fatal("seed failed")
				}
			}}
		}
		featuretest.SeedBrowser(t, nil, []featuretest.BrowserPackage{seed("tenancy", false), {Key: "plain"}, seed("broken", true), seed("identity", false)})
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestSeedBrowserRunsSeedsInOrderAndStopsAtTheFirstFatal$", "-test.v")
	cmd.Env = append(os.Environ(), seedChild+"=1")
	out, err := cmd.CombinedOutput()
	output := string(out)
	if err == nil {
		t.Fatalf("a failing seed passed:\n%s", output)
	}
	first, second := strings.Index(output, "seeded tenancy"), strings.Index(output, "seeded broken")
	if first < 0 || second < first || strings.Contains(output, "seeded identity") {
		t.Fatalf("seeds ran out of order or past the failure:\n%s", output)
	}
	var count int
	featuretest.SeedBrowser(t, nil, []featuretest.BrowserPackage{{Key: "a", Seed: func(*testing.T, foundation.Application) { count++ }}, {Key: "b", Seed: func(*testing.T, foundation.Application) { count++ }}})
	if count != 2 {
		t.Fatalf("seeds run = %d, want 2", count)
	}
}
