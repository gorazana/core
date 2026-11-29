package http

import "testing"

// Only declared branded pages read the host's tenant; other shell-less pages,
// such as public CMS sites, skip the lookup.
func TestIncludesHostTenantInAuthenticatedTenantShell(t *testing.T) {
	actor := &ShellActorView{ID: "1"}
	for _, tc := range []struct {
		name      string
		shell     *ShellView
		component string
		want      bool
	}{
		{"tenant", &ShellView{Realm: "tenant", Actor: actor}, "core/workspace/Home", true},
		{"platform", &ShellView{Realm: "platform", Actor: actor}, ErrorComponent, false},
		{"no actor", &ShellView{Realm: "tenant"}, "core/workspace/Home", false},
		{"public branded", nil, ErrorComponent, true},
		{"public unrelated", nil, "cms/public/Page", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := includesHostTenant(tc.shell, tc.component); got != tc.want {
				t.Fatalf("includesHostTenant = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestShowsHostTenantOnlyOnDeclaredPages(t *testing.T) {
	hostTenantPages.Lock()
	saved := append([]string(nil), hostTenantPages.names...)
	hostTenantPages.Unlock()
	t.Cleanup(func() {
		hostTenantPages.Lock()
		hostTenantPages.names = saved
		hostTenantPages.Unlock()
	})
	ShowHostTenantOn("fixture/auth/", "fixture/Verify", " ")
	for component, want := range map[string]bool{
		ErrorComponent:        true,
		"fixture/auth/Login":  true,
		"fixture/Verify":      true,
		"fixture/VerifyOther": false,
		"fixture/authorities": false,
		"cms/public/Page":     false,
		"":                    false,
	} {
		if got := showsHostTenant(component); got != want {
			t.Fatalf("showsHostTenant(%q) = %v, want %v", component, got, want)
		}
	}
}
