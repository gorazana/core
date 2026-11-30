package corecompat

import "testing"

func TestRanges(t *testing.T) {
	for _, c := range []struct {
		r, v string
		ok   bool
	}{
		{"", "(devel)", true}, {"^0.6", "v0.6.0", true}, {"^0.6", "0.7.0", false}, {"^0.6", "0.6.1-rc.1", false}, {"^0.6.1-rc.1", "v0.6.1-rc.2", true}, {"^0.6.1-rc.1", "v0.6.2-rc.1", false}, {"^0.0.1", "v0.0.2", false}, {"^2", "2.9.1", true}, {"~1.2", "1.3.0", false}, {">=0.6.0 <0.7.0 || =2", "v2.0.0", true}, {"1.2.3", "1.2.3+build", true}, {"~broken", "v1", false}, {"^1 ||", "v1", false},
	} {
		if got := Check("inventory", c.r, c.v); (got == nil) != c.ok {
			t.Errorf("%q with %q = %v, want compatible %t", c.r, c.v, got, c.ok)
		}
	}
}
