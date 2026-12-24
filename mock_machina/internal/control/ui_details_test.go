package control_test

import (
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/demola234/tiny-tools/mock_machina/internal/config"
	"github.com/demola234/tiny-tools/mock_machina/internal/model"
)

func TestUIDetails(t *testing.T) {
	t.Parallel()

	f, file := editFixture(t)
	body := f.raw(t, "GET", "/__mockmachina/ui/routes/users.list/details", "", nil).Body.String()
	m := hashInput.FindStringSubmatch(body)
	if m == nil || !strings.Contains(body, `<option selected>full</option>`) {
		t.Fatalf("details form:\n%s", body)
	}
	form := url.Values{"hash": {m[1]}, "summary": {"List users"}, "status": {"agreed"}, "active": {"full"}, "backend": {"@tunde"}, "frontend": {""}}
	if rec := f.raw(t, "POST", "/__mockmachina/ui/routes/users.list/details", form.Encode(), htmx); rec.Header().Get("HX-Trigger") != "editorDone" {
		t.Fatalf("details save:\n%s", rec.Body)
	}
	got := string(readBytes(t, file))
	want := strings.Replace(editYAML, "  active: full\n", "  active: full\n  summary: List users\n  status: agreed\n  owners: {backend: ['@tunde']}\n", 1)
	if got != want {
		t.Errorf("after details:\n%s\nwant:\n%s", got, want)
	}
	if page := f.raw(t, "GET", "/__mockmachina/ui/routes/users.list", "", nil).Body.String(); !strings.Contains(page, `hx-get="/__mockmachina/ui/routes/users.list/details"`) {
		t.Error("the pane has no Edit details button")
	}
}

func TestUIDelete(t *testing.T) {
	t.Parallel()

	f, file := editFixture(t)
	body := f.raw(t, "GET", "/__mockmachina/ui/routes/users.list/states/full/delete", "", nil).Body.String()
	m := hashInput.FindStringSubmatch(body)
	if m == nil || !strings.Contains(body, "full is the active state. Which one takes over?") {
		t.Fatalf("delete dialog:\n%s", body)
	}
	form := url.Values{"hash": {m[1]}, "active": {"empty"}}
	rec := f.raw(t, "POST", "/__mockmachina/ui/routes/users.list/states/full/delete", form.Encode(), htmx)
	if rec.Header().Get("HX-Redirect") != "/__mockmachina/ui/routes/users.list" {
		t.Fatalf("delete state:\n%s", rec.Body)
	}
	if got := string(readBytes(t, file)); got != "# The users the app lists.\nlist:\n  route: GET /users\n  active: empty\n  states:\n    empty: { status: 204 }\n" {
		t.Errorf("after deleting full:\n%q", got)
	}
	f.api.Swap(mustLoad(t, f.dir))
	if body := f.raw(t, "GET", "/__mockmachina/ui/routes/users.list/states/empty/delete", "", nil).Body.String(); !strings.Contains(body, "only state of users.list") {
		t.Errorf("deleting the last state is offered:\n%s", body)
	}
	if code, got := f.call(t, "DELETE", "/__mockmachina/routes/users.list/states/empty", "", nil); code != 400 || !strings.Contains(got["detail"].(string), "only state") {
		t.Errorf("DELETE last state = %d %v", code, got)
	}
	rec = f.raw(t, "POST", "/__mockmachina/ui/routes/users.list/delete", "", htmx)
	if rec.Header().Get("HX-Redirect") != "/__mockmachina/ui/routes" {
		t.Fatalf("delete route:\n%s", rec.Body)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("a file left with no routes wasn't removed: %v", err)
	}
}

func TestDetails_JSON(t *testing.T) {
	t.Parallel()

	f, file := editFixture(t)
	if code, got := f.call(t, "PATCH", "/__mockmachina/routes/users.list", `{"status": "implemented", "owners": {"frontend": ["@ada"]}}`, nil); code != 200 || got["hash"] == "" {
		t.Errorf("PATCH route = %d %v", code, got)
	}
	if !strings.Contains(string(readBytes(t, file)), "  status: implemented\n  owners: {frontend: ['@ada']}\n") {
		t.Errorf("file:\n%s", readBytes(t, file))
	}
	if code, got := f.call(t, "PATCH", "/__mockmachina/routes/users.list", `{"active": "nope"}`, nil); code != 400 {
		t.Errorf("bad active = %d %v", code, got)
	}
	if code, _ := f.call(t, "DELETE", "/__mockmachina/routes/users.list/states/empty", "", nil); code != 200 {
		t.Errorf("DELETE state = %d", code)
	}
	if code, _ := f.call(t, "DELETE", "/__mockmachina/routes/users.list?hash=stale", "", nil); code != 409 {
		t.Errorf("DELETE route with a stale hash = %d", code)
	}
	if code, _ := f.call(t, "DELETE", "/__mockmachina/routes/users.list", "", nil); code != 200 {
		t.Errorf("DELETE route = %d", code)
	}
}

func mustLoad(t *testing.T, dir string) *model.Project {
	t.Helper()
	p, probs, err := config.Load(dir)
	if err != nil || len(probs) > 0 {
		t.Fatalf("load: %v %v", probs, err)
	}
	return p
}
