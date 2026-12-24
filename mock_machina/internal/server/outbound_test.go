package server_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/demola234/tiny-tools/mock_machina/internal/config"
	"github.com/demola234/tiny-tools/mock_machina/internal/server"
	"github.com/demola234/tiny-tools/mock_machina/internal/testkit"
)

func TestOutbound_Check(t *testing.T) {
	t.Parallel()

	restricted := server.Outbound{Restrict: true, Setting: "--allow-outbound"}
	for addr, refused := range map[string]bool{
		"127.0.0.1":        true,
		"10.1.2.3":         true,
		"172.20.0.1":       true,
		"192.168.1.20":     true,
		"169.254.169.254":  true,
		"100.64.0.1":       true,
		"0.0.0.0":          true,
		"::1":              true,
		"::ffff:127.0.0.1": true,
		"fd00::1":          true,
		"fe80::1":          true,
		"8.8.8.8":          false,
		"2606:4700::1111":  false,
	} {
		err := restricted.Check("", netip.MustParseAddr(addr))
		if refused != errors.Is(err, server.ErrOutboundRefused) {
			t.Errorf("%s: err = %v, want refused %v", addr, err, refused)
		}
	}

	err := restricted.Check("metadata.internal", netip.MustParseAddr("169.254.169.254"))
	if want := "allow it with --allow-outbound metadata.internal or 169.254.169.254"; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("error %q doesn't say how to allow it (%q)", err, want)
	}

	allowed := server.Outbound{Restrict: true, Allow: []string{"10.0.0.0/8", "192.168.1.20", "API.Internal"}}
	for host, addr := range map[string]string{"": "10.9.9.9", "x": "192.168.1.20", "api.internal.": "172.16.0.5"} {
		if err := allowed.Check(host, netip.MustParseAddr(addr)); err != nil {
			t.Errorf("allowed %s (%s): %v", host, addr, err)
		}
	}
	if err := allowed.Check("", netip.MustParseAddr("192.168.1.21")); err == nil {
		t.Error("an address next to an allowed one was let through")
	}
	if err := (server.Outbound{}).Check("", netip.MustParseAddr("127.0.0.1")); err != nil {
		t.Errorf("unrestricted refused loopback: %v", err)
	}
}

func outboundHookServer(t *testing.T, out server.Outbound) (*httptest.Server, *receiver, string, <-chan server.Request) {
	t.Helper()
	recv := &receiver{}
	hooks := httptest.NewServer(recv)
	t.Cleanup(hooks.Close)
	proj, probs, err := config.LoadFS(testkit.MapFS(t, map[string]string{"routes/payments.yaml": hookProject}))
	if err != nil || len(probs) > 0 {
		t.Fatalf("load: %v %v", probs, err)
	}
	got := make(chan server.Request, 16)
	h, err := server.New(proj, server.Options{Report: func(r server.Request) { got <- r }, WebhookRetryWait: time.Millisecond, Outbound: out})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv, recv, hooks.URL, got
}

func TestOutbound_Webhooks(t *testing.T) {
	t.Parallel()

	// The hook URL comes from a request header, so any client could aim the
	// mock at this machine. Restricted, it refuses, by IP and by a name that
	// resolves to loopback.
	srv, recv, hooks, got := outboundHookServer(t, server.Outbound{Restrict: true, Setting: "--allow-outbound"})
	u, _ := url.Parse(hooks)
	for _, target := range []string{hooks, "http://localhost:" + u.Port()} {
		pay(t, srv, target)
		r := nextWebhook(t, got)
		if r.Problem != server.ProblemBackend || !strings.Contains(r.Detail, "outbound connection refused") || !strings.Contains(r.Detail, "--allow-outbound") {
			t.Errorf("webhook to %s: problem %q, detail %q", target, r.Problem, r.Detail)
		}
	}
	if d := recv.deliveries(); len(d) != 0 {
		t.Errorf("the receiver got %v", d)
	}

	srv, recv, hooks, got = outboundHookServer(t, server.Outbound{Restrict: true, Allow: []string{"127.0.0.0/8"}})
	pay(t, srv, hooks)
	if r := nextWebhook(t, got); r.Status != http.StatusOK || len(recv.deliveries()) != 1 {
		t.Errorf("allowed webhook: status %d, deliveries %v", r.Status, recv.deliveries())
	}
}

func TestOutbound_Proxy(t *testing.T) {
	t.Parallel()

	target, seen := backend(t)
	for _, tc := range []struct {
		out    server.Outbound
		status int
	}{
		{server.Outbound{Restrict: true, Setting: "--allow-outbound"}, http.StatusBadGateway},
		{server.Outbound{Restrict: true, Allow: []string{target.Hostname()}}, http.StatusAccepted},
		{server.Outbound{}, http.StatusAccepted},
	} {
		h, err := server.New(proxyProject(), server.Options{Proxy: target, Outbound: tc.out})
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), "GET", "/nowhere", nil))
		body, _ := io.ReadAll(rec.Body)
		if rec.Code != tc.status {
			t.Errorf("%+v: status %d, want %d: %s", tc.out, rec.Code, tc.status, body)
		}
		if tc.status == http.StatusBadGateway && !strings.Contains(string(body), "outbound connection refused") {
			t.Errorf("refused proxy doesn't say why: %s", body)
		}
	}
	seen.mu.Lock()
	defer seen.mu.Unlock()
	if len(seen.requests) != 2 {
		t.Errorf("backend got %d requests, want 2 (the refused one never arrives)", len(seen.requests))
	}
}
