package server_test

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
	"github.com/demola234/tiny-tools/mock_machina/internal/seed"
	"github.com/demola234/tiny-tools/mock_machina/internal/server"
)

type netCall struct {
	code   int
	slept  time.Duration
	report server.Request
}

func getWithNetwork(t *testing.T, p *model.Project, opts server.Options, header map[string]string) netCall {
	t.Helper()
	clk := &sleepClock{}
	var last server.Request
	opts.Clock, opts.Report = clk, func(r server.Request) { last = r }
	opts.Seed = seed.New(1)
	h, err := server.New(p, opts)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequestWithContext(t.Context(), "GET", "/users/u_1", nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return netCall{code: rec.Code, slept: clk.total(), report: last}
}

func TestNetwork_Profiles(t *testing.T) {
	t.Parallel()

	big := usersProject()
	st, _ := big.Routes[0].States.Get("found")
	st.Body = jsonBody(`{"data":"` + strings.Repeat("x", 99_990) + `"}`)

	normal := getWithNetwork(t, big, server.Options{}, nil)
	if normal.slept != 0 || normal.code != 200 {
		t.Errorf("normal: slept %v, %d", normal.slept, normal.code)
	}
	slow := getWithNetwork(t, big, server.Options{}, map[string]string{"X-Mock-Network": "slow"})
	if slow.code != 200 || slow.slept < 200*time.Millisecond+1900*time.Millisecond || slow.slept > 600*time.Millisecond+2100*time.Millisecond || slow.report.Network != model.NetworkSlow {
		t.Errorf("slow 100 KB: slept %v, %d, %q; want 400ms±200ms plus about 2s at 50KB/s", slow.slept, slow.code, slow.report.Network)
	}
	offline := getWithNetwork(t, usersProject(), server.Options{}, map[string]string{"X-Mock-Network": "offline"})
	if offline.report.Problem != server.ProblemNetworkDropped {
		t.Errorf("offline: %+v", offline.report)
	}
	bad := getWithNetwork(t, usersProject(), server.Options{}, map[string]string{"X-Mock-Network": "3g"})
	if bad.code != 400 || bad.report.Problem != server.ProblemUnknownNetwork {
		t.Errorf("unknown profile: %d %+v", bad.code, bad.report)
	}
}

func TestNetwork_FlakyIsSeeded(t *testing.T) {
	t.Parallel()

	run := func() (drops int, slept time.Duration) {
		clk := &sleepClock{}
		mem := server.NewMemory()
		mem.SetNetwork(model.NetworkFlaky)
		var reports []server.Request
		h, err := server.New(usersProject(), server.Options{Clock: clk, Memory: mem, Seed: seed.New(7), Report: func(r server.Request) { reports = append(reports, r) }})
		if err != nil {
			t.Fatal(err)
		}
		for range 200 {
			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), "GET", "/users/u_1", nil))
		}
		for _, r := range reports {
			if r.Problem == server.ProblemNetworkDropped {
				drops++
			}
		}
		return drops, clk.total()
	}
	drops, slept := run()
	if drops < 5 || drops > 40 {
		t.Errorf("flaky dropped %d of 200, want about 1 in 10", drops)
	}
	if slept > 200*1500*time.Millisecond {
		t.Errorf("flaky slept %v, over 1.5s a request", slept)
	}
	if d2, s2 := run(); d2 != drops || s2 != slept {
		t.Errorf("same seed gave %d drops and %v, then %d and %v", drops, slept, d2, s2)
	}
}

func TestNetwork_ScenarioAndProxy(t *testing.T) {
	t.Parallel()

	p := usersProject()
	p.Scenarios = []*model.Scenario{{Name: "bad-day", Network: model.NetworkOffline}}
	viaScenario := getWithNetwork(t, p, server.Options{}, map[string]string{"X-Mock-Scenario": "bad-day"})
	if viaScenario.report.Problem != server.ProblemNetworkDropped {
		t.Errorf("X-Mock-Scenario with an offline network: %+v", viaScenario.report)
	}
	headerWins := getWithNetwork(t, p, server.Options{}, map[string]string{"X-Mock-Scenario": "bad-day", "X-Mock-Network": "normal"})
	if headerWins.code != 200 {
		t.Errorf("X-Mock-Network normal should win over the scenario: %d %+v", headerWins.code, headerWins.report)
	}

	target, _ := backend(t)
	proxied := getWithNetwork(t, proxyProject(), server.Options{Proxy: target}, map[string]string{"X-Mock-Network": "slow"})
	if proxied.code != 202 || proxied.slept < 200*time.Millisecond {
		t.Errorf("a proxied answer on slow: %d, slept %v", proxied.code, proxied.slept)
	}
}

func TestNetwork_ResetAndScenarioApply(t *testing.T) {
	t.Parallel()

	mem := server.NewMemory()
	mem.SetNetwork(model.NetworkSlow)
	mem.Reset()
	if got := mem.Network(); got != model.NetworkNormal {
		t.Errorf("after reset: %q", got)
	}
	mem.ApplyScenario(&model.Scenario{Name: "x", Network: model.NetworkFlaky})
	if got := mem.Network(); got != model.NetworkFlaky {
		t.Errorf("after applying: %q", got)
	}
	mem.ApplyScenario(&model.Scenario{Name: "y"})
	if got := mem.Network(); got != model.NetworkNormal {
		t.Errorf("a scenario without a network leaves %q", got)
	}
}
