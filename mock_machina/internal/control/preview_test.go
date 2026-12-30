package control_test

import (
	"strings"
	"testing"

	"github.com/demola234/tiny-tools/mock_machina/internal/server"
)

const templatedYAML = `get:
  route: GET /users/{id}
  examples: { id: u_7 }
  states:
    ok:
      set: { seen: true }
      body: { id: "{{ path.id }}", name: "{{ fake.person.name }}" }
    plain:
      body: { id: u_1 }
`

func TestPreview(t *testing.T) {
	t.Parallel()

	f := newFixtureWith(t, "", map[string]string{"routes/users.yaml": templatedYAML})
	code, got := f.call(t, "GET", "/__mockmachina/routes/users.get/states/ok/preview?seed=42&locale=en_NG", "", nil)
	if code != 200 || got["sample"] != "GET /users/u_7" || !strings.Contains(got["body"].(string), `"id": "u_7"`) || got["seed"] != float64(42) {
		t.Errorf("preview = %d %v", code, got)
	}
	if code, got := f.call(t, "GET", "/__mockmachina/routes/users.get/states/ok/preview?seed=x", "", nil); code != 400 || got["error"] != "bad_seed" {
		t.Errorf("bad seed = %d %v", code, got)
	}
	if _, got := f.call(t, "GET", "/__mockmachina/routes/users.get", "", nil); got["calls"] != nil {
		t.Errorf("a preview counted a call: %v", got)
	}
	if _, got := f.call(t, "GET", "/__mockmachina/coverage", "", nil); got["served"] != float64(0) {
		t.Errorf("a preview marked coverage: %v", got)
	}
	page := f.raw(t, "GET", "/__mockmachina/ui/routes/users.get?state=ok", "", nil).Body.String()
	if !strings.Contains(page, `<details class="preview">`) {
		t.Error("a templated state has no preview")
	}
	if page := f.raw(t, "GET", "/__mockmachina/ui/routes/users.get?state=plain", "", nil).Body.String(); strings.Contains(page, `<details class="preview">`) {
		t.Error("a plain state offers a preview")
	}
	frag := f.raw(t, "GET", "/__mockmachina/ui/routes/users.get/states/ok/preview?seed=7", "", nil).Body.String()
	if !strings.Contains(frag, "GET /users/u_7 · seed 7") || !strings.Contains(frag, "u_7") {
		t.Errorf("fragment:\n%s", frag)
	}
}

func TestRouteTraffic(t *testing.T) {
	t.Parallel()

	f := newFixtureWith(t, "", map[string]string{"routes/users.yaml": templatedYAML + "list:\n  route: GET /users\n  states:\n    ok: {}\n"})
	f.api.Publish(serverRequest("GET", "/users/u_1", "users.get", "ok"))
	f.api.Publish(serverRequest("GET", "/users", "users.list", "ok"))
	page := f.raw(t, "GET", "/__mockmachina/ui/routes/users.get", "", nil).Body.String()
	i := strings.Index(page, `data-route="users.get" data-cap="20">`)
	if i < 0 {
		t.Fatalf("no traffic list:\n%s", page)
	}
	list := page[i : strings.Index(page[i:], "</ol>")+i]
	if !strings.Contains(list, `<code class="path">/users/u_1</code>`) || strings.Contains(list, `<code class="path">/users</code>`) {
		t.Errorf("route traffic:\n%s", list)
	}
}

func serverRequest(method, path, route, state string) server.Request {
	return server.Request{Method: method, Path: path, Route: route, State: state, Status: 200}
}

func TestSessionsSection(t *testing.T) {
	t.Parallel()

	f := newFixtureWith(t, "", map[string]string{"routes/live.yaml": "room:\n  route: WS /chat/{room}\n  states:\n    open:\n      send: [hello]\n"})
	rec := f.raw(t, "GET", "/__mockmachina/sessions", "", nil)
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("GET sessions = %d %s", rec.Code, rec.Body)
	}
	page := f.raw(t, "GET", "/__mockmachina/ui/routes/live.room", "", nil).Body.String()
	if !strings.Contains(page, "Live sessions") || !strings.Contains(page, `hx-get="/__mockmachina/ui/routes/live.room/sessions" hx-trigger="every 2s"`) || !strings.Contains(page, "No open sessions.") {
		t.Errorf("stream pane:\n%s", page)
	}
}
