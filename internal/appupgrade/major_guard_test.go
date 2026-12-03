package appupgrade

import (
	"strings"
	"testing"
)

func TestImplicitMajorListsEveryIncompatiblePackageAndChangelog(t *testing.T) {
	for _, dry := range []bool{false, true} {
		f := setup(t)
		f.target.version = "v1.0.0"
		putCoreManifest(t, f.target)
		lock := strings.Replace(get(t, f.root, "modules.lock.json"), `"modules":{}`, `"modules":{"orders":{"origin":"local","group":"sales"},"accounts":{"origin":"local","group":"identity"}}`, 1)
		put(t, f.root, "modules.lock.json", lock)
		put(t, f.root, "modules/sales/orders/module.json", installedManifest("orders", "^0.5.0"))
		put(t, f.root, "modules/identity/accounts/module.json", installedManifest("accounts", "^0.6.0"))
		err := f.invoke(t, "", dry)
		if err == nil {
			t.Fatal("implicit major upgrade succeeded")
		}
		for _, want := range []string{"--to v1.0.0", "orders", "^0.5.0", "accounts", "^0.6.0"} {
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("major refusal omits %q: %v", want, err)
			}
		}
		if !strings.Contains(f.out.String(), "Core v0.5.0 → v1.0.0") || !strings.Contains(f.out.String(), "Changelog v0.5.0 to v1.0.0") {
			t.Fatalf("major proposal has no version/changelog context: %s", &f.out)
		}
		if len(f.commands) != 0 || get(t, f.root, "modules.lock.json") != lock || get(t, f.root, "go.mod") != goMod(f.previous.version) {
			t.Fatal("major refusal changed the application")
		}
	}
}
