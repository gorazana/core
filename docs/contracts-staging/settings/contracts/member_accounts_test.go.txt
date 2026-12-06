package contracts_test

import (
	"context"
	"errors"
	"testing"

	"github.com/gorazana/core/contracts"
)

type settingsFake map[string]string

func (s settingsFake) Effective(_ context.Context, key string) (contracts.SettingValue, error) {
	v, ok := s[key]
	if !ok {
		return contracts.SettingValue{}, contracts.ErrSettingUnknown
	}
	return contracts.SettingValue{Key: key, Value: v}, nil
}

type accountsFake struct {
	got       []contracts.MemberInvite
	err       error
	grantable []contracts.MemberRole
}

func (a *accountsFake) InviteMember(_ context.Context, in contracts.MemberInvite) (contracts.MemberInvitation, error) {
	a.got = append(a.got, in)
	return contracts.MemberInvitation{AccountID: 11, Sent: true}, a.err
}
func (a *accountsFake) CanManageAccount(context.Context, uint, uint) (bool, error) { return false, nil }
func (a *accountsFake) AccountOf(context.Context, uint) (contracts.MemberAccount, bool, error) {
	return contracts.MemberAccount{}, false, nil
}
func (a *accountsFake) AccountByEmail(context.Context, string) (contracts.MemberAccount, bool, error) {
	return contracts.MemberAccount{}, false, nil
}
func (a *accountsFake) GrantableRoles(context.Context, uint) ([]contracts.MemberRole, error) {
	return a.grantable, nil
}

func TestAutoAccountKeysAndSettings(t *testing.T) {
	if a, r := contracts.AutoAccountKeys("people", ""); a != "people.accounts.auto" || r != "people.accounts.roles" {
		t.Fatalf("single kind: %s %s", a, r)
	}
	if a, r := contracts.AutoAccountKeys("participants", "contact"); a != "participants.accounts.auto_contact" || r != "participants.accounts.roles_contact" {
		t.Fatalf("kind: %s %s", a, r)
	}
	defs := contracts.AutoAccountSettings("people", "")
	if len(defs) != 2 || defs[0].Default != "false" || defs[0].Type != contracts.SettingBool || defs[1].Normalise == nil || defs[0].Update != contracts.MemberAccountsPermission {
		t.Fatalf("definitions: %+v", defs)
	}
	if v, err := contracts.NormaliseRoleKeys(" Member, viewer,member ,"); err != nil || v != "member,viewer" {
		t.Fatalf("normalise: %q %v", v, err)
	}
	if _, err := contracts.NormaliseRoleKeys("bad role"); err == nil {
		t.Fatal("a role key with a space was accepted")
	}
}

func TestInviteAutomaticallyIsOptIn(t *testing.T) {
	ctx := context.Background()
	person := contracts.AutoAccount{Module: "people", PersonID: "p1", Email: "w@example.test", Name: "W", Actor: 1}
	accounts := &accountsFake{grantable: []contracts.MemberRole{{Key: "member"}}}
	for name, s := range map[string]settingsFake{"undeclared": {}, "off": {"people.accounts.auto": "false"}, "garbage": {"people.accounts.auto": "maybe"}} {
		if r, err := contracts.InviteAutomatically(ctx, s, accounts, person); r.Invited || err != nil {
			t.Fatalf("%s: invited=%v %v", name, r.Invited, err)
		}
	}
	on := settingsFake{"people.accounts.auto": "true", "people.accounts.roles": "member,owner"}
	noEmail := person
	noEmail.Email = " "
	if r, _ := contracts.InviteAutomatically(ctx, on, accounts, noEmail); r.Invited {
		t.Fatal("invited a person without an email")
	}
	if r, _ := contracts.InviteAutomatically(ctx, on, nil, person); r.Invited {
		t.Fatal("invited without Access")
	}
	if len(accounts.got) != 0 {
		t.Fatalf("calls while off: %v", accounts.got)
	}
	// Review 5: only the roles the actor may give; the others are reported.
	r, err := contracts.InviteAutomatically(ctx, on, accounts, person)
	if err != nil || !r.Invited || r.Invitation.AccountID != 11 || accounts.got[0].PersonID != "p1" || len(accounts.got[0].RoleKeys) != 1 || accounts.got[0].RoleKeys[0] != "member" ||
		len(r.SkippedRoles) != 1 || r.SkippedRoles[0] != "owner" {
		t.Fatalf("on: %+v %v %+v", r, err, accounts.got)
	}
	accounts.err = &contracts.MemberEmailTakenError{Email: person.Email, AccountID: 3}
	if r, err := contracts.InviteAutomatically(ctx, on, accounts, person); r.Invited || !errors.Is(err, contracts.ErrMemberEmailTaken) {
		t.Fatalf("taken: %v %v", r.Invited, err)
	}
}
