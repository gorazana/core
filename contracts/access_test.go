package contracts

import "testing"

func TestIdentityKindBoundaries(t *testing.T) {
	for _, tc := range []struct {
		id   uint
		kind IdentityKind
	}{
		{0, IdentityUnknown}, {1, IdentityHuman}, {1 << 62, IdentityHuman},
		{(1 << 62) + 1, IdentitySupport}, {(1 << 62) + (1 << 61) - 1, IdentitySupport},
		{(1 << 62) + (1 << 61), IdentityService}, {(1 << 63) - 1, IdentityService}, {1 << 63, IdentityUnknown},
	} {
		if got := IdentityKindOf(tc.id); got != tc.kind {
			t.Errorf("id=%d kind=%s want=%s", tc.id, got, tc.kind)
		}
		if IsSupportIdentity(tc.id) != (tc.kind == IdentitySupport) {
			t.Errorf("support classification id=%d", tc.id)
		}
		if IsServiceIdentity(tc.id) != (tc.kind == IdentityService) {
			t.Errorf("service classification id=%d", tc.id)
		}
	}
}
