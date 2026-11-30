package contracts

// IsNeutralBinding identifies core-owned ports whose provider is selected by
// the application. Portable packages declare these bindings, never a concrete
// implementation in requires.modules. Runtime ordering still includes the
// selected provider, and missing or duplicate providers remain errors.
func IsNeutralBinding(name string) bool {
	if IsSecurityBinding(name) {
		return true
	}
	switch name {
	case TenantDatabaseProviderBinding, TenantOperationsBinding, WorkspaceActorsBinding, WorkspaceTenantsBinding:
		return true
	}
	return false
}
