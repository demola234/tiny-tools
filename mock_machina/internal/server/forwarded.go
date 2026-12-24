package server

import (
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
)

// Forwarded reads what a reverse proxy in front of the mock says about the
// original request. Its headers are believed only from Trusted addresses:
// anyone can send them.
type Forwarded struct {
	Trusted []netip.Prefix
}

var forwardHeaders = []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Proto", "X-Forwarded-Host", "X-Real-Ip"}

func (f Forwarded) trusts(ip netip.Addr) bool {
	ip = ip.Unmap()
	for _, p := range f.Trusted {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

func peer(req *http.Request) (netip.Addr, bool) {
	host, _, err := net.SplitHostPort(req.RemoteAddr)
	if err != nil {
		host = req.RemoteAddr
	}
	ip, err := netip.ParseAddr(host)
	return ip.Unmap(), err == nil
}

// FromTrustedProxy reports whether the connection comes from a trusted
// proxy.
func (f Forwarded) FromTrustedProxy(req *http.Request) bool {
	ip, ok := peer(req)
	return ok && f.trusts(ip)
}

// Proxied reports whether the request says it came through a proxy, trusted
// or not. A request that did isn't from this machine, whatever address the
// connection comes from: a proxy on this machine connects from loopback.
func Proxied(req *http.Request) bool {
	for _, h := range forwardHeaders {
		if req.Header.Get(h) != "" {
			return true
		}
	}
	return false
}

// ClientIP is the address of the client that sent the request: the
// connection's, or, from a trusted proxy, the last address in
// X-Forwarded-For that isn't a trusted proxy itself.
func (f Forwarded) ClientIP(req *http.Request) (netip.Addr, bool) {
	ip, ok := peer(req)
	if !ok || !f.trusts(ip) {
		return ip, ok
	}
	hops := strings.Split(strings.Join(req.Header.Values("X-Forwarded-For"), ","), ",")
	for _, h := range slices.Backward(hops) {
		hop, err := netip.ParseAddr(strings.TrimSpace(h))
		if err != nil {
			return ip, true
		}
		hop = hop.Unmap()
		if !f.trusts(hop) {
			return hop, true
		}
		ip = hop
	}
	return ip, true
}

// Client is ClientIP as text, for Limits.Client.
func (f Forwarded) Client(req *http.Request) string {
	if ip, ok := f.ClientIP(req); ok {
		return ip.String()
	}
	return req.RemoteAddr
}

// Secure reports whether the client reached the mock over HTTPS: directly,
// or through a trusted proxy that says so.
func (f Forwarded) Secure(req *http.Request) bool {
	if req.TLS != nil {
		return true
	}
	return f.FromTrustedProxy(req) && strings.EqualFold(strings.TrimSpace(strings.Split(req.Header.Get("X-Forwarded-Proto"), ",")[0]), "https")
}
