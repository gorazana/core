package modulelayout

import "testing"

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
