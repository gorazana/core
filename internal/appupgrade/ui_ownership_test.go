package appupgrade

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gorazana/core/internal/corepublication"
)

const uiOwnershipLock = "gorazana.ui.lock.json"

func uiUpgradeFixture(t *testing.T) *fixture {
	t.Helper()
	f := setup(t)
	old := "package bootstrap\n\n// upstream old\n\n\n\nfunc configureFor() {\n\tuihttp.Reset()\n\n\n\n\n}\n"
	incoming := strings.Replace(old, "upstream old", "upstream new", 1)
	installed := strings.Replace(old, "\n}\n", "\n\tconfigureUI()\n}\n", 1)
	put(t, f.previous.dir, "stubs/bootstrap/app.go.stub", old)
	put(t, f.target.dir, "stubs/bootstrap/app.go.stub", incoming)
	put(t, f.root, "bootstrap/app.go", installed)
	raw, err := os.ReadFile(filepath.Join("..", "appui", "testdata", "react", "application-lock.json"))
	if err != nil {
		t.Fatal(err)
	}
	var ledger map[string]json.RawMessage
	if err := json.Unmarshal(raw, &ledger); err != nil {
		t.Fatal(err)
	}
	var managed map[string]string
	if err := json.Unmarshal(ledger["managedFiles"], &managed); err != nil {
		t.Fatal(err)
	}
	managed["bootstrap/app.go"] = corepublication.Digest([]byte(installed))
	ledger["managedFiles"], err = json.Marshal(managed)
	if err != nil {
		t.Fatal(err)
	}
	ledger["releaseEvidence"] = json.RawMessage(`{"number":9007199254740993,"reference":"future metadata"}`)
	raw, err = json.MarshalIndent(ledger, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	put(t, f.root, uiOwnershipLock, string(raw)+"\n")
	return f
}

func uiUpgradeManaged(t *testing.T, f *fixture) map[string]string {
	t.Helper()
	var ledger struct {
		ManagedFiles map[string]string `json:"managedFiles"`
	}
	if err := json.Unmarshal([]byte(get(t, f.root, uiOwnershipLock)), &ledger); err != nil {
		t.Fatal(err)
	}
	return ledger.ManagedFiles
}

func uiUpgradeMetadata(t *testing.T, raw string) map[string]string {
	t.Helper()
	var ledger map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &ledger); err != nil {
		t.Fatal(err)
	}
	delete(ledger, "managedFiles")
	result := map[string]string{}
	for name, value := range ledger {
		var compact bytes.Buffer
		if err := json.Compact(&compact, value); err != nil {
			t.Fatal(err)
		}
		result[name] = compact.String()
	}
	return result
}

func TestUpgradeReconcilesUIOwnedBootstrapWithMetadataIntact(t *testing.T) {
	f := uiUpgradeFixture(t)
	before := get(t, f.root, uiOwnershipLock)
	if err := f.invoke(t, "v0.6.0", false, nil); err != nil {
		t.Fatal(err)
	}
	merged := get(t, f.root, "bootstrap/app.go")
	if !strings.Contains(merged, "upstream new") || !strings.Contains(merged, "configureUI()") {
		t.Fatalf("three-way bootstrap merge lost source: %s", merged)
	}
	if uiUpgradeManaged(t, f)["bootstrap/app.go"] != corepublication.Digest([]byte(merged)) {
		t.Fatal("successful Core upgrade left the UI-owned bootstrap hash stale")
	}
	if !reflect.DeepEqual(uiUpgradeMetadata(t, before), uiUpgradeMetadata(t, get(t, f.root, uiOwnershipLock))) {
		t.Fatal("ownership reconciliation altered kit, source, plugin or unknown metadata")
	}
}

func TestUpgradeMergesAppEditsWithoutClaimingUIOwnership(t *testing.T) {
	f := uiUpgradeFixture(t)
	before := get(t, f.root, uiOwnershipLock)
	local := strings.Replace(get(t, f.root, "bootstrap/app.go"), "uihttp.Reset()", "uihttp.Reset()\n\t// Keep this application edit.", 1)
	put(t, f.root, "bootstrap/app.go", local)
	if err := f.invoke(t, "v0.6.0", false, nil); err != nil {
		t.Fatal(err)
	}
	merged := get(t, f.root, "bootstrap/app.go")
	if !strings.Contains(merged, "upstream new") || !strings.Contains(merged, "Keep this application edit") || !strings.Contains(merged, "configureUI()") {
		t.Fatalf("upgrade failed to merge the app edit: %s", merged)
	}
	if get(t, f.root, uiOwnershipLock) != before {
		t.Fatal("upgrade silently blessed a pre-existing application edit as UI-owned")
	}
	if !strings.Contains(f.out.String(), "UI ownership") || !strings.Contains(f.out.String(), "bootstrap/app.go") {
		t.Fatalf("upgrade did not report the unclaimed shared file: %s", &f.out)
	}
}

func TestUpgradeUIOwnershipRollsBackWithDependenciesAndSurvivesResume(t *testing.T) {
	for _, fail := range []string{"go get github.com/gorazana/core@v0.6.0 github.com/goravel/framework@v1.18.0 go@1.26.11", "go mod tidy"} {
		t.Run(fail, func(t *testing.T) {
			f := uiUpgradeFixture(t)
			before, bootstrap := get(t, f.root, uiOwnershipLock), get(t, f.root, "bootstrap/app.go")
			f.fail = fail
			if err := f.invoke(t, "v0.6.0", false, nil); err == nil || !strings.Contains(err.Error(), "simulated failure") {
				t.Fatalf("expected dependency failure: %v", err)
			}
			if get(t, f.root, uiOwnershipLock) != before || get(t, f.root, "bootstrap/app.go") != bootstrap || get(t, f.root, "go.mod") != goMod(f.previous.version) {
				t.Fatal("dependency failure did not restore the shared source and exact UI lock")
			}
		})
	}
	f := uiUpgradeFixture(t)
	f.fail = "npm run build"
	if err := f.invoke(t, "v0.6.0", false, nil); err == nil {
		t.Fatal("expected late build failure")
	}
	if uiUpgradeManaged(t, f)["bootstrap/app.go"] != corepublication.Digest([]byte(get(t, f.root, "bootstrap/app.go"))) {
		t.Fatal("pending upgrade retained stale shared UI ownership")
	}
	lock := get(t, f.root, uiOwnershipLock)
	f.fail, f.commands = "", nil
	if err := f.invoke(t, "v0.6.0", false, nil); err != nil {
		t.Fatal(err)
	}
	if get(t, f.root, uiOwnershipLock) != lock || !slices.Equal(f.commands, []string{"npm run build", "go run . artisan migrate"}) {
		t.Fatalf("resume changed ownership or repeated completed stages: %v", f.commands)
	}
}

func TestUpgradeUIOwnershipDryRunAndProtectedLedger(t *testing.T) {
	f := uiUpgradeFixture(t)
	before, bootstrap := get(t, f.root, uiOwnershipLock), get(t, f.root, "bootstrap/app.go")
	if err := f.invoke(t, "v0.6.0", true, nil); err != nil {
		t.Fatal(err)
	}
	if get(t, f.root, uiOwnershipLock) != before || get(t, f.root, "bootstrap/app.go") != bootstrap || len(f.commands) != 0 {
		t.Fatal("dry run changed shared source, ownership or dependencies")
	}
	put(t, f.target.dir, "stubs/"+uiOwnershipLock, `{"replacement":"Core must not own this ledger"}`)
	if err := f.invoke(t, "v0.6.0", false, nil); err == nil || !strings.Contains(err.Error(), "protected app path") {
		t.Fatalf("accepted a Core-owned UI ledger: %v", err)
	}
	if get(t, f.root, uiOwnershipLock) != before || get(t, f.root, "bootstrap/app.go") != bootstrap || len(f.commands) != 0 {
		t.Fatal("protected-path refusal changed application state")
	}
}

func TestUpgradeRefusesDeletionOfRequiredUIAsset(t *testing.T) {
	f := uiUpgradeFixture(t)
	name, content := "core/resources/brand/icons/home.svg", "<svg>installed shared icon</svg>\n"
	put(t, f.previous.dir, "resources/brand/icons/home.svg", content)
	put(t, f.root, name, content)
	var ledger map[string]json.RawMessage
	if err := json.Unmarshal([]byte(get(t, f.root, uiOwnershipLock)), &ledger); err != nil {
		t.Fatal(err)
	}
	managed := uiUpgradeManaged(t, f)
	managed[name] = corepublication.Digest([]byte(content))
	var err error
	ledger["managedFiles"], err = json.Marshal(managed)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(ledger)
	if err != nil {
		t.Fatal(err)
	}
	put(t, f.root, uiOwnershipLock, string(raw))
	before, bootstrap := get(t, f.root, uiOwnershipLock), get(t, f.root, "bootstrap/app.go")
	if err := f.invoke(t, "v0.6.0", false, nil); err == nil || !strings.Contains(err.Error(), name) {
		t.Fatalf("accepted deletion of a required UI asset: %v", err)
	}
	if get(t, f.root, uiOwnershipLock) != before || get(t, f.root, name) != content || get(t, f.root, "bootstrap/app.go") != bootstrap || len(f.commands) != 0 {
		t.Fatal("UI asset deletion refusal changed app source or dependencies")
	}
}
