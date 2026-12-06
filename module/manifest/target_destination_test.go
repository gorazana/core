package manifest_test

import (
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func TestTargetDestinationBoundaries(t *testing.T) {
	for _, name := range []string{"cmd/native/main.go", "config/native.go", "internal/native/host.go", "build/native/icon.png", "docs/native.md", "NATIVE.md", "wails.json", "Taskfile.native.yml", "Taskfile.yml"} {
		t.Run("allowed/"+name, func(t *testing.T) {
			if err := manifest.CheckTargetDestination(name); err != nil {
				t.Fatalf("additive destination rejected: %v", err)
			}
			assertTargetDestinationValidation(t, name)
		})
	}
	for _, name := range []string{"", ".", "../outside", "/tmp/outside", "cmd/../main.go", `cmd\native.go`, "cmd/native:main.go", "cmd/native\x00.go", "cmd/native\n.go", "cmd/.native/main.go", "cmd/.env", "cmd", "cmd/", "cmd//main.go", ".env", "go.mod", "go.sum", "bootstrap/app.go", ".github/workflows/publish.yml", "core/resources/page.tsx", "Taskfile.native.yaml", "wails.JSON"} {
		t.Run("rejected/"+name, func(t *testing.T) {
			if err := manifest.CheckTargetDestination(name); err == nil {
				t.Fatalf("unsafe destination accepted: %q", name)
			}
			assertTargetDestinationValidation(t, name)
		})
	}
}

func assertTargetDestinationValidation(t *testing.T, name string) {
	t.Helper()
	m := decode(t, targetDocument(t, "target", targetWithFiles(`[{"source":"main.go.stub","destination":"cmd/native/main.go"}]`)))
	m.Target.Files[0].Destination = name
	checkErr, manifestErr := manifest.CheckTargetDestination(name), manifest.Validate(m)
	if (checkErr != nil) != (manifestErr != nil) {
		t.Fatalf("destination %q: CheckTargetDestination = %v, Validate = %v", name, checkErr, manifestErr)
	}
}
