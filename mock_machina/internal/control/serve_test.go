package control_test

import (
	"os"
	"path/filepath"
	"strings"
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

func TestServe_PaneAndMakeDefault(t *testing.T) {
	t.Parallel()

	f := newFixtureWith(t, "", map[string]string{"routes/users.yaml": editYAML, "config.yaml": "version: 1\nproxy: http://backend.example\n"})
	hx := map[string]string{"HX-Request": "true", "Content-Type": "application/x-www-form-urlencoded"}
	page := f.raw(t, "POST", "/__mockmachina/ui/routes/users.list/serve", "serve=proxy", hx).Body.String()
	if !strings.Contains(page, `value="proxy" aria-pressed="true"`) || !strings.Contains(page, "Make proxy the default") || !strings.Contains(page, "Requests go to http://backend.example") {
		t.Fatalf("pane after the toggle:\n%s", page)
	}
	f.raw(t, "POST", "/__mockmachina/ui/routes/users.list/serve/default", "", hx)
	data, _ := os.ReadFile(filepath.Join(f.dir, "routes", "users.yaml"))
	if !strings.Contains(string(data), "\n  serve: proxy\n") {
		t.Errorf("file after Make default:\n%s", data)
	}
	if code, got := f.call(t, "GET", "/__mockmachina/routes/users.list", "", nil); code != 200 || got["serve"].(map[string]any)["override"] != nil {
		t.Errorf("the override wasn't cleared: %v", got)
	}

	noBackend := newFixtureWith(t, "", map[string]string{"routes/users.yaml": editYAML})
	page = noBackend.raw(t, "GET", "/__mockmachina/ui/routes/users.list", "", nil).Body.String()
	if !strings.Contains(page, `value="proxy" aria-pressed="false" disabled`) || !strings.Contains(page, "set proxy in config.yaml or start with --proxy") {
		t.Errorf("pane without a backend:\n%s", page)
	}
}
