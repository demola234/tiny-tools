package control_test

import (
	"strings"
	"testing"

	"github.com/demola234/tiny-tools/mock_machina/internal/testkit"
)

func TestUIOverview_Busy(t *testing.T) {
	t.Parallel()

	f := newFixtureWith(t, "", map[string]string{
		"routes/users.yaml":       uiRoutesYAML,
		"routes/cart.yaml":        cartYAML,
		"scenarios/new-user.yaml": "title: New user\nstates: { users.list: empty }\n",
	})
	if code, _ := f.call(t, "POST", "/__mockmachina/scenarios/new-user/apply", "", nil); code != 200 {
		t.Fatalf("apply = %d", code)
	}
	f.mem.Pin("users.get", "missing")
	f.mockStatus(t)
	publishTraffic(f)
	rec := f.raw(t, "GET", "/__mockmachina/ui/", "", nil)
	if rec.Code != 200 {
		t.Fatalf("GET ui/ = %d", rec.Code)
	}
	testkit.Golden(t, rec.Body.Bytes(), "ui/overview-busy.html")
}

func TestUIOverview_ErrorsFilter(t *testing.T) {
	t.Parallel()

	f := newFixtureWith(t, "", map[string]string{"routes/users.yaml": uiRoutesYAML})
	publishTraffic(f)
	rec := f.raw(t, "GET", "/__mockmachina/ui/?filter=errors", "", nil)
	if rec.Code != 200 {
		t.Fatalf("GET ui/?filter=errors = %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "<code class=\"path\">/real</code>") || !strings.Contains(body, "<code class=\"path\">/nope</code>") {
		t.Errorf("errors filter kept the wrong rows:\n%s", body)
	}
	if !strings.Contains(body, `sse-connect="/__mockmachina/ui/events?filter=errors"`) {
		t.Error("live rows aren't filtered: the event stream has no filter")
	}
	testkit.Golden(t, rec.Body.Bytes(), "ui/overview-errors.html")
}

func TestUIOverview_ContractStatus(t *testing.T) {
	t.Parallel()

	f := newFixtureWith(t, "", map[string]string{"routes/users.yaml": `list:
  route: GET /users
  status: implemented
  states:
    full: { body: [] }
get:
  route: GET /users/{id}
  status: agreed
  states:
    found: { body: {} }
create:
  route: POST /users
  states:
    created: { status: 201 }
`})
	body := f.raw(t, "GET", "/__mockmachina/ui/", "", nil).Body.String()
	for _, want := range []string{
		`routes?status=draft"><span class="dot s-draft" aria-hidden="true"></span><span>Draft</span><span class="count">1</span>`,
		`routes?status=agreed"><span class="dot s-agreed" aria-hidden="true"></span><span>Agreed</span><span class="count">1</span>`,
		`routes?status=implemented"><span class="dot s-implemented" aria-hidden="true"></span><span>Implemented</span><span class="count">1</span>`,
		`<span>Deprecated</span><span class="count">0</span>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("overview missing %q", want)
		}
	}
	body = f.raw(t, "GET", "/__mockmachina/ui/routes?status=draft", "", nil).Body.String()
	if !strings.Contains(body, "routes/users.create") || strings.Contains(body, "routes/users.list\"") {
		t.Errorf("status filter on routes didn't keep only drafts:\n%s", body)
	}
}
