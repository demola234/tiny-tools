package control_test

import (
	"testing"
)

func TestServe_Toggle(t *testing.T) {
	t.Parallel()

	f := newFixtureWith(t, "", map[string]string{"routes/users.yaml": editYAML})
	if code, got := f.call(t, "PUT", "/__mockmachina/routes/users.list/serve", `{"serve": "proxy"}`, nil); code != 409 || got["error"] != "no_backend" {
		t.Errorf("without a backend = %d %v", code, got)
	}
	if code, got := f.call(t, "PUT", "/__mockmachina/routes/users.list/serve", `{"serve": "real"}`, nil); code != 400 || got["error"] != "bad_serve" {
		t.Errorf("a bad mode = %d %v", code, got)
	}
	if code, got := f.call(t, "PUT", "/__mockmachina/routes/users.list/serve", `{"serve": "mock"}`, nil); code != 200 || got["serve"].(map[string]any)["override"] != "mock" {
		t.Errorf("mock = %d %v", code, got)
	}
	if code, got := f.call(t, "DELETE", "/__mockmachina/routes/users.list/serve", "", nil); code != 200 || got["serve"].(map[string]any)["override"] != nil {
		t.Errorf("clear = %d %v", code, got)
	}

	withBackend := newFixtureWith(t, "", map[string]string{"routes/users.yaml": editYAML, "config.yaml": "version: 1\nproxy: http://backend.example\n"})
	code, got := withBackend.call(t, "PUT", "/__mockmachina/routes/users.list/serve", `{"serve": "proxy"}`, nil)
	serve, _ := got["serve"].(map[string]any)
	if code != 200 || serve["override"] != "proxy" || serve["backend"] != true {
		t.Errorf("with a backend = %d %v", code, got)
	}
}
