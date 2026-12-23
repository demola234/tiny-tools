package control_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/demola234/tiny-tools/mock_machina/internal/testkit"
)

func scenarioFixture(t *testing.T) fixture {
	t.Helper()
	return newFixtureWith(t, "", map[string]string{
		"routes/users.yaml":        uiRoutesYAML,
		"scenarios/new-user.yaml":  "title: New user\ndescription: Just signed up, nothing yet.\nstates:\n  users.list: empty\n",
		"scenarios/lost-user.yaml": "states:\n  users.get: missing\n  users.list: full\n",
	})
}

func TestUIScenarios_Page(t *testing.T) {
	t.Parallel()

	f := scenarioFixture(t)
	rec := f.raw(t, "POST", "/__mockmachina/ui/scenarios/new-user/apply", "", htmx)
	if rec.Code != 200 || f.mem.Applied() != "new-user" {
		t.Fatalf("apply = %d, applied %q: %s", rec.Code, f.mem.Applied(), rec.Body)
	}
	if got, _ := f.mem.Pinned("users.list"); got != "empty" {
		t.Errorf("users.list pinned to %q, want empty", got)
	}
	testkit.Golden(t, rec.Body.Bytes(), "ui/scenarios.html")

	rec = f.raw(t, "POST", "/__mockmachina/ui/scenarios/new-usr/apply", "", htmx)
	if !strings.Contains(rec.Body.String(), "no scenario &#34;new-usr&#34; (did you mean &#34;new-user&#34;?)") {
		t.Errorf("unknown scenario didn't explain itself:\n%s", rec.Body)
	}
}

func TestUIScenarios_None(t *testing.T) {
	t.Parallel()

	rec := newFixture(t, "").raw(t, "GET", "/__mockmachina/ui/scenarios", "", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "No scenarios yet") {
		t.Errorf("no scenarios = %d", rec.Code)
	}
}

func TestUIScenarios_Save(t *testing.T) {
	t.Parallel()

	f := scenarioFixture(t)
	body := f.raw(t, "GET", "/__mockmachina/ui/scenarios", "", nil).Body.String()
	if !strings.Contains(body, "Pin a state on each route") || strings.Contains(body, `hx-post="/__mockmachina/ui/scenarios"`) {
		t.Error("save form shown with nothing pinned")
	}

	f.mem.Pin("users.list", "empty")
	f.mem.Pin("users.get", "missing")
	rec := f.raw(t, "POST", "/__mockmachina/ui/scenarios", "name=nobody-home&title=Nobody+home", htmx)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Saved 2 routes to scenarios/nobody-home.yaml") {
		t.Fatalf("save = %d:\n%s", rec.Code, rec.Body)
	}
	data, err := os.ReadFile(filepath.Join(f.dir, "scenarios", "nobody-home.yaml"))
	if err != nil || !strings.HasSuffix(string(data), "title: Nobody home\nstates:\n  users.get: missing\n  users.list: empty\n") {
		t.Errorf("saved file %v:\n%s", err, data)
	}

	rec = f.raw(t, "POST", "/__mockmachina/ui/scenarios", "name=new-user&title=Again", htmx)
	body = rec.Body.String()
	if !strings.Contains(body, "scenarios/new-user.yaml already exists") || !strings.Contains(body, `value="Again"`) {
		t.Errorf("taken name not refused, or the form lost what was typed:\n%s", body)
	}
}

func TestScenarios_SaveJSON(t *testing.T) {
	t.Parallel()

	f := scenarioFixture(t)
	if code, got := f.call(t, "POST", "/__mockmachina/scenarios", `{"name":"empty-list"}`, nil); code != 400 || got["error"] != "no_pins" {
		t.Errorf("no pins = %d %v", code, got)
	}
	f.mem.Pin("users.list", "empty")
	code, got := f.call(t, "POST", "/__mockmachina/scenarios", `{"name":"empty-list","title":"Empty list"}`, nil)
	if code != 201 || got["file"] != "scenarios/empty-list.yaml" || got["states"] != float64(1) {
		t.Errorf("save = %d %v", code, got)
	}
	for body, want := range map[string]string{
		`{"name":"empty-list"}`: "exists",
		`{"name":"Empty List"}`: "bad_name",
		`{"title":"no name"}`:   "bad_request",
	} {
		if _, got := f.call(t, "POST", "/__mockmachina/scenarios", body, nil); got["error"] != want {
			t.Errorf("%s: error %v, want %s", body, got["error"], want)
		}
	}
}
