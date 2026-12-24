package server

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"syscall"
	"time"
)

// Outbound decides which addresses webhooks and the proxy may connect to.
//
// A contract can name any URL, and a template can take one from the request
// (url: "{{ header.x-hook-url }}"), so a mock that other machines can reach
// could be made to call this machine, the local network or a cloud metadata
// service. With Restrict set, connections to those addresses are refused
// unless Allow names them. The check runs on the address actually dialed,
// after DNS, so a name that resolves to a private address is caught too.
type Outbound struct {
	Restrict bool
	// Allow lists what may be reached anyway: IP ranges ("10.0.0.0/8",
	// "192.168.1.20") and host names ("api.internal"), matched exactly.
	Allow []string
	// Setting names how to change Allow, for error messages, like
	// "--allow-outbound".
	Setting string
}

// ErrOutboundRefused is wrapped by the error a refused connection returns.
var ErrOutboundRefused = errors.New("outbound connection refused")

var blocked = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),      // "this network"
	netip.MustParsePrefix("10.0.0.0/8"),     // private
	netip.MustParsePrefix("100.64.0.0/10"),  // carrier-grade NAT
	netip.MustParsePrefix("127.0.0.0/8"),    // loopback
	netip.MustParsePrefix("169.254.0.0/16"), // link-local, cloud metadata
	netip.MustParsePrefix("172.16.0.0/12"),  // private
	netip.MustParsePrefix("192.0.0.0/24"),   // IETF protocol assignments
	netip.MustParsePrefix("192.168.0.0/16"), // private
	netip.MustParsePrefix("198.18.0.0/15"),  // benchmarking
	netip.MustParsePrefix("224.0.0.0/4"),    // multicast
	netip.MustParsePrefix("240.0.0.0/4"),    // reserved, broadcast
	netip.MustParsePrefix("::/128"),         // unspecified
	netip.MustParsePrefix("::1/128"),        // loopback
	netip.MustParsePrefix("fc00::/7"),       // unique local
	netip.MustParsePrefix("fe80::/10"),      // link-local
	netip.MustParsePrefix("ff00::/8"),       // multicast
}

// Check reports whether a connection to host (a name or an IP) at ip may
// go ahead.
func (o Outbound) Check(host string, ip netip.Addr) error {
	if !o.Restrict {
		return nil
	}
	ip = ip.Unmap()
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, a := range o.Allow {
		a = strings.ToLower(a)
		if a == host {
			return nil
		}
		if p, err := netip.ParsePrefix(a); err == nil && p.Contains(ip) {
			return nil
		}
		if addr, err := netip.ParseAddr(a); err == nil && addr.Unmap() == ip {
			return nil
		}
	}
	if !slices.ContainsFunc(blocked, func(p netip.Prefix) bool { return p.Contains(ip) }) {
		return nil
	}
	setting := cmp.Or(o.Setting, "the outbound allow list")
	allow := ip.String()
	if host != "" && host != allow {
		allow = host + " or " + allow
	}
	return fmt.Errorf("%w to %s: it's a %s address, which a mock other machines can reach doesn't call; allow it with %s %s",
		ErrOutboundRefused, ip, kind(ip), setting, allow)
}

func kind(ip netip.Addr) string {
	switch {
	case ip.IsLoopback():
		return "loopback"
	case ip.IsLinkLocalUnicast():
		return "link-local"
	case ip.IsPrivate():
		return "private"
	default:
		return "reserved"
	}
}

// dialContext dials like net.Dialer, refusing addresses Check rejects. The
// check runs in the dialer's Control hook, on the resolved address of every
// attempt, so DNS can't swap in a forbidden one after a check.
func (o Outbound) dialContext() func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		d := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
		d.Control = func(_, address string, _ syscall.RawConn) error {
			ipText, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip, err := netip.ParseAddr(ipText)
			if err != nil {
				return err
			}
			return o.Check(host, ip)
		}
		return d.DialContext(ctx, network, addr)
	}
}

// transport is http.DefaultTransport's settings with the checked dialer.
func (o Outbound) transport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DialContext = o.dialContext()
	return t
}
