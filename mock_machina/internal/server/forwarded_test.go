package server_test

import (
	"crypto/tls"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/demola234/tiny-tools/mock_machina/internal/server"
)

func TestForwarded(t *testing.T) {
	t.Parallel()

	f := server.Forwarded{Trusted: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("127.0.0.1/32")}}
	for name, tc := range map[string]struct {
		remote, xff, proto string
		client             string
		secure             bool
	}{
		"direct":                     {"203.0.113.7:5000", "", "", "203.0.113.7", false},
		"untrusted sender's headers": {"203.0.113.7:5000", "198.51.100.1", "https", "203.0.113.7", false},
		"trusted proxy":              {"10.1.1.1:5000", "198.51.100.1", "https", "198.51.100.1", true},
		"two trusted hops":           {"127.0.0.1:5000", "198.51.100.1, 10.2.2.2", "https", "198.51.100.1", true},
		"spoofed first entry":        {"10.1.1.1:5000", "1.2.3.4, 198.51.100.1", "http", "198.51.100.1", false},
		"garbage stops the walk":     {"10.1.1.1:5000", "nope, 198.51.100.1", "", "198.51.100.1", false},
	} {
		req := httptest.NewRequestWithContext(t.Context(), "GET", "/", nil)
		req.RemoteAddr = tc.remote
		if tc.xff != "" {
			req.Header.Set("X-Forwarded-For", tc.xff)
		}
		if tc.proto != "" {
			req.Header.Set("X-Forwarded-Proto", tc.proto)
		}
		if got := f.Client(req); got != tc.client {
			t.Errorf("%s: client %s, want %s", name, got, tc.client)
		}
		if got := f.Secure(req); got != tc.secure {
			t.Errorf("%s: secure %v, want %v", name, got, tc.secure)
		}
	}

	req := httptest.NewRequestWithContext(t.Context(), "GET", "/", nil)
	req.TLS = &tls.ConnectionState{}
	if !f.Secure(req) {
		t.Error("a TLS connection isn't secure")
	}
	if server.Proxied(httptest.NewRequestWithContext(t.Context(), "GET", "/", nil)) {
		t.Error("a plain request counts as proxied")
	}
}
