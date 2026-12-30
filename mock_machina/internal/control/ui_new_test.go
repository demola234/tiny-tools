package control_test

import (
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/demola234/tiny-tools/mock_machina/internal/testkit"
)

func TestUINew_Route(t *testing.T) {
	t.Parallel()

	f, _ := editFixture(t)
	rec := f.raw(t, "GET", "/__mockmachina/ui/new/route", "", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `hx-post="/__mockmachina/ui/new/route"`) {
		t.Fatalf("new route form = %d", rec.Code)
	}
	testkit.Golden(t, rec.Body.Bytes(), "ui/new-route.html")

	bad := url.Values{"method": {"GET"}, "path": {"users"}, "state": {"ok"}}
	if body := f.raw(t, "POST", "/__mockmachina/ui/new/route/check", bad.Encode(), htmx).Body.String(); !strings.Contains(body, "/") || strings.Contains(body, "Looks good") {
		t.Errorf("a path without a slash passed the check:\n%s", body)
	}

	form := url.Values{"method": {"POST"}, "path": {"/orders"}, "summary": {"Place an order"}, "state": {"placed"}, "status": {"201"}, "latency": {"300ms"}, "body": {`{"id": "o_1"}`}}
	rec = f.raw(t, "POST", "/__mockmachina/ui/new/route", form.Encode(), htmx)
	if rec.Header().Get("HX-Trigger") != "editorDone" {
		t.Fatalf("new route save:\n%s", rec.Body)
	}
	got := string(readBytes(t, filepath.Join(f.dir, "routes", "orders.yaml")))
	for _, want := range []string{"create:\n  route: POST /orders\n  summary: Place an order\n", "    placed:\n      status: 201\n      latency: 300ms\n      body: {id: o_1}\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("orders.yaml missing %q:\n%s", want, got)
		}
	}
	rec = f.raw(t, "POST", "/__mockmachina/ui/new/route", form.Encode(), htmx)
	if !strings.Contains(rec.Body.String(), "already defined") {
		t.Errorf("a duplicate route wasn't refused:\n%s", rec.Body)
	}
}

func TestUINew_State(t *testing.T) {
	t.Parallel()

	f, file := editFixture(t)
	body := f.raw(t, "GET", "/__mockmachina/ui/new/state?route=users.list", "", nil).Body.String()
	if !strings.Contains(body, `<option value="users.list" selected>GET /users · users.list</option>`) {
		t.Errorf("the route isn't picked:\n%s", body)
	}
	pane := f.raw(t, "GET", "/__mockmachina/ui/routes/users.list", "", nil).Body.String()
	if !strings.Contains(pane, `hx-get="/__mockmachina/ui/new/state?route=users.list"`) {
		t.Error("the pane has no New state button")
	}
	form := url.Values{"route": {"users.list"}, "state": {"slow"}, "latency": {"2s"}, "jitter": {"500ms"}, "fault": {"timeout"}}
	if rec := f.raw(t, "POST", "/__mockmachina/ui/new/state", form.Encode(), htmx); rec.Header().Get("HX-Trigger") != "editorDone" {
		t.Fatalf("new state save:\n%s", rec.Body)
	}
	if got := string(readBytes(t, file)); !strings.HasSuffix(got, "    empty: { status: 204 }\n    slow:\n      latency: {base: 2s, jitter: 500ms}\n      fault: {type: timeout}\n") {
		t.Errorf("users.yaml after a new state:\n%s", got)
	}
	form.Set("state", "Slow!")
	if body := f.raw(t, "POST", "/__mockmachina/ui/new/state/check", form.Encode(), htmx).Body.String(); !strings.Contains(body, "lowercase letters") {
		t.Errorf("a bad name passed the check:\n%s", body)
	}
}

func TestNew_JSON(t *testing.T) {
	t.Parallel()

	f, file := editFixture(t)
	code, got := f.call(t, "POST", "/__mockmachina/routes", `{"method":"GET","path":"/health","states":[{"name":"ok","body":{"up":true}}]}`, nil)
	if code != 201 || got["id"] != "health.list" || got["file"] != "routes/health.yaml" {
		t.Errorf("POST routes = %d %v", code, got)
	}
	code, got = f.call(t, "POST", "/__mockmachina/routes/users.list/states", `{"name":"teapot","status":418}`, nil)
	if code != 201 || got["file"] != "routes/users.yaml" {
		t.Errorf("POST states = %d %v", code, got)
	}
	if !strings.Contains(string(readBytes(t, file)), "    teapot:\n      status: 418\n") {
		t.Error("the new state isn't in the file")
	}
	if code, got := f.call(t, "POST", "/__mockmachina/routes/users.list/states?dry_run=1", `{"name":"dry","status":200}`, nil); code != 201 || strings.Contains(string(readBytes(t, file)), "dry:") {
		t.Errorf("dry run = %d %v, or it wrote", code, got)
	}
	if code, got := f.call(t, "POST", "/__mockmachina/routes/users.nope/states", `{"name":"x"}`, nil); code != 404 || got["error"] != "unknown_route" {
		t.Errorf("unknown route = %d %v", code, got)
	}
}
