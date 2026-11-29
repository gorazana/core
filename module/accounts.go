package module

import (
	"context"
	"fmt"
	"strings"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/facades"
)

// AutoAccounts declares that owner offers automatic sign-in accounts for
// the given kinds of person ("" for a module with one kind): it registers
// each kind's two tenant settings (contracts.AutoAccountSettings), off by
// default. Saving the roles setting refuses a role the saving account may
// not give (MemberAccounts.GrantableRoles). Call it from the provider's
// Register, like Settings.
func AutoAccounts(owner string, kinds ...string) {
	if len(kinds) == 0 {
		kinds = []string{""}
	}
	for _, kind := range kinds {
		definitions := contracts.AutoAccountSettings(owner, kind)
		definitions[1].NormaliseContext = GrantableRoleKeys
		Settings(owner, definitions...)
	}
}

// GrantableRoleKeys normalises a comma-separated list of role machine names
// and refuses any role the signed-in account in ctx may not give.
func GrantableRoleKeys(ctx context.Context, value string) (string, error) {
	normalised, err := contracts.NormaliseRoleKeys(value)
	if err != nil || normalised == "" {
		return normalised, err
	}
	identity, err := facades.Resolve[contracts.CurrentIdentity](contracts.CurrentIdentityBinding)
	if err != nil {
		return "", err
	}
	accounts, err := facades.Resolve[contracts.MemberAccounts](contracts.MemberAccountsBinding)
	if err != nil {
		return "", err
	}
	actor, err := identity.UserID(ctx)
	if err != nil {
		return "", err
	}
	return checkGrantable(ctx, accounts, actor, normalised)
}

func checkGrantable(ctx context.Context, accounts contracts.MemberAccounts, actor uint, normalised string) (string, error) {
	grantable, err := accounts.GrantableRoles(ctx, actor)
	if err != nil {
		return "", err
	}
	allowed := map[string]bool{}
	for _, r := range grantable {
		allowed[r.Key] = true
	}
	var refused []string
	for _, key := range contracts.ParseRoleKeys(normalised) {
		if !allowed[key] {
			refused = append(refused, key)
		}
	}
	if len(refused) > 0 {
		return "", fmt.Errorf("roles you may not give: %s", strings.Join(refused, ", "))
	}
	return normalised, nil
}

// InviteAutomatically is contracts.InviteAutomatically with the installed
// SettingsReader and MemberAccounts: Invited=false with a nil error when
// either is missing (Settings or Access absent) or the kind's setting is
// off. Roles the actor may not give are left out and logged. The module
// calls it after its own person write has committed and never fails that
// write on the returned error.
func InviteAutomatically(ctx context.Context, a contracts.AutoAccount) (contracts.AutoAccountResult, error) {
	settings, err := facades.Resolve[contracts.SettingsReader](contracts.SettingsReaderBinding)
	if err != nil {
		return contracts.AutoAccountResult{}, nil
	}
	accounts, err := facades.Resolve[contracts.MemberAccounts](contracts.MemberAccountsBinding)
	if err != nil {
		return contracts.AutoAccountResult{}, nil
	}
	result, err := contracts.InviteAutomatically(ctx, settings, accounts, a)
	if len(result.SkippedRoles) > 0 {
		facades.Log().Warning(fmt.Sprintf("automatic account for %s person %s: roles not given (the creating account may not give them): %s",
			a.Module, a.PersonID, strings.Join(result.SkippedRoles, ", ")))
	}
	return result, err
}
