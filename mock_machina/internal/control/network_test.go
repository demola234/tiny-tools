package control_test

import "testing"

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
