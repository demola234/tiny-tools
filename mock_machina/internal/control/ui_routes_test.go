package control_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/demola234/tiny-tools/mock_machina/internal/testkit"
)

const uiRoutesYAML = `list:
  route: GET /users
  summary: List users
  active: full
  states:
    full:
      body: [{ id: 1 }]
    empty:
      status: 204
get:
  route: GET /users/{id}
  mode: rules
  rules:
    - when: { path.id: u_404 }
      state: missing
  states:
    found:
      headers: { Cache-Control: no-store }
      latency: 120ms
      body: { id: u_1 }
    missing:
      status: 404
`

func uiFixture(t *testing.T) fixture {
	t.Helper()
	return newFixtureWith(t, "", map[string]string{"routes/users.yaml": uiRoutesYAML, "routes/cart.yaml": cartYAML})
}

var htmx = map[string]string{"HX-Request": "true", "Content-Type": "application/x-www-form-urlencoded"}

func TestUIRoutes_Pages(t *testing.T) {
	t.Parallel()

	f := uiFixture(t)
	for target, golden := range map[string]string{
		"/__mockmachina/ui/routes":               "ui/routes.html",
		"/__mockmachina/ui/routes?q=cart":        "ui/routes-filtered.html",
		"/__mockmachina/ui/routes?protocol=CRUD": "ui/routes-crud.html",
		"/__mockmachina/ui/routes/users.get":     "ui/route-pane.html",
	} {
		rec := f.raw(t, "GET", target, "", nil)
		if rec.Code != 200 {
			t.Errorf("GET %s = %d", target, rec.Code)
		}
		testkit.Golden(t, rec.Body.Bytes(), golden)
	}
}

func TestUIRoutes_UnknownRoute(t *testing.T) {
	t.Parallel()

	rec := uiFixture(t).raw(t, "GET", "/__mockmachina/ui/routes/users.lst", "", nil)
	if rec.Code != 404 || !strings.Contains(rec.Body.String(), "did you mean &#34;users.list&#34;?") {
		t.Errorf("unknown route = %d\n%s", rec.Code, rec.Body)
	}
}

func TestUIRoutes_Pin(t *testing.T) {
	t.Parallel()

	f := uiFixture(t)
	rec := f.raw(t, "POST", "/__mockmachina/ui/routes/users.list/pin", "state=empty", htmx)
	if got, ok := f.mem.Pinned("users.list"); rec.Code != 200 || !ok || got != "empty" {
		t.Fatalf("pin = %d, pinned %q %v", rec.Code, got, ok)
	}
	testkit.Golden(t, rec.Body.Bytes(), "ui/route-pinned.html")

	rec = f.raw(t, "POST", "/__mockmachina/ui/routes/users.list/pin", "state=emty", htmx)
	if !strings.Contains(rec.Body.String(), "users.list has no state &#34;emty&#34; (did you mean &#34;empty&#34;?)") {
		t.Errorf("bad state didn't explain itself:\n%s", rec.Body)
	}

	f.raw(t, "POST", "/__mockmachina/ui/routes/users.list/unpin", "", htmx)
	if _, ok := f.mem.Pinned("users.list"); ok {
		t.Error("unpin left the pin")
	}
}

func TestUIRoutes_MakeDefault(t *testing.T) {
	t.Parallel()

	f := uiFixture(t)
	f.mem.Pin("users.list", "full")
	rec := f.raw(t, "POST", "/__mockmachina/ui/routes/users.list/default", "state=empty", htmx)
	data, err := os.ReadFile(filepath.Join(f.dir, "routes", "users.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if rec.Code != 200 || !strings.Contains(string(data), "active: empty") {
		t.Errorf("default = %d, file:\n%s", rec.Code, data)
	}
	if _, ok := f.mem.Pinned("users.list"); ok {
		t.Error("make default left the pin")
	}
}

func TestUIRoutes_PaneExtras(t *testing.T) {
	t.Parallel()

	f := newFixtureWith(t, "", map[string]string{"routes/users.yaml": `list:
  route: GET /users
  owners: { backend: ["@tunde"], frontend: ["@ada", "@kemi"] }
  states:
    full:
      body: []
      webhooks:
        - url: https://hooks.example/users
          after: 2s
          retries: 3
`})
	f.mockStatus(t)
	f.mockStatus(t)
	rec := f.raw(t, "GET", "/__mockmachina/ui/routes/users.list?tab=webhooks", "", nil)
	body := rec.Body.String()
	for _, want := range []string{
		"2 calls since start or reset",
		"Backend <code>@tunde</code> · Frontend <code>@ada</code>, <code>@kemi</code>",
		`<code class="path">https://hooks.example/users</code><span class="meta">after 2s · 3 retries</span>`,
		`>Webhooks <span class="count">1</span></a>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("pane missing %q", want)
		}
	}
	testkit.Golden(t, rec.Body.Bytes(), "ui/route-extras.html")

	_, got := f.call(t, "GET", "/__mockmachina/routes/users.list", "", nil)
	wantOwners := map[string]any{"backend": []any{"@tunde"}, "frontend": []any{"@ada", "@kemi"}}
	if got["calls"] != float64(2) || !cmp.Equal(got["owners"], wantOwners) {
		t.Errorf("JSON calls %v owners %v", got["calls"], got["owners"])
	}

	f.call(t, "POST", "/__mockmachina/reset", "", nil)
	if body := f.raw(t, "GET", "/__mockmachina/ui/routes/users.list", "", nil).Body.String(); !strings.Contains(body, "no calls since start or reset") {
		t.Error("call count didn't go back to 0 after reset")
	}
}

func TestUIRoutes_LookWithoutPinning(t *testing.T) {
	t.Parallel()

	f := uiFixture(t)
	rec := f.raw(t, "GET", "/__mockmachina/ui/routes/users.get?state=missing", "", nil)
	body := rec.Body.String()
	if _, pinned := f.mem.Pinned("users.get"); pinned || rec.Code != 200 {
		t.Fatalf("looking at a state = %d, pinned %v; looking must not pin", rec.Code, pinned)
	}
	for _, want := range []string{
		`class="chip current" aria-current="true">missing <span class="code">404</span>`,
		`<input type="hidden" name="state" value="missing"><button type="submit" class="button primary">`,
		"Pin missing</button>",
		"<dt>Status</dt><dd><code>404</code></dd>",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("look at missing: no %q", want)
		}
	}
	testkit.Golden(t, rec.Body.Bytes(), "ui/route-look.html")

	rec = f.raw(t, "GET", "/__mockmachina/ui/routes/users.get?state=missing&tab=rules", "", nil)
	if body := rec.Body.String(); !strings.Contains(body, "<li><code>when path.id eq u_404 → missing</code></li>") {
		t.Errorf("rules tab doesn't list the rule that picks missing:\n%s", body)
	}
	testkit.Golden(t, rec.Body.Bytes(), "ui/route-rules.html")
	if body := f.raw(t, "GET", "/__mockmachina/ui/routes/users.get?state=found&tab=rules", "", nil).Body.String(); !strings.Contains(body, "No rule picks found.") {
		t.Error("rules tab for a state no rule picks doesn't say so")
	}
	if body := f.raw(t, "GET", "/__mockmachina/ui/routes/users.get?state=found&tab=webhooks", "", nil).Body.String(); !strings.Contains(body, "found sends no webhooks.") {
		t.Error("webhooks tab for a state without webhooks doesn't say so")
	}

	rec = f.raw(t, "POST", "/__mockmachina/ui/routes/users.get/pin", "state=missing", htmx)
	if pinned, _ := f.mem.Pinned("users.get"); rec.Code != 200 || pinned != "missing" {
		t.Errorf("Pin = %d, pinned %q", rec.Code, pinned)
	}
	if strings.Contains(rec.Body.String(), "Pin missing</button>") {
		t.Error("the Pin button is still offered for the state that's pinned")
	}

	body = f.raw(t, "GET", "/__mockmachina/ui/routes/users.get?state=gone", "", nil).Body.String()
	if !strings.Contains(body, "users.get has no state &#34;gone&#34;") {
		t.Errorf("unknown state not explained:\n%s", body)
	}
}

func TestUIRoutes_TryItSendsABody(t *testing.T) {
	t.Parallel()

	f := newFixtureWith(t, "", map[string]string{
		"schemas/orders.yaml": "NewOrder:\n  type: object\n  required: [sku, note]\n  properties:\n    sku: { type: string }\n    note: { type: string, enum: [\"it's a gift\"] }\n",
		"routes/orders.yaml":  "create:\n  route: POST /orders\n  request: { body: NewOrder }\n  states:\n    created: { status: 201 }\n",
	})
	body := f.raw(t, "GET", "/__mockmachina/ui/routes/orders.create", "", nil).Body.String()
	want := `curl -X POST http://127.0.0.1:4001/orders -H &#39;Content-Type: application/json&#39; -d &#39;{&#34;sku&#34;:&#34;string&#34;,&#34;note&#34;:&#34;it&#39;\&#39;&#39;s a gift&#34;}&#39;`
	if !strings.Contains(body, want) {
		t.Errorf("Try it doesn't send a body from the schema, quoted for the shell; want %s in:\n%s", want, body)
	}
}
