package control_test

import (
	"strings"
	"testing"

	"github.com/demola234/tiny-tools/mock_machina/internal/testkit"
)

func TestUICoverage_Pages(t *testing.T) {
	t.Parallel()

	f := newFixtureWith(t, "", map[string]string{"routes/users.yaml": uiRoutesYAML, "routes/cart.yaml": cartYAML})
	f.mockStatus(t)
	f.mem.Pin("users.list", "empty")
	f.mockStatus(t)
	for target, golden := range map[string]string{
		"/__mockmachina/ui/coverage":             "ui/coverage.html",
		"/__mockmachina/ui/coverage?filter=gaps": "ui/coverage-gaps.html",
	} {
		rec := f.raw(t, "GET", target, "", nil)
		if rec.Code != 200 {
			t.Errorf("GET %s = %d", target, rec.Code)
		}
		testkit.Golden(t, rec.Body.Bytes(), golden)
	}
}

func TestUICoverage_Actions(t *testing.T) {
	t.Parallel()

	f := newFixtureWith(t, "", map[string]string{"routes/users.yaml": uiRoutesYAML})
	f.mockStatus(t)

	rec := f.raw(t, "POST", "/__mockmachina/ui/coverage/pin", "route=users.get&state=missing", htmx)
	if pinned, _ := f.mem.Pinned("users.get"); rec.Code != 200 || pinned != "missing" {
		t.Fatalf("pin from coverage = %d, pinned %q", rec.Code, pinned)
	}
	if !strings.Contains(rec.Body.String(), "users.get is pinned to missing") {
		t.Errorf("pin notice missing:\n%s", rec.Body)
	}
	testkit.Golden(t, rec.Body.Bytes(), "ui/coverage-pinned.html")

	rec = f.raw(t, "POST", "/__mockmachina/ui/coverage/pin", "route=users.list&state=gone", htmx)
	if !strings.Contains(rec.Body.String(), `users.list has no state &#34;gone&#34;`) {
		t.Errorf("bad state not reported:\n%s", rec.Body)
	}

	// users.get sorts before users.list; found comes first in its file.
	rec = f.raw(t, "POST", "/__mockmachina/ui/coverage/next", "", htmx)
	if pinned, _ := f.mem.Pinned("users.get"); rec.Code != 200 || pinned != "found" {
		t.Errorf("next unseen = %d, pinned %q, want found", rec.Code, pinned)
	}
}

func TestCoverage_Next(t *testing.T) {
	t.Parallel()

	f := newFixture(t, "")
	code, got := f.call(t, "POST", "/__mockmachina/coverage/next", "", nil)
	if code != 200 || got["route"] != "users.list" || got["state"] != "full" {
		t.Fatalf("next = %d %v, want users.list full", code, got)
	}
	f.mockStatus(t)
	if _, got = f.call(t, "POST", "/__mockmachina/coverage/next", "", nil); got["state"] != "empty" {
		t.Fatalf("next after serving full = %v, want empty", got)
	}
	f.mockStatus(t)
	if code, got = f.call(t, "POST", "/__mockmachina/coverage/next", "", nil); code != 404 || got["error"] != "nothing_unseen" {
		t.Errorf("next when everything is served = %d %v", code, got)
	}
}

func TestUICoverage_Checklist(t *testing.T) {
	t.Parallel()

	f := newFixtureWith(t, "", map[string]string{"routes/users.yaml": usersYAML})
	f.mockStatus(t)
	body := f.raw(t, "GET", "/__mockmachina/ui/coverage", "", nil).Body.String()
	want := "<pre data-copy><code>## States not seen yet: MockMachina\n\n- [ ] GET /users: empty\n</code></pre>"
	if !strings.Contains(body, want) {
		t.Errorf("checklist missing %q in:\n%s", want, body)
	}
	f.mem.Pin("users.list", "empty")
	f.mockStatus(t)
	if body = f.raw(t, "GET", "/__mockmachina/ui/coverage", "", nil).Body.String(); strings.Contains(body, "QA checklist") {
		t.Error("checklist shown when every state has been served")
	}
}
