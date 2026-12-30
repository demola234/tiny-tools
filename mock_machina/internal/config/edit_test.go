package config_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/demola234/tiny-tools/mock_machina/internal/config"
	"github.com/demola234/tiny-tools/mock_machina/internal/model"
	"github.com/demola234/tiny-tools/mock_machina/internal/testkit"
)

// editRoutes has the things an editor must not disturb: comments, blank
// lines, one-line states, a body file and a fault with options.
const editRoutes = `# Users, as the app sees them.
list:
  route: GET /users
  summary: List users
  active: full   # the happy path
  states:
    # Two users.
    full:
      status: 200
      body: [{ id: 1 }, { id: 2 }]

    empty: { status: 204 }
    slow:
      latency: 2s
      fault: { type: reset, rate: 0.5, after: 100ms }
    draft:
      generated: true
      status: 418
    big:
      body: list.big.json

ping: { route: GET /ping, states: { ok: {} } }
`

func editProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{
		"routes/users.yaml":          editRoutes,
		"routes/users/list.big.json": "[1, 2, 3]\n",
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, probs, err := config.Load(dir); err != nil || len(probs) > 0 {
		t.Fatalf("fixture doesn't load: %v %v", probs, err)
	}
	return dir
}

func routesFile(t *testing.T, dir string) string {
	t.Helper()
	return string(readFile(t, filepath.Join(dir, "routes", "users.yaml")))
}

func TestEditState(t *testing.T) {
	t.Parallel()

	dir := editProject(t)
	steps := []struct {
		state string
		edit  config.StateEdit
	}{
		{"full", config.StateEdit{Status: new(201)}},
		{"full", config.StateEdit{Latency: new(120 * time.Millisecond), Jitter: new(30 * time.Millisecond)}},
		{"full", config.StateEdit{Headers: new(map[string]string{"Cache-Control": "no-store"})}},
		{"empty", config.StateEdit{Latency: new(time.Second)}},
		{"slow", config.StateEdit{Fault: new("timeout"), Latency: new(time.Duration(0))}},
		{"draft", config.StateEdit{Status: new(410), Body: new(json.RawMessage(`{"error":"gone"}`))}},
	}
	for _, s := range steps {
		if _, err := config.EditState(dir, "users.list", s.state, s.edit, config.EditOptions{}); err != nil {
			t.Fatalf("edit %s %+v: %v", s.state, s.edit, err)
		}
	}
	got := routesFile(t, dir)
	testkit.Golden(t, []byte(got), "edit/users-edited.yaml")
	for _, kept := range []string{
		"# Users, as the app sees them.\n",
		"  active: full   # the happy path\n",
		"    # Two users.\n",
		"      body: [{ id: 1 }, { id: 2 }]\n",
		"      headers: {Cache-Control: no-store}\n\n    empty:\n",
		"ping: { route: GET /ping, states: { ok: {} } }\n",
	} {
		if !strings.Contains(got, kept) {
			t.Errorf("an edit disturbed %q", kept)
		}
	}
	p, probs, err := config.Load(dir)
	if err != nil || len(probs) > 0 {
		t.Fatalf("edited project doesn't load: %v %v", probs, err)
	}
	r, _ := p.Route("users.list")
	slow, _ := r.States.Get("slow")
	if slow.Fault == nil || slow.Fault.Type != model.FaultTimeout || slow.Fault.Rate != 0.5 || slow.Fault.After != 100*time.Millisecond || slow.Latency != 0 {
		t.Errorf("slow = %+v, fault %+v; want timeout keeping rate and after, and no latency", slow, slow.Fault)
	}
	draft, _ := r.States.Get("draft")
	if draft.Generated {
		t.Error("an edited state is still marked generated")
	}
}

func TestEditState_BodyFile(t *testing.T) {
	t.Parallel()

	dir := editProject(t)
	before := routesFile(t, dir)
	ed, err := config.EditState(dir, "users.list", "big", config.StateEdit{Body: new(json.RawMessage(`[4,5]`))}, config.EditOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if ed.BodyFile != "routes/users/list.big.json" || routesFile(t, dir) != before {
		t.Errorf("body file edit: %+v; the routes file changed", ed)
	}
	if got := string(readFile(t, filepath.Join(dir, "routes", "users", "list.big.json"))); got != "[\n  4,\n  5\n]\n" {
		t.Errorf("body file = %q", got)
	}
}

func TestEditState_Refusals(t *testing.T) {
	t.Parallel()

	dir := editProject(t)
	before := routesFile(t, dir)
	hash := config.FileHash([]byte(before))

	if _, err := config.EditState(dir, "users.list", "full", config.StateEdit{Status: new(500)}, config.EditOptions{ExpectHash: "stale"}); !errors.Is(err, config.ErrStale) {
		t.Errorf("stale hash: %v", err)
	}
	var probs *config.EditError
	if _, err := config.EditState(dir, "users.list", "full", config.StateEdit{Latency: new(2 * time.Minute)}, config.EditOptions{ExpectHash: hash}); !errors.As(err, &probs) || !strings.Contains(err.Error(), "1m") {
		t.Errorf("edit that breaks the file: %v", err)
	}
	if _, err := config.EditState(dir, "users.ping", "ok", config.StateEdit{Status: new(500)}, config.EditOptions{}); err == nil || !strings.Contains(err.Error(), "several lines") {
		t.Errorf("one-line route: %v", err)
	}
	if _, err := config.EditState(dir, "users.list", "full", config.StateEdit{Status: new(999)}, config.EditOptions{}); err == nil {
		t.Error("status 999 accepted")
	}
	if _, err := config.EditState(dir, "users.list", "full", config.StateEdit{Fault: new("explode")}, config.EditOptions{}); err == nil {
		t.Error("an unknown fault accepted")
	}
	ed, err := config.EditState(dir, "users.list", "full", config.StateEdit{Status: new(202)}, config.EditOptions{ExpectHash: hash, DryRun: true})
	if err != nil || ed.Hash == hash {
		t.Errorf("dry run = %+v, %v", ed, err)
	}
	if routesFile(t, dir) != before {
		t.Error("a refused edit or a dry run changed the file")
	}
}

func TestEditRoute(t *testing.T) {
	t.Parallel()

	dir := editProject(t)
	edit := config.RouteEdit{
		Summary: new("List every user"),
		Status:  new("agreed"),
		Owners:  &model.Owners{Backend: []string{"@tunde"}, Frontend: []string{"@ada"}},
		Active:  new("empty"),
	}
	if _, err := config.EditRoute(dir, "users.list", edit, config.EditOptions{}); err != nil {
		t.Fatal(err)
	}
	got := routesFile(t, dir)
	testkit.Golden(t, []byte(got), "edit/users-route.yaml")
	p, probs, err := config.Load(dir)
	if err != nil || len(probs) > 0 {
		t.Fatalf("doesn't load: %v %v", probs, err)
	}
	r, _ := p.Route("users.list")
	if r.Summary != "List every user" || r.Status != model.StatusAgreed || r.Active != "empty" || len(r.Owners.Frontend) != 1 {
		t.Errorf("route = %+v", r)
	}
	if _, err := config.EditRoute(dir, "users.list", config.RouteEdit{Status: new("shipped")}, config.EditOptions{}); err == nil {
		t.Error("an unknown status accepted")
	}
	if _, err := config.EditRoute(dir, "users.list", config.RouteEdit{Summary: new("")}, config.EditOptions{}); err != nil || strings.Contains(routesFile(t, dir), "summary:") {
		t.Errorf("clearing the summary: %v", err)
	}
}

func TestDeleteStateAndRoute(t *testing.T) {
	t.Parallel()

	dir := editProject(t)
	if _, err := config.DeleteState(dir, "users.list", "full", "", config.EditOptions{}); err == nil || !strings.Contains(err.Error(), "which state becomes active") {
		t.Errorf("deleting the active state without a successor: %v", err)
	}
	if _, err := config.DeleteState(dir, "users.list", "full", "empty", config.EditOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := config.DeleteState(dir, "users.list", "draft", "", config.EditOptions{}); err != nil {
		t.Fatal(err)
	}
	got := routesFile(t, dir)
	testkit.Golden(t, []byte(got), "edit/users-deleted.yaml")
	// The comment above full described it, so it went too.
	if strings.Contains(got, "full:") || !strings.Contains(got, "  active: empty") || strings.Contains(got, "# Two users.") {
		t.Errorf("after deleting full and draft:\n%s", got)
	}

	if _, err := config.DeleteRoute(dir, "users.list", config.EditOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := routesFile(t, dir); got != "# Users, as the app sees them.\n\nping: { route: GET /ping, states: { ok: {} } }\n" {
		t.Errorf("after deleting the route:\n%q", got)
	}
}

func TestDeleteState_LastOneStays(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "routes"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "routes", "health.yaml"), []byte("get:\n  route: GET /health\n  states:\n    ok:\n      status: 200\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := config.DeleteState(dir, "health.get", "ok", "", config.EditOptions{}); err == nil || !strings.Contains(err.Error(), "only state") {
		t.Errorf("deleting the last state: %v", err)
	}
}

func TestEditState_CRLF(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "routes"), 0o750); err != nil {
		t.Fatal(err)
	}
	src := "get:\r\n  route: GET /health\r\n  states:\r\n    ok:\r\n      status: 200\r\n"
	if err := os.WriteFile(filepath.Join(dir, "routes", "health.yaml"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := config.EditState(dir, "health.get", "ok", config.StateEdit{Latency: new(time.Second)}, config.EditOptions{}); err != nil {
		t.Fatal(err)
	}
	got := string(readFile(t, filepath.Join(dir, "routes", "health.yaml")))
	if got != src+"      latency: 1s\r\n" {
		t.Errorf("CRLF file after an edit: %q", got)
	}
}

func TestDeleteRoute_KeepsScenariosWhole(t *testing.T) {
	t.Parallel()

	dir := editProject(t)
	if err := os.MkdirAll(filepath.Join(dir, "scenarios"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "scenarios", "nobody.yaml"), []byte("states:\n  users.list: empty\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := routesFile(t, dir)
	var bad *config.EditError
	if _, err := config.DeleteRoute(dir, "users.list", config.EditOptions{}); !errors.As(err, &bad) || bad.File != "scenarios/nobody.yaml" {
		t.Errorf("deleting a route a scenario names: %v", err)
	}
	if _, err := config.DeleteState(dir, "users.list", "empty", "", config.EditOptions{}); !errors.As(err, &bad) || bad.File != "scenarios/nobody.yaml" {
		t.Errorf("deleting a state a scenario names: %v", err)
	}
	if routesFile(t, dir) != before {
		t.Error("a refused delete changed the file")
	}
}
