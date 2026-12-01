package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// This illustrative advertisement exercises the published schema-1 contract;
// it does not advertise production support before Native verifies a platform.
const nativePackagingContractFixture = `{
  "schema": 1, "wails": "v3.0.0", "go": "1.26.11", "goravel": "v1.18.0",
  "taskfile": "Taskfile.native.yml", "request_env": "GORAZANA_NATIVE_BUILD_REQUEST",
  "artifacts_file": "artifacts.json",
  "targets": [{"target":"linux", "task":"package:linux", "hosts":["linux/amd64"],
    "architectures":["amd64"], "modes":["local","client"], "formats":["deb"],
    "destinations":["desktop"], "experimental":false, "verification":"build"}]
}`

func nativeContractFixture(t *testing.T, data string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "build", "native")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "contract.json"), []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
	return root
}

func linuxNativeRequest() nativeBuildRequest {
	return nativeBuildRequest{Schema: 1, Manager: "pnpm", Target: "linux", Arch: "amd64", Mode: "local", Format: "deb", Destination: "desktop"}
}

func TestNativePackagingSelectsOnlyAdvertisedCapabilities(t *testing.T) {
	contract, err := readNativeContract(nativeContractFixture(t, nativePackagingContractFixture))
	if err != nil {
		t.Fatal(err)
	}
	request := linuxNativeRequest()
	capability, err := contract.selectBuild(request, "linux", "amd64")
	if err != nil || capability.Task != "package:linux" {
		t.Fatalf("advertised Linux package was not selected: %+v, %v", capability, err)
	}
	for _, test := range []struct {
		name, hostOS, hostArch string
		change                 func(*nativeBuildRequest)
	}{
		{"host OS", "darwin", "amd64", func(*nativeBuildRequest) {}},
		{"host architecture", "linux", "arm64", func(*nativeBuildRequest) {}},
		{"architecture", "linux", "amd64", func(r *nativeBuildRequest) { r.Arch = "arm64" }},
		{"mode", "linux", "amd64", func(r *nativeBuildRequest) { r.Mode = "synced" }},
		{"format", "linux", "amd64", func(r *nativeBuildRequest) { r.Format = "rpm" }},
		{"destination", "linux", "amd64", func(r *nativeBuildRequest) { r.Destination = "simulator" }},
		{"target", "linux", "amd64", func(r *nativeBuildRequest) { r.Target = "android" }},
		{"manager", "linux", "amd64", func(r *nativeBuildRequest) { r.Manager = "bun" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := request
			test.change(&r)
			if _, err := contract.selectBuild(r, test.hostOS, test.hostArch); err == nil {
				t.Fatal("selected a combination the installed Native contract does not advertise")
			}
		})
	}
	contract.Targets = nil
	if _, err := contract.selectBuild(request, "linux", "amd64"); err == nil || !strings.Contains(err.Error(), "gorazana add github.com/gorazana/native@latest") {
		t.Fatalf("empty capabilities need actionable release guidance, not a recipe fallback: %v", err)
	}
}

func TestNativePackagingContractRejectsMalformedAdvertisements(t *testing.T) {
	for _, test := range []struct{ name, old, replacement string }{
		{"schema", `"schema": 1`, `"schema": 2`},
		{"Go pin", `"1.26.11"`, `"1.26.12"`},
		{"Goravel pin", `"v1.18.0"`, `"v1.18.1"`},
		{"Wails pin", `"v3.0.0"`, `"v3.0.0-alpha.1"`},
		{"taskfile escape", `"Taskfile.native.yml"`, `"../Taskfile.yml"`},
		{"request variable", `"GORAZANA_NATIVE_BUILD_REQUEST"`, `"PATH"`},
		{"result filename", `"artifacts.json"`, `"../artifacts.json"`},
		{"arbitrary task", `"package:linux"`, `"package:linux --force"`},
		{"wrong task", `"package:linux"`, `"mobile:android"`},
		{"unverified recipe", `"verification":"build"`, `"verification":"recipe"`},
		{"unknown top field", `"schema": 1`, `"schema": 1, "execute":"custom"`},
		{"case folded field", `"schema": 1`, `"Schema": 1`},
		{"duplicate field", `"schema": 1`, `"schema": 1, "schema": 1`},
		{"escaped duplicate", `"schema": 1`, `"schema": 1, "\u0073chema": 1`},
		{"nested duplicate", `"target":"linux"`, `"target":"linux", "target":"linux"`},
		{"unknown nested field", `"target":"linux"`, `"target":"linux", "command":"custom"`},
		{"missing experimental", `"experimental":false, `, ``},
		{"null experimental", `"experimental":false`, `"experimental":null`},
		{"false desktop status", `"experimental":false`, `"experimental":true`},
		{"duplicate capability value", `["amd64"]`, `["amd64","amd64"]`},
		{"empty capability value", `["amd64"]`, `[]`},
		{"unsupported host", `"linux/amd64"`, `"windows/amd64"`},
	} {
		t.Run(test.name, func(t *testing.T) {
			data := strings.Replace(nativePackagingContractFixture, test.old, test.replacement, 1)
			if data == nativePackagingContractFixture {
				t.Fatal("test mutation did not change its fixture")
			}
			if _, err := readNativeContract(nativeContractFixture(t, data)); err == nil {
				t.Fatal("malformed Native contract was accepted")
			}
		})
	}
	for _, data := range []string{nativePackagingContractFixture + `{}`, strings.Repeat(" ", 65537), "null", string([]byte{0xff, 0xfe})} {
		if _, err := readNativeContract(nativeContractFixture(t, data)); err == nil {
			t.Fatal("invalid or unbounded Native contract was accepted")
		}
	}
}

func TestNativePackagingKeepsCapabilityRowsIndependent(t *testing.T) {
	var data map[string]any
	if err := json.Unmarshal([]byte(nativePackagingContractFixture), &data); err != nil {
		t.Fatal(err)
	}
	rows := data["targets"].([]any)
	first := rows[0].(map[string]any)
	first["modes"] = []string{"local"}
	second := map[string]any{}
	for name, value := range first {
		second[name] = value
	}
	second["hosts"], second["architectures"], second["modes"] = []string{"linux/arm64"}, []string{"arm64"}, []string{"client"}
	data["targets"] = []any{first, second}
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	contract, err := readNativeContract(nativeContractFixture(t, string(raw)))
	if err != nil {
		t.Fatalf("independent rows for one target rejected: %v", err)
	}
	request := linuxNativeRequest()
	request.Arch, request.Mode = "arm64", "client"
	if _, err := contract.selectBuild(request, "linux", "arm64"); err != nil {
		t.Fatal(err)
	}
	request.Mode = "local"
	if _, err := contract.selectBuild(request, "linux", "arm64"); err == nil {
		t.Fatal("selection invented a capability by combining dimensions from separate rows")
	}
}

func TestNativePackagingRejectsNonDirectoryRootsClearly(t *testing.T) {
	root := filepath.Join(t.TempDir(), "file-root")
	if err := os.WriteFile(root, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := nativeRegularFile(root, "artifact.deb")
	if err == nil || strings.Contains(err.Error(), "%!") {
		t.Fatalf("root error must explain its type without formatting artifacts: %v", err)
	}
	link := filepath.Join(t.TempDir(), "link-root")
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Skipf("symlink permission unavailable: %v", err)
	}
	_, err = nativeRegularFile(link, "artifact.deb")
	if err == nil || strings.Contains(err.Error(), "%!") {
		t.Fatalf("symlink root error must explain its type: %v", err)
	}
}

func nativeArtifactsFixture(t *testing.T) (string, nativeBuildRequest, nativeBuildResult) {
	t.Helper()
	stage := t.TempDir()
	request := linuxNativeRequest()
	request.OutputDir = stage
	result := nativeBuildResult{Schema: 1, Target: "linux", Arch: "amd64", Mode: "local", Destination: "desktop", Artifacts: []nativePackageArtifact{{Path: "example-linux-amd64-local.deb", Format: "deb", Signing: "unsigned"}}}
	if err := os.WriteFile(filepath.Join(stage, result.Artifacts[0].Path), []byte("new package bytes"), 0644); err != nil {
		t.Fatal(err)
	}
	writeNativeResultFixture(t, stage, result)
	return stage, request, result
}

func writeNativeResultFixture(t *testing.T, stage string, result nativeBuildResult) {
	t.Helper()
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "artifacts.json"), data, 0644); err != nil {
		t.Fatal(err)
	}
}

func TestNativePackagingValidatesArtifactIdentityAndFiles(t *testing.T) {
	stage, request, _ := nativeArtifactsFixture(t)
	if _, err := readNativeArtifacts(stage, request); err != nil {
		t.Fatalf("fresh declared package rejected: %v", err)
	}
	for _, test := range []struct {
		name   string
		mutate func(*nativeBuildResult)
	}{
		{"schema", func(r *nativeBuildResult) { r.Schema = 2 }},
		{"target", func(r *nativeBuildResult) { r.Target = "android" }},
		{"arch", func(r *nativeBuildResult) { r.Arch = "arm64" }},
		{"mode", func(r *nativeBuildResult) { r.Mode = "client" }},
		{"destination", func(r *nativeBuildResult) { r.Destination = "debug" }},
		{"experimental", func(r *nativeBuildResult) { r.Experimental = true }},
		{"empty artifacts", func(r *nativeBuildResult) { r.Artifacts = nil }},
		{"duplicate artifact", func(r *nativeBuildResult) { r.Artifacts = append(r.Artifacts, r.Artifacts[0]) }},
		{"format", func(r *nativeBuildResult) { r.Artifacts[0].Format = "rpm" }},
		{"trusted signature claim", func(r *nativeBuildResult) { r.Artifacts[0].Signing = "signed" }},
		{"unexpected application signature", func(r *nativeBuildResult) { signature := "ad-hoc"; r.Artifacts[0].ApplicationSigning = &signature }},
		{"traversal", func(r *nativeBuildResult) { r.Artifacts[0].Path = "../outside.deb" }},
		{"backslash traversal", func(r *nativeBuildResult) { r.Artifacts[0].Path = `..\outside.deb` }},
		{"Windows alternate stream", func(r *nativeBuildResult) { r.Artifacts[0].Path += ":stream" }},
		{"absolute path", func(r *nativeBuildResult) { r.Artifacts[0].Path = "/outside.deb" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			stage, request, result := nativeArtifactsFixture(t)
			test.mutate(&result)
			writeNativeResultFixture(t, stage, result)
			if _, err := readNativeArtifacts(stage, request); err == nil {
				t.Fatal("invalid package result was accepted")
			}
		})
	}
	for _, test := range []string{"empty package", "missing package", "extra file", "extra directory", "symlink package", "symlink result"} {
		t.Run(test, func(t *testing.T) {
			stage, request, result := nativeArtifactsFixture(t)
			artifact := filepath.Join(stage, result.Artifacts[0].Path)
			switch test {
			case "empty package":
				if err := os.Truncate(artifact, 0); err != nil {
					t.Fatal(err)
				}
			case "missing package":
				if err := os.Remove(artifact); err != nil {
					t.Fatal(err)
				}
			case "extra file":
				if err := os.WriteFile(filepath.Join(stage, "stale.bin"), []byte("old"), 0644); err != nil {
					t.Fatal(err)
				}
			case "extra directory":
				if err := os.Mkdir(filepath.Join(stage, "unexpected"), 0755); err != nil {
					t.Fatal(err)
				}
			case "symlink package", "symlink result":
				path := artifact
				if test == "symlink result" {
					path = filepath.Join(stage, "artifacts.json")
				}
				outside := filepath.Join(t.TempDir(), "outside")
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(outside, data, 0644); err != nil {
					t.Fatal(err)
				}
				if err = os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err = os.Symlink(outside, path); err != nil {
					t.Skipf("symlinks require platform permission: %v", err)
				}
			}
			if _, err := readNativeArtifacts(stage, request); err == nil {
				t.Fatal("unowned, missing or unsafe artifact output was accepted")
			}
		})
	}
}

func TestNativePackagingRejectsEmptyApplicationSigningField(t *testing.T) {
	stage, request, _ := nativeArtifactsFixture(t)
	file := filepath.Join(stage, nativeArtifactsFile)
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	raw = []byte(strings.Replace(string(raw), `"signing":"unsigned"`, `"signing":"unsigned","application_signing":""`, 1))
	if err = os.WriteFile(file, raw, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err = readNativeArtifacts(stage, request); err == nil {
		t.Fatal("a deb result must omit application_signing, including an empty value")
	}
}

func TestNativePackagingAcceptsDeclaredPackageKinds(t *testing.T) {
	for _, tc := range []struct {
		target, arch, format, destination, filename, signing, applicationSigning string
		experimental                                                             bool
	}{
		{"linux", "amd64", "deb", "desktop", "app-linux.deb", "unsigned", "", false},
		{"windows", "amd64", "nsis", "desktop", "app-windows-installer.exe", "unsigned", "", false},
		{"darwin", "arm64", "dmg", "desktop", "app-darwin.dmg", "unsigned", "ad-hoc", false},
		{"android", "arm64", "apk", "debug", "app-android-debug.apk", "debug", "", true},
		{"ios", "arm64", "app.zip", "simulator", "app-ios.app.zip", "unsigned", "ad-hoc", true},
	} {
		t.Run(tc.target, func(t *testing.T) {
			stage := t.TempDir()
			request := nativeBuildRequest{Schema: 1, Manager: "npm", Target: tc.target, Arch: tc.arch, Mode: "local", Format: tc.format, Destination: tc.destination, OutputDir: stage}
			artifact := nativePackageArtifact{Path: tc.filename, Format: tc.format, Signing: tc.signing}
			if tc.applicationSigning != "" {
				artifact.ApplicationSigning = &tc.applicationSigning
			}
			result := nativeBuildResult{Schema: 1, Target: tc.target, Arch: tc.arch, Mode: "local", Destination: tc.destination, Experimental: tc.experimental, Artifacts: []nativePackageArtifact{artifact}}
			if err := os.WriteFile(filepath.Join(stage, tc.filename), []byte("fixture package bytes"), 0644); err != nil {
				t.Fatal(err)
			}
			writeNativeResultFixture(t, stage, result)
			if _, err := readNativeArtifacts(stage, request); err != nil {
				t.Fatal(err)
			}
			result.Experimental = !tc.experimental
			writeNativeResultFixture(t, stage, result)
			if _, err := readNativeArtifacts(stage, request); err == nil {
				t.Fatal("result changed the advertised experimental status")
			}
		})
	}
}

func TestNativePackagingRejectsMalformedResultJSON(t *testing.T) {
	for _, tc := range []struct{ name, from, to string }{
		{"duplicate identity", `"target":"linux"`, `"target":"linux","target":"linux"`},
		{"duplicate artifact", `"format":"deb"`, `"format":"deb","format":"deb"`},
		{"unknown artifact field", `"format":"deb"`, `"format":"deb","size":1`},
		{"case variant", `"path":`, `"Path":`},
		{"null signing", `"signing":"unsigned"`, `"signing":null`},
		{"null optional signing", `"signing":"unsigned"`, `"signing":"unsigned","application_signing":null`},
		{"missing required status", `"experimental":false,`, ``},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stage, request, _ := nativeArtifactsFixture(t)
			file := filepath.Join(stage, nativeArtifactsFile)
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			changed := strings.Replace(string(raw), tc.from, tc.to, 1)
			if changed == string(raw) {
				t.Fatal("fixture mutation had no effect")
			}
			if err := os.WriteFile(file, []byte(changed), 0644); err != nil {
				t.Fatal(err)
			}
			if _, err := readNativeArtifacts(stage, request); err == nil {
				t.Fatal("malformed result was accepted")
			}
		})
	}
}
