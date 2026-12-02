package archtest

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSurfaceWithoutHistoricalSnapshotsChecksActualTypes(t *testing.T) {
	current, previous := releaseBaseFixture(t)
	t.Setenv("GORAZANA_ARCHTEST_BASE", previous)
	if err := current.checkSurface(); err != nil {
		t.Fatal(err)
	}
	assertSurfaceFinding(t, current, "G-2")
}

func TestManualAndTagReleaseBasesCatchRemovalWithRefreshedSnapshots(t *testing.T) {
	script, err := filepath.Abs(filepath.Join("..", "..", ".github", "scripts", "architecture-base.py"))
	if err != nil {
		t.Fatal(err)
	}
	python, err := exec.LookPath("python")
	if err != nil {
		python, err = exec.LookPath("python3")
		if err != nil {
			t.Fatal("architecture release-base regression needs Python: ", err)
		}
	}
	for _, event := range []struct{ name, ref string }{{"workflow_dispatch", "refs/heads/main"}, {"push", "refs/tags/v0.7.0"}} {
		t.Run(event.name, func(t *testing.T) {
			current, previous := releaseBaseFixture(t)
			gitFixture(t, current.root, "add", ".")
			gitFixture(t, current.root, "-c", "user.name=Architecture Test", "-c", "user.email=archtest@example.test", "commit", "-qm", "removed API with refreshed snapshots")
			candidate := gitFixture(t, current.root, "rev-parse", "HEAD")
			gitFixture(t, current.root, "tag", "v0.7.0")
			gitFixture(t, current.root, "-c", "user.name=Architecture Test", "-c", "user.email=archtest@example.test", "tag", "-a", "v0.8.0", "-m", "same candidate alias")
			eventPath := filepath.Join(t.TempDir(), "event.json")
			payload, err := json.Marshal(map[string]string{"before": candidate})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(eventPath, payload, 0600); err != nil {
				t.Fatal(err)
			}
			envPath := filepath.Join(t.TempDir(), "github-env")
			cmd := exec.Command(python, script)
			cmd.Dir = current.root
			cmd.Env = append(os.Environ(), "GITHUB_EVENT_NAME="+event.name, "GITHUB_REF="+event.ref,
				"GITHUB_SHA="+candidate, "GITHUB_EVENT_PATH="+eventPath, "GITHUB_ENV="+envPath)
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("release base selection: %v: %s", err, output)
			}
			raw, err := os.ReadFile(envPath)
			if err != nil {
				t.Fatal(err)
			}
			selected := strings.TrimPrefix(strings.TrimSpace(string(raw)), "GORAZANA_ARCHTEST_BASE=")
			if selected != previous {
				t.Fatalf("comparison base = %q; want prior release %s", selected, previous)
			}
			t.Setenv("GORAZANA_ARCHTEST_BASE", selected)
			if err := current.checkSurface(); err != nil {
				t.Fatal(err)
			}
			assertSurfaceFinding(t, current, "G-2")
		})
	}
}

func releaseBaseFixture(t *testing.T) (*audit, string) {
	t.Helper()
	old := parseFixture(t, map[string]string{
		"go.mod":  "module github.com/gorazana/core\n\ngo 1.26.11\n",
		"core.go": "package core\nconst Kept = 1\n",
	}, true)
	gitFixture(t, old.root, "init", "-q")
	gitFixture(t, old.root, "add", ".")
	gitFixture(t, old.root, "-c", "user.name=Architecture Test", "-c", "user.email=archtest@example.test", "commit", "-qm", "release before architecture snapshots existed")
	previous := gitFixture(t, old.root, "rev-parse", "HEAD")
	gitFixture(t, old.root, "tag", "v0.6.2")
	current := parseFixture(t, map[string]string{"core.go": "package core\nfunc Added() {}\n"}, true)
	current.root = old.root
	if err := os.WriteFile(filepath.Join(current.root, "core.go"), current.files[0].text, 0644); err != nil {
		t.Fatal(err)
	}
	writeSurfaceFixture(t, current, "migration", "")
	return current, previous
}
