package openapi_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/demola234/tiny-tools/mock_machina/internal/config"
	"github.com/demola234/tiny-tools/mock_machina/internal/model"
	"github.com/demola234/tiny-tools/mock_machina/internal/openapi"
	"github.com/demola234/tiny-tools/mock_machina/internal/testkit"
)

func TestExport_RoundTripsTheCorpus(t *testing.T) {
	t.Parallel()

	files, _ := filepath.Glob(testkit.Path(t, "specs", "*.yaml"))
	for _, f := range files {
		first := importSpec(t, filepath.Base(f))
		exported, err := openapi.Export(&model.Project{Routes: first.Routes, Schemas: first.Schemas}, openapi.Info{Title: first.Title})
		if err != nil {
			t.Fatalf("%s: Export: %v", filepath.Base(f), err)
		}
		second, err := openapi.Import(exported)
		if err != nil {
			t.Fatalf("%s: reimport: %v\n%s", filepath.Base(f), err, exported)
		}
		a, _ := config.RenderContract(first.Routes, first.Schemas)
		b, _ := config.RenderContract(second.Routes, second.Schemas)
		if diff := cmp.Diff(text(a), text(b)); diff != "" {
			t.Errorf("%s: round trip changed the contract (-first +second):\n%s", filepath.Base(f), diff)
		}
	}
}

func text(files map[string][]byte) map[string]string {
	out := make(map[string]string, len(files))
	for k, v := range files {
		out[k] = string(v)
	}
	return out
}

type flatState struct {
	Name, Body, Headers, Set string
	Status                   int
	Latency, Jitter          time.Duration
	Fault                    string
	Verbatim, SkipValidation bool
	Speed                    int64
	UploadSpeed              model.UploadSpeed
}

type flatRoute struct {
	ID, Method, Path, Summary, Status, Active, Mode, Serve, Rules, Owners string
	Paginate, RateLimit, Download, Upload                                 string
	States                                                                []flatState
}

func compact(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

func flatten(t *testing.T, routes []*model.Route) []flatRoute {
	t.Helper()
	out := make([]flatRoute, 0, len(routes))
	for _, r := range routes {
		out = append(out, flattenRoute(r))
	}
	slices.SortFunc(out, func(a, b flatRoute) int { return strings.Compare(a.ID, b.ID) })
	return out
}

func flattenRoute(r *model.Route) flatRoute {
	fr := flatRoute{
		ID: r.ID, Method: string(r.Method), Path: r.Path, Summary: r.Summary, Status: string(r.Status.Effective()),
		Active: r.Active, Mode: string(r.Mode), Serve: string(r.Serve), Owners: compact(r.Owners), Rules: rulesText(r.Rules),
		Download: r.Download,
	}
	if r.Paginate != nil {
		p := *r.Paginate
		p.Src = model.Source{}
		fr.Paginate = compact(p)
	}
	if r.RateLimit != nil {
		rl := *r.RateLimit
		rl.Src = model.Source{}
		fr.RateLimit = compact(rl)
	}
	if r.Request != nil && r.Request.Upload != nil {
		u := *r.Request.Upload
		u.Src = model.Source{}
		fr.Upload = compact(u)
	}
	if fr.Mode == "" {
		fr.Mode = string(model.ModeActive)
	}
	if fr.Serve == "" {
		fr.Serve = string(model.ServeMock)
	}
	for _, ns := range r.States {
		fr.States = append(fr.States, flattenState(ns))
	}
	return fr
}

func rulesText(rules []model.Rule) string {
	out := make([]string, 0, len(rules))
	for _, rule := range rules {
		conds := make([]string, 0, len(rule.When))
		for _, c := range rule.When {
			conds = append(conds, string(c.Scope)+"."+c.Key+" "+string(c.Op)+" "+compact(c.Value)+compact(c.Values))
		}
		out = append(out, rule.State+": "+strings.Join(conds, ", "))
	}
	return strings.Join(out, "; ")
}

func flattenState(ns model.NamedState) flatState {
	st := ns.State
	body := ""
	if len(st.Body.Data) > 0 {
		var v any
		if json.Unmarshal(st.Body.Data, &v) == nil {
			body = compact(v)
		} else {
			body = string(st.Body.Data)
		}
	}
	fault := ""
	if st.Fault != nil {
		fault = compact(st.Fault)
	}
	set := make([]string, 0, len(st.Set))
	for _, a := range st.Set {
		set = append(set, a.Name+"="+compact(a.Value))
	}
	return flatState{
		Name: ns.Name, Body: body, Headers: compact(st.Headers), Set: strings.Join(set, ","), Status: st.EffectiveStatus(),
		Latency: st.Latency, Jitter: st.Jitter, Fault: fault, Verbatim: st.Verbatim, SkipValidation: st.SkipRequestValidation,
		Speed: st.Speed, UploadSpeed: st.UploadSpeed,
	}
}

func TestExport_KeepsMockMachinaFields(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), ".mockmachina")
	for name, content := range map[string]string{
		"routes/session.yaml": `owners: { backend: [ademola], frontend: [ada] }
status: agreed
create:
  route: POST /session
  summary: Sign in
  serve: mock
  rules:
    - when: { body.password: { ne: secret }, header.x-test: { exists: true } }
      state: wrong_password
  states:
    signed_in:
      status: 201
      headers: { Set-Cookie: session=s1 }
      latency: { base: 1s, jitter: 200ms }
      set: { signed_in: true }
      body: { token: "{{ uuid }}" }
    wrong_password: { status: 401, validateRequest: false, body: { error: wrong } }
    flaky: { fault: { type: reset, rate: 0.5, after: 2s } }
    raw: { template: false, body: { t: "{{ not a template }}" } }
list:
  route: GET /session/devices
  paginate: { style: page, size: 5, total: 40, params: { perPage: limit } }
  rateLimit: { limit: 10, per: 1m, by: token, state: slow_down }
  states:
    ok: { body: [{ id: d_1 }] }
    slow_down: { status: 429, body: { error: slow down } }
receipt:
  route: GET /session/receipt
  download: receipt-{{query.id}}.pdf
  paginate: true
  states:
    ok: { body: { items: [] }, speed: 200KB/s }
    cut: { fault: { type: truncated, at: 70% } }
avatar:
  route: POST /session/avatar
  request:
    upload: { max: 5MB, types: [image/png], field: photo }
  states:
    ok: { status: 204 }
    slow: { status: 204, uploadSpeed: 400KB/s }
    stall: { status: 204, uploadSpeed: stall }
pay:
  route: POST /pay
  mode: sequential
  active: done
  states:
    busy: { status: 503 }
    done: { status: 201 }
`,
	} {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	original, probs, err := config.Load(dir)
	if err != nil || probs.HasErrors() {
		t.Fatalf("load: %v %v", probs, err)
	}
	exported, err := openapi.Export(original, openapi.Info{Title: "Shop"})
	if err != nil {
		t.Fatal(err)
	}
	back, err := openapi.Import(exported)
	if err != nil {
		t.Fatalf("reimport: %v\n%s", err, exported)
	}
	if diff := cmp.Diff(flatten(t, original.Routes), flatten(t, back.Routes)); diff != "" {
		t.Errorf("export lost something (-original +reimported):\n%s\n%s", diff, exported)
	}
}

func TestExport_Golden(t *testing.T) {
	t.Parallel()

	res := importSpec(t, "awkward-3.1.yaml")
	exported, err := openapi.Export(&model.Project{Routes: res.Routes, Schemas: res.Schemas}, openapi.Info{Title: "Awkward shop", Version: "1.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	testkit.Golden(t, exported, "export/awkward.yaml")
}

func TestExport_SkipsStreamRoutes(t *testing.T) {
	t.Parallel()

	p := &model.Project{Routes: []*model.Route{
		{ID: "live.room", Method: model.MethodWS, Path: "/chat", States: model.States{{Name: "ok", State: &model.State{}}}},
		{ID: "live.events", Method: model.MethodSSE, Path: "/events", States: model.States{{Name: "ok", State: &model.State{}}}},
		{ID: "api.user", Method: model.MethodGraphQL, Path: "/graphql", Operation: "GetUser", States: model.States{{Name: "ok", State: &model.State{}}}},
	}}
	out, err := openapi.Export(p, openapi.Info{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "/chat") || strings.Contains(string(out), "/events") {
		t.Errorf("stream routes leaked into OpenAPI:\n%s", out)
	}
	collection, _, err := openapi.ExportPostman(p, openapi.Info{})
	if err != nil || strings.Contains(string(collection), "/chat") {
		t.Errorf("stream routes leaked into Postman: %v\n%s", err, collection)
	}
	if got := openapi.Skipped(p); got != 3 || strings.Contains(string(out), "/graphql") {
		t.Errorf("Skipped = %d, want 2", got)
	}
}

func TestExport_DescribesBehaviors(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), ".mockmachina")
	if err := os.MkdirAll(filepath.Join(dir, "routes"), 0o755); err != nil {
		t.Fatal(err)
	}
	route := `list:
  route: GET /devices
  paginate: { style: page, size: 5 }
  rateLimit: { limit: 10 }
  states:
    ok: { body: [] }
avatar:
  route: POST /avatar
  request:
    upload: { types: [image/png] }
  states:
    ok: { status: 204 }
`
	if err := os.WriteFile(filepath.Join(dir, "routes", "devices.yaml"), []byte(route), 0o644); err != nil {
		t.Fatal(err)
	}
	p, probs, err := config.Load(dir)
	if err != nil || probs.HasErrors() {
		t.Fatalf("load: %v %v", probs, err)
	}
	exported, err := openapi.Export(p, openapi.Info{Title: "Devices"})
	if err != nil {
		t.Fatal(err)
	}
	assertValid(t, oasSchema(t), "behaviors", exported)
	text := string(exported)
	for _, want := range []string{"name: perPage", "X-Total-Count:", "Retry-After:", `"429":`, "multipart/form-data:", "format: binary", "contentType: image/png"} {
		if !strings.Contains(text, want) {
			t.Errorf("export has no %q:\n%s", want, text)
		}
	}
	back, err := openapi.Import(exported)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range back.Routes {
		if len(r.States) != 1 {
			t.Errorf("%s came back with states %v", r.ID, r.States.Names())
		}
		if r.Request != nil && len(r.Request.Query) > 0 {
			t.Errorf("%s came back with query parameters %v", r.ID, r.Request.Query)
		}
	}
}
