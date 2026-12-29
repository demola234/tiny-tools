package server

import (
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
)

// Per-route rate limits (P10b-3): a fixed window per caller, counted on the
// mock's clock and kept in Memory, so Reset clears the counters.

type window struct {
	start time.Time
	count int
}

// rateKey names one caller's counter on one route.
type rateKey struct{ route, caller string }

// take counts one request in the caller's window, reporting how many are
// left and when the window ends; ok is false when the limit is used up.
func (m *Memory) take(key rateKey, rl *model.RateLimit, now time.Time) (left int, reset time.Time, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w := m.windows[key]
	if w == nil || !now.Before(w.start.Add(rl.Per)) {
		w = &window{start: now}
		m.windows[key] = w
	}
	reset = w.start.Add(rl.Per)
	if w.count >= rl.Limit {
		return 0, reset, false
	}
	w.count++
	return rl.Limit - w.count, reset, true
}

// forced reports whether the request named its state, or a pin or scenario
// did: those skip the limit, so the limited state itself can be forced.
func forced(r Reason) bool {
	return r == ReasonHeader || r == ReasonQuery || r == ReasonControl || r == ReasonScenario
}

// caller is who shares a counter, by the route's by.
func (x *exchange) caller(by model.RateScope) string {
	switch by {
	case model.RateByAll:
		return ""
	case model.RateByToken:
		if token := strings.TrimSpace(x.req.Header.Get("Authorization")); token != "" {
			return "token " + token
		}
	case model.RateByClient:
	}
	return "client " + x.opts.client(x.req)
}

// limited counts the request against the route's limit and sets the
// X-RateLimit headers. Over the limit, it returns the state to answer with
// ("" for the built-in answer) and true.
func (x *exchange) limited(w http.ResponseWriter) (string, bool) {
	rl := x.rt.RateLimit
	now := x.opts.Clock.Now()
	left, reset, ok := x.opts.Memory.take(rateKey{x.rt.ID, x.caller(rl.By)}, rl, now)
	wait := strconv.Itoa(int(math.Ceil(reset.Sub(now).Seconds())))
	h := w.Header()
	h.Set("X-RateLimit-Limit", strconv.Itoa(rl.Limit))
	h.Set("X-RateLimit-Remaining", strconv.Itoa(left))
	h.Set("X-RateLimit-Reset", wait)
	if ok {
		return "", false
	}
	h.Set("Retry-After", wait)
	return rl.State, true
}

func writeRateLimited(w http.ResponseWriter, rl *model.RateLimit) {
	writeJSON(w, http.StatusTooManyRequests, map[string]string{
		"error":   "rate_limited",
		"message": "over " + strconv.Itoa(rl.Limit) + " requests per " + rl.Per.String() + "; wait for Retry-After",
	})
}

func (o Options) client(req *http.Request) string {
	if o.Client != nil {
		return o.Client(req)
	}
	return remoteIP(req)
}

// choose picks the state to answer with, applying the route's rate limit to
// requests that didn't name a state. done is true when the request was
// answered with the built-in 429.
func (x *exchange) choose(w http.ResponseWriter) (name string, reason Reason, rule int, done bool) {
	name, reason, rule = pickState(x.rt, x.req, x.opts, x.call, x.facts)
	if x.rt.RateLimit == nil || forced(reason) {
		return name, reason, rule, false
	}
	state, over := x.limited(w)
	switch {
	case !over:
		return name, reason, rule, false
	case state != "":
		return state, ReasonRateLimit, 0, false
	}
	writeRateLimited(w, x.rt.RateLimit)
	x.report(Request{Method: x.req.Method, Path: x.req.URL.Path, Route: x.rt.ID, Reason: ReasonRateLimit, Status: http.StatusTooManyRequests})
	return "", "", 0, true
}
