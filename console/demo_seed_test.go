package console

import "testing"

func TestDemoSizeAndHostRequest(t *testing.T) {
	for _, test := range []struct {
		size  string
		count int
	}{{"", 5}, {"small", 5}, {"medium", 25}, {"large", 0}} {
		count, err := demoCount(test.size)
		if count != test.count || (err != nil) != (test.count == 0) {
			t.Fatalf("size %q: %d %v", test.size, count, err)
		}
	}
	request := hostRequest("demo.example.test")
	if request.Host() != "demo.example.test" || request.Header("Host") != "" || request.Cookie("session") != "" || request.Session("tenant") != "" {
		t.Fatalf("host request carries more than its host: %+v", request)
	}
}
