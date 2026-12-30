package control_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNetwork_Endpoints(t *testing.T) {
	t.Parallel()

	f := newFixtureWith(t, "", map[string]string{"routes/users.yaml": editYAML, "scenarios/bad-day.yaml": "network: flaky\n"})
	if code, got := f.call(t, "GET", "/__mockmachina/network", "", nil); code != 200 || got["network"] != "normal" || len(got["profiles"].([]any)) != 4 {
		t.Errorf("GET = %d %v", code, got)
	}
	if code, got := f.call(t, "PUT", "/__mockmachina/network", `{"network": "slow"}`, nil); code != 200 || got["network"] != "slow" {
		t.Errorf("PUT slow = %d %v", code, got)
	}
	if code, got := f.call(t, "PUT", "/__mockmachina/network", `{"network": "3g"}`, nil); code != 400 || got["error"] != "unknown_network" {
		t.Errorf("PUT 3g = %d %v", code, got)
	}
	if code, _ := f.call(t, "POST", "/__mockmachina/scenarios/bad-day/apply", "", nil); code != 200 {
		t.Fatalf("apply = %d", code)
	}
	if _, got := f.call(t, "GET", "/__mockmachina/network", "", nil); got["network"] != "flaky" {
		t.Errorf("after applying bad-day: %v", got)
	}
	f.call(t, "POST", "/__mockmachina/reset", "", nil)
	if _, got := f.call(t, "GET", "/__mockmachina/network", "", nil); got["network"] != "normal" {
		t.Errorf("after reset: %v", got)
	}
}

func TestNetwork_SelectorAndSavedScenario(t *testing.T) {
	t.Parallel()

	f := newFixtureWith(t, "", map[string]string{"routes/users.yaml": editYAML})
	rec := f.raw(t, "POST", "/__mockmachina/ui/network", "network=slow", map[string]string{"HX-Request": "true", "Content-Type": "application/x-www-form-urlencoded"})
	if rec.Code != 204 || !strings.Contains(rec.Header().Get("HX-Trigger"), "Slow 3G") {
		t.Errorf("selector = %d %q", rec.Code, rec.Header().Get("HX-Trigger"))
	}
	if page := f.raw(t, "GET", "/__mockmachina/ui/routes", "", nil).Body.String(); !strings.Contains(page, `<option value="slow" selected>Slow 3G</option>`) {
		t.Error("the top bar doesn't show slow selected")
	}
	if code, got := f.call(t, "POST", "/__mockmachina/scenarios", `{"name": "slow-day"}`, nil); code != 201 {
		t.Fatalf("saving a network-only scenario = %d %v", code, got)
	}
	data, err := os.ReadFile(filepath.Join(f.dir, "scenarios", "slow-day.yaml"))
	if err != nil || !strings.HasSuffix(string(data), "network: slow\n") || strings.Contains(string(data), "states:") {
		t.Errorf("saved scenario = %v:\n%s", err, data)
	}
}
