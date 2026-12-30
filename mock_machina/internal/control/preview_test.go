package control_test

import (
	"strings"
	"testing"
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
