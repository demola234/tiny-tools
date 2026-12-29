package server_test

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
	"github.com/demola234/tiny-tools/mock_machina/internal/seed"
	"github.com/demola234/tiny-tools/mock_machina/internal/server"
)

func limitedProject(rl *model.RateLimit) *model.Project {
	return &model.Project{Routes: []*model.Route{{
		ID: "products.list", Method: model.MethodGet, Path: "/products", Active: "ok", RateLimit: rl,
		States: model.States{
			{Name: "ok", State: &model.State{Body: jsonBody(`[]`)}},
			{Name: "slow_down", State: &model.State{Status: 429, Body: jsonBody(`{"error":"slow down"}`)}},
		},
	}}}
}

type rateCall struct {
	addr, token, state string
	code               int
	body               string
	remaining, retry   string
}

func TestRateLimit(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		rl    *model.RateLimit
		calls []rateCall
	}{
		{"per client", &model.RateLimit{Limit: 2, Per: time.Minute, By: model.RateByClient}, []rateCall{
			{addr: "10.0.0.1", code: 200, body: `[]`, remaining: "1"},
			{addr: "10.0.0.1", code: 200, body: `[]`, remaining: "0"},
			{addr: "10.0.0.1", code: 429, body: `{"error":"rate_limited","message":"over 2 requests per 1m0s; wait for Retry-After"}` + "\n", remaining: "0", retry: "60"},
			{addr: "10.0.0.2", code: 200, body: `[]`, remaining: "1"},
			{addr: "10.0.0.1", state: "ok", code: 200, body: `[]`},
		}},
		{"by token", &model.RateLimit{Limit: 1, Per: time.Minute, By: model.RateByToken}, []rateCall{
			{addr: "10.0.0.1", token: "Bearer a", code: 200, body: `[]`},
			{addr: "10.0.0.2", token: "Bearer a", code: 429, body: `{"error":"rate_limited","message":"over 1 requests per 1m0s; wait for Retry-After"}` + "\n", retry: "60"},
			{addr: "10.0.0.1", token: "Bearer b", code: 200, body: `[]`},
		}},
		{"everyone, with a state", &model.RateLimit{Limit: 1, Per: time.Minute, By: model.RateByAll, State: "slow_down"}, []rateCall{
			{addr: "10.0.0.1", code: 200, body: `[]`},
			{addr: "10.0.0.2", code: 429, body: `{"error":"slow down"}`, retry: "60"},
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			clk := &stepClock{now: time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)}
			var reasons []server.Reason
			h, err := server.New(limitedProject(tc.rl), server.Options{Clock: clk, Seed: seed.New(1), Report: func(r server.Request) { reasons = append(reasons, r.Reason) }})
			if err != nil {
				t.Fatal(err)
			}
			for i, c := range tc.calls {
				req := httptest.NewRequestWithContext(t.Context(), "GET", "/products", nil)
				req.RemoteAddr = c.addr + ":5000"
				if c.token != "" {
					req.Header.Set("Authorization", c.token)
				}
				if c.state != "" {
					req.Header.Set("X-Mock-State", c.state)
				}
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				checkRateCall(t, i+1, rec, c, reasons[len(reasons)-1])
			}
		})
	}
}

func TestRateLimit_WindowAndReset(t *testing.T) {
	t.Parallel()

	clk := &stepClock{now: time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)}
	mem := server.NewMemory()
	h, err := server.New(limitedProject(&model.RateLimit{Limit: 1, Per: time.Minute, By: model.RateByAll}), server.Options{Clock: clk, Memory: mem, Seed: seed.New(1)})
	if err != nil {
		t.Fatal(err)
	}
	get := func() (int, string) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), "GET", "/products", nil))
		return rec.Code, rec.Header().Get("X-RateLimit-Reset")
	}
	steps := []struct {
		advance   time.Duration
		reset     bool
		code      int
		resetSecs string
	}{
		{0, false, 200, "60"},
		{20 * time.Second, false, 429, "40"},
		{40 * time.Second, false, 200, "60"},
		{0, false, 429, "60"},
		{0, true, 200, "60"},
	}
	for i, s := range steps {
		clk.advance(s.advance)
		if s.reset {
			mem.Reset()
		}
		if code, secs := get(); code != s.code || secs != s.resetSecs {
			t.Errorf("step %d = %d reset %s, want %d reset %s", i+1, code, secs, s.code, s.resetSecs)
		}
	}
}

func checkRateCall(t *testing.T, n int, rec *httptest.ResponseRecorder, c rateCall, reason server.Reason) {
	t.Helper()
	if rec.Code != c.code || rec.Body.String() != c.body {
		t.Errorf("call %d = %d %s, want %d %s", n, rec.Code, rec.Body, c.code, c.body)
	}
	if c.remaining != "" && rec.Header().Get("X-RateLimit-Remaining") != c.remaining {
		t.Errorf("call %d remaining = %q, want %q", n, rec.Header().Get("X-RateLimit-Remaining"), c.remaining)
	}
	if c.retry != rec.Header().Get("Retry-After") {
		t.Errorf("call %d Retry-After = %q, want %q", n, rec.Header().Get("Retry-After"), c.retry)
	}
	if c.code == 429 && reason != server.ReasonRateLimit {
		t.Errorf("call %d reason = %q", n, reason)
	}
}
