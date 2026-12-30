package server

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/demola234/tiny-tools/mock_machina/internal/clock"
	"github.com/demola234/tiny-tools/mock_machina/internal/model"
)

// Network profiles (Phase 11, P11-2). They apply in the route handlers only,
// so the dashboard and control API are never slowed or dropped.

const networkHeader = "X-Mock-Network"

const (
	slowBase   = 400 * time.Millisecond
	slowSpread = 200 * time.Millisecond
	slowSpeed  = 50_000
	flakyMax   = 1500 * time.Millisecond
	flakyDrops = 10 // one connection in this many is reset
)

// networkEffect is what a profile does to one request.
type networkEffect struct {
	profile model.Network
	delay   time.Duration
	reset   bool
	speed   int64
}

// networkFor picks the profile for a request: X-Mock-Network, then the
// network of the scenario X-Mock-Scenario names, then the mock-wide one. An
// unknown X-Mock-Network value is returned as bad.
func (o Options) networkFor(req *http.Request) (n model.Network, bad string) {
	if h := req.Header.Get(networkHeader); h != "" {
		if n := model.Network(h); n.Valid() {
			return n, ""
		}
		return "", h
	}
	if n := o.networks[req.Header.Get(scenarioHeader)]; n != "" {
		return n, ""
	}
	return o.Memory.Network(), ""
}

// effect works out, from the seed, what a profile does to this request.
func (o Options) effect(n model.Network, route string) networkEffect {
	e := networkEffect{profile: n}
	if n == model.NetworkNormal || n == "" {
		return e
	}
	random := o.Seed.Stream(route, "network", strconv.Itoa(o.Memory.tick(route+" network")))
	switch n {
	case model.NetworkSlow:
		e.delay = slowBase - slowSpread + time.Duration(random.Int64N(int64(2*slowSpread)+1))
		e.speed = slowSpeed
	case model.NetworkFlaky:
		e.delay = time.Duration(random.Int64N(int64(flakyMax) + 1))
		e.reset = random.IntN(flakyDrops) == 0
	case model.NetworkOffline:
		e.reset = true
	case model.NetworkNormal:
	}
	return e
}

// applyNetwork applies the request's profile before it's answered. It
// returns what the profile does, and false when it has answered or dropped
// the request itself.
func (o Options) applyNetwork(w http.ResponseWriter, req *http.Request, rt *model.Route, report func(Request)) (networkEffect, bool) {
	n, bad := o.networkFor(req)
	if bad != "" {
		names := make([]string, 0, len(model.Networks()))
		for _, x := range model.Networks() {
			names = append(names, string(x))
		}
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown_network", "network": bad, "valid": names, "hint": hint(bad, names)})
		report(Request{Method: req.Method, Path: req.URL.Path, Route: rt.ID, Status: http.StatusBadRequest, Problem: ProblemUnknownNetwork})
		return networkEffect{}, false
	}
	e := o.effect(n, rt.ID)
	if o.Clock.Sleep(req.Context(), e.delay) != nil {
		report(Request{Method: req.Method, Path: req.URL.Path, Route: rt.ID, Status: clientClosedRequest, Problem: ProblemClientLeft, Network: e.shown()})
		return networkEffect{}, false
	}
	if e.reset {
		hangUp(w, true)
		report(Request{Method: req.Method, Path: req.URL.Path, Route: rt.ID, Problem: ProblemNetworkDropped, Network: e.shown()})
		return networkEffect{}, false
	}
	return e, true
}

// shown is the profile to record on a request, "" for normal.
func (e networkEffect) shown() model.Network {
	if e.profile == model.NetworkNormal {
		return ""
	}
	return e.profile
}

// slowest is the lower of two speed caps, where 0 means no cap.
func slowest(a, b int64) int64 {
	switch {
	case a == 0:
		return b
	case b == 0:
		return a
	}
	return min(a, b)
}

// pacedWriter sends what's written at rate bytes a second, for proxied
// answers on a slow network.
type pacedWriter struct {
	http.ResponseWriter
	ctx  context.Context
	rate int64
	clk  clock.Clock
}

func (p *pacedWriter) Write(b []byte) (int, error) {
	written := 0
	piece := int(max(p.rate*int64(tick)/int64(time.Second), 1))
	for len(b) > 0 {
		n, err := p.ResponseWriter.Write(b[:min(piece, len(b))])
		written += n
		if err != nil {
			return written, err
		}
		_ = http.NewResponseController(p.ResponseWriter).Flush()
		b = b[n:]
		if err := p.clk.Sleep(p.ctx, time.Duration(int64(n)*int64(time.Second)/p.rate)); err != nil {
			return written, err
		}
	}
	return written, nil
}

// Unwrap lets http.ResponseController reach the connection underneath.
func (p *pacedWriter) Unwrap() http.ResponseWriter { return p.ResponseWriter }
