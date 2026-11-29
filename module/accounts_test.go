package module

import (
	"context"
	"testing"

	"github.com/gorazana/core/contracts"
)

type grantableFake struct {
	contracts.MemberAccounts
	roles []contracts.MemberRole
}

func (g grantableFake) GrantableRoles(context.Context, uint) ([]contracts.MemberRole, error) {
	return g.roles, nil
}

// Review 5: the automatic accounts roles setting refuses a role the saving
// account may not give.
func TestAutoAccountRolesMustBeGrantableBySaver(t *testing.T) {
	accounts := grantableFake{roles: []contracts.MemberRole{{Key: "member"}}}
	if v, err := checkGrantable(context.Background(), accounts, 1, "member"); err != nil || v != "member" {
		t.Fatalf("grantable: %q %v", v, err)
	}
	if _, err := checkGrantable(context.Background(), accounts, 1, "member,owner"); err == nil {
		t.Fatal("a role the saver may not give was accepted")
	}
}
