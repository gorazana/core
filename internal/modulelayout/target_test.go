package modulelayout

import "testing"

func TestTargetDestinationBoundaries(t *testing.T) {
	for _, name := range []string{"cmd/native/main.go", "config/native.go", "internal/native/host.go", "build/native/icon.png", "docs/native.md", "NATIVE.md", "wails.json", "Taskfile.native.yml", "Taskfile.yml"} {
		t.Run("allowed/"+name, func(t *testing.T) {
			if err := ValidateTargetDestination(name); err != nil {
				t.Fatalf("additive destination rejected: %v", err)
			}
		})
	}
	for _, name := range []string{"", ".", "../outside", "/tmp/outside", "cmd/../main.go", `cmd\native.go`, "cmd/native:main.go", "cmd/native\x00.go", "cmd/native\n.go", "cmd/.native/main.go", "cmd/.env", "cmd", "cmd/", "cmd//main.go", ".env", "go.mod", "go.sum", "bootstrap/app.go", ".github/workflows/publish.yml", "core/resources/page.tsx", "Taskfile.native.yaml", "wails.JSON"} {
		t.Run("rejected/"+name, func(t *testing.T) {
			if err := ValidateTargetDestination(name); err == nil {
				t.Fatalf("unsafe destination accepted: %q", name)
			}
		})
	}
}

func TestTargetPathsOverlapByComponentsAndCase(t *testing.T) {
	for _, test := range []struct {
		first, second string
		want          bool
	}{
		{"cmd/native/main.go", "cmd/native/main.go", true},
		{"cmd/native/main.go", "CMD/Native/Main.go", true},
		{"cmd/native", "cmd/native/main.go", true},
		{"cmd/native", "cmd/NATIVE/main.go", true},
		{"cmd/native", "cmd/nativeapp/main.go", false},
		{"cmd/native/a.go", "cmd/native/b.go", false},
		{"cmd/native/main.go", "internal/native/main.go", false},
	} {
		t.Run(test.first+"/"+test.second, func(t *testing.T) {
			if got := TargetPathsOverlap(test.first, test.second); got != test.want {
				t.Fatalf("overlap = %t, want %t", got, test.want)
			}
			if got := TargetPathsOverlap(test.second, test.first); got != test.want {
				t.Fatalf("reverse overlap = %t, want %t", got, test.want)
			}
		})
	}
}
