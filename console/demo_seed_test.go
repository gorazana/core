package console

import (
	"context"
	"github.com/gorazana/core/contracts"
	"testing"
)

type demoDirectory struct{ contracts.TenantDirectory }

func (demoDirectory) Tenants(_ context.Context, _ []uint) (map[uint]contracts.TenantSummary, error) {
	return map[uint]contracts.TenantSummary{1: {ID: 1, Status: "active", Domains: []string{"demo.example.test"}}, 2: {ID: 2, Status: "suspended", Domains: []string{"paused.example.test"}}}, nil
}
func TestDemoTenantAndSize(t *testing.T) {
	for _, test := range []struct {
		size  string
		count int
	}{{"", 5}, {"small", 5}, {"medium", 25}, {"large", 0}} {
		count, err := demoCount(test.size)
		if count != test.count || (err != nil) != (test.count == 0) {
			t.Fatalf("size %q: %d %v", test.size, count, err)
		}
	}
	for _, test := range []struct {
		host string
		id   uint
	}{{"demo.example.test", 1}, {"example.test", 0}, {"paused.example.test", 0}} {
		id, err := demoTenant(context.Background(), demoDirectory{}, []uint{1, 2}, test.host)
		if id != test.id || (err != nil) != (test.id == 0) {
			t.Fatalf("host %q: %d %v", test.host, id, err)
		}
	}
}
