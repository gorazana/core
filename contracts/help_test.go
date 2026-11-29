package contracts

import "testing"

func TestHelpActorSnapshotIsImmutable(t *testing.T) {
	abilities := []string{"access.users.view"}
	owners := []string{"access"}
	a := NewHelpActor(7, 3, HelpMember, abilities, owners)
	abilities[0] = "access.users.delete"
	owners[0] = "files"
	if a.UserID() != 7 || a.TenantID() != 3 || a.Audience() != HelpMember || !a.Allows("access.users.view") || a.Allows("access.users.delete") || !a.Enabled("access") || a.Enabled("files") {
		t.Fatal("mutable authorization snapshot")
	}
}
