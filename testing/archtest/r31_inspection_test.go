package archtest

import "testing"

func TestR31InspectionPeerDirection(t *testing.T) {
	for _, tc := range []struct {
		path, target string
		want         bool
	}{
		{"database/inspection/inspector.go", "database", false},
		{"database/connections.go", "database/inspection", true},
	} {
		t.Run(tc.path, func(t *testing.T) {
			a := parseFixture(t, map[string]string{tc.path: "package fixture\nimport _ \"github.com/gorazana/core/" + tc.target + "\"\n"}, true)
			if err := a.readPolicy(); err != nil {
				t.Fatal(err)
			}
			a.checkLayers()
			assertABFRule(t, a, "A-1", tc.want)
		})
	}
}
