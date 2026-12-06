package archtest

import (
	"strings"
	"testing"
)

func TestSemanticAPIDiffOnlyAllowsCorePatchVersionMetadata(t *testing.T) {
	for _, tc := range []struct {
		name, directory, before, after, want string
		core                                 bool
	}{
		{"patch", "module", `const CoreVersion = "0.8.0"`, `const CoreVersion = "0.8.1"`, "", true},
		{"later patch", "module", `const CoreVersion = "0.8.1"`, `const CoreVersion = "0.8.2"`, "", true},
		{"other constant", "module", `const CoreVersion = "0.8.0"; const Route = "core.home"`, `const CoreVersion = "0.8.1"; const Route = "other.home"`, "Route: value changed", true},
		{"other API", "module", `const CoreVersion = "0.8.0"; func Read(string) {}`, `const CoreVersion = "0.8.1"; func Read(int) {}`, "Read: changed", true},
		{"other package", "other", `const CoreVersion = "0.8.0"`, `const CoreVersion = "0.8.1"`, "CoreVersion: value changed", true},
		{"other module", "module", `const CoreVersion = "0.8.0"`, `const CoreVersion = "0.8.1"`, "CoreVersion: value changed", false},
		{"type change", "module", `const CoreVersion = "0.8.0"`, `const CoreVersion string = "0.8.1"`, "CoreVersion: changed", true},
		{"variable", "module", `const CoreVersion = "0.8.0"`, `var CoreVersion = "0.8.1"`, "CoreVersion: changed", true},
		{"removed", "module", `const CoreVersion = "0.8.0"`, `func Other() {}`, "CoreVersion: removed", true},
		{"downgrade", "module", `const CoreVersion = "0.8.1"`, `const CoreVersion = "0.8.0"`, "CoreVersion: value changed", true},
		{"minor change", "module", `const CoreVersion = "0.8.0"`, `const CoreVersion = "0.9.0"`, "CoreVersion: value changed", true},
		{"noncanonical", "module", `const CoreVersion = "0.8.0"`, `const CoreVersion = "0.8.01"`, "CoreVersion: value changed", true},
		{"prerelease", "module", `const CoreVersion = "0.8.0"`, `const CoreVersion = "0.8.1-rc.1"`, "CoreVersion: value changed", true},
		{"build metadata", "module", `const CoreVersion = "0.8.0"`, `const CoreVersion = "0.8.1+build"`, "CoreVersion: value changed", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			filename := tc.directory + "/version.go"
			before := parseFixture(t, map[string]string{filename: "package " + tc.directory + "\n" + tc.before}, tc.core)
			after := parseFixture(t, map[string]string{filename: "package " + tc.directory + "\n" + tc.after}, tc.core)
			changes := incompatibleAPI(before.packages, after.packages, before.modulePath, after.modulePath)
			if tc.want == "" {
				if len(changes) != 0 {
					t.Fatalf("patch metadata is not an API break: %v", changes)
				}
			} else if len(changes) != 1 || !strings.Contains(changes[0], tc.want) {
				t.Fatalf("patch metadata hid an independent API change: got %v, want %q", changes, tc.want)
			}
		})
	}
}

func TestPatchReleaseKeepsPublishedAPIGuard(t *testing.T) {
	for _, ref := range []string{"refs/heads/patch", "refs/tags/v0.8.1"} {
		for _, changedAPI := range []bool{false, true} {
			name := ref + "/metadata"
			if changedAPI {
				name = ref + "/breaking"
			}
			t.Run(name, func(t *testing.T) {
				const source = "package module\nconst CoreVersion = \"0.8.0\"\nfunc Read(string) {}\n"
				before := parseFixture(t, map[string]string{
					"go.mod":            "module github.com/gorazana/core\n\ngo 1.26.11\n",
					"module/version.go": source,
				}, true)
				writeSurfaceFixture(t, before, "migration", "")
				policy := map[string]any{"phase": "migration", "release": "v0.8.0", "upgrade_rules": "internal/upgradepkg/rules/v0.8.0.json"}
				policyReviewWrite(t, before.root, "testing/archtest/api/policy.json", policy)
				gitFixture(t, before.root, "init", "-q")
				base := policyReviewCommit(t, before.root, "publish minor release")
				gitFixture(t, before.root, "tag", "v0.8.0")
				t.Setenv("GORAZANA_ARCHTEST_BASE", base)
				t.Setenv("GITHUB_REF", ref)
				patched := strings.Replace(source, "0.8.0", "0.8.1", 1)
				if changedAPI {
					patched = strings.Replace(patched, "Read(string)", "Read(int)", 1)
				}
				after := parseFixture(t, map[string]string{"module/version.go": patched}, true)
				after.root = before.root
				policyReviewWrite(t, after.root, "module/version.go", patched)
				writeSurfaceFixture(t, after, "migration", "")
				policyReviewWrite(t, after.root, "testing/archtest/api/policy.json", policy)
				policyReviewCommit(t, after.root, "patch candidate with refreshed snapshots")
				if strings.HasPrefix(ref, "refs/tags/") {
					gitFixture(t, after.root, "tag", "v0.8.1")
				}
				if changedAPI {
					if err := after.checkSurface(); err != nil {
						t.Fatal(err)
					}
					assertSurfaceFinding(t, after, "G-2")
				} else {
					assertNoSurfaceFindings(t, after)
				}
			})
		}
	}
}
