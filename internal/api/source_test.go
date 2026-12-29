package api

import (
	"net/http/httptest"
	"testing"
)

func TestSourceIsTheAddressTheNearestProxySaw(t *testing.T) {
	for _, c := range []struct{ remote, forwarded, want string }{
		{"203.0.113.7:5000", "", "203.0.113.7"},
		{"203.0.113.7:5000", "198.51.100.1", "203.0.113.7"},
		{"127.0.0.1:5000", "", "127.0.0.1"},
		{"127.0.0.1:5000", "198.51.100.1, 203.0.113.7", "203.0.113.7"},
		{"[::ffff:172.17.0.1]:5000", "203.0.113.7", "203.0.113.7"},
		{"127.0.0.1:5000", "nonsense", "127.0.0.1"},
		{"[2001:db8:1:2:aaaa::1]:5000", "", "2001:db8:1:2::/64"},
		{"[2001:db8:1:2:bbbb::9]:5000", "", "2001:db8:1:2::/64"},
	} {
		r := httptest.NewRequest("POST", "/api/auth/signin", nil)
		r.RemoteAddr = c.remote
		if c.forwarded != "" {
			r.Header.Set("X-Forwarded-For", c.forwarded)
		}
		if got := source(r); got != c.want {
			t.Errorf("from %s, forwarded for %q: %s, want %s", c.remote, c.forwarded, got, c.want)
		}
	}
}
