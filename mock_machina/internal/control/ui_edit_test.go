package control_test

import (
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/demola234/tiny-tools/mock_machina/internal/testkit"
)

const editYAML = `# The users the app lists.
list:
  route: GET /users
  active: full
  states:
    full:
      status: 200
      headers: { Cache-Control: no-store }
      body: [{ id: 1 }]
    empty: { status: 204 }
`

var hashInput = regexp.MustCompile(`name="hash" value="([0-9a-f]{64})"`)

func editFixture(t *testing.T) (fixture, string) {
	t.Helper()
	f := newFixtureWith(t, "", map[string]string{"routes/users.yaml": editYAML})
	return f, filepath.Join(f.dir, "routes", "users.yaml")
}

func formOf(t *testing.T, f fixture, state string) (string, string) {
	t.Helper()
	rec := f.raw(t, "GET", "/__mockmachina/ui/routes/users.list/states/"+state+"/edit", "", nil)
	body := rec.Body.String()
	m := hashInput.FindStringSubmatch(body)
	if rec.Code != 200 || m == nil {
		t.Fatalf("edit form = %d, no hash:\n%s", rec.Code, body)
	}
	return body, m[1]
}

func TestUIEdit_Form(t *testing.T) {
	t.Parallel()

	f, _ := editFixture(t)
	body, _ := formOf(t, f, "full")
	for _, want := range []string{
		`name="status" inputmode="numeric" value="200"`,
		`<textarea name="headers" rows="3" spellcheck="false" placeholder="Cache-Control: no-store">Cache-Control: no-store` + "\n</textarea>",
		"<textarea name=\"body\" rows=\"10\" spellcheck=\"false\">[\n  {\n    &#34;id&#34;: 1\n  }\n]</textarea>",
		`<option value="" selected>none</option>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("form missing %q", want)
		}
	}
	page := f.raw(t, "GET", "/__mockmachina/ui/routes/users.list", "", nil).Body.String()
	if !strings.Contains(page, `hx-get="/__mockmachina/ui/routes/users.list/states/full/edit"`) {
		t.Error("the Response tab has no Edit button")
	}
	testkit.Golden(t, []byte(body), "ui/edit-state.html")
}

func TestUIEdit_Save(t *testing.T) {
	t.Parallel()

	f, file := editFixture(t)
	_, hash := formOf(t, f, "full")
	form := url.Values{"hash": {hash}, "status": {"503"}, "latency": {"2s"}, "jitter": {""}, "fault": {""}, "headers": {"Cache-Control: no-store\n"}, "body": {`[{"id": 1}]`}}
	rec := f.raw(t, "POST", "/__mockmachina/ui/routes/users.list/states/full", form.Encode(), htmx)
	if rec.Code != 200 || rec.Header().Get("HX-Trigger") != "editorDone" {
		t.Fatalf("save = %d, HX-Trigger %q:\n%s", rec.Code, rec.Header().Get("HX-Trigger"), rec.Body)
	}
	got := string(readBytes(t, file))
	want := strings.Replace(editYAML, "      status: 200\n", "      status: 503\n", 1)
	want = strings.Replace(want, "      body: [{ id: 1 }]\n", "      body: [{ id: 1 }]\n      latency: 2s\n", 1)
	if got != want {
		t.Errorf("file after save:\n%s\nwant (only status and latency change):\n%s", got, want)
	}

	// The same form again, with the old hash: the file changed since.
	rec = f.raw(t, "POST", "/__mockmachina/ui/routes/users.list/states/full", form.Encode(), htmx)
	if !strings.Contains(rec.Body.String(), "changed on disk since you opened it") || rec.Header().Get("HX-Trigger") != "" {
		t.Errorf("stale save wasn't refused:\n%s", rec.Body)
	}
}

func TestUIEdit_UntouchedFormChangesNothing(t *testing.T) {
	t.Parallel()

	f, file := editFixture(t)
	_, hash := formOf(t, f, "empty")
	form := url.Values{"hash": {hash}, "status": {"204"}, "latency": {""}, "jitter": {""}, "fault": {""}, "headers": {""}, "body": {""}}
	if rec := f.raw(t, "POST", "/__mockmachina/ui/routes/users.list/states/empty", form.Encode(), htmx); rec.Code != 200 {
		t.Fatalf("save = %d", rec.Code)
	}
	if got := string(readBytes(t, file)); got != editYAML {
		t.Errorf("an untouched form rewrote the file:\n%s", got)
	}
}

func TestUIEdit_Check(t *testing.T) {
	t.Parallel()

	f, file := editFixture(t)
	_, hash := formOf(t, f, "full")
	for value, want := range map[string]string{
		"soon": "latency &#34;soon&#34; isn&#39;t a duration",
		"2m":   "over the 1m limit",
		"1s":   "Looks good",
	} {
		form := url.Values{"hash": {hash}, "status": {"200"}, "latency": {value}, "headers": {"Cache-Control: no-store"}, "body": {`[{"id":1}]`}}
		body := f.raw(t, "POST", "/__mockmachina/ui/routes/users.list/states/full/check", form.Encode(), htmx).Body.String()
		if !strings.Contains(body, want) {
			t.Errorf("check latency %q: want %q in:\n%s", value, want, body)
		}
	}
	if got := string(readBytes(t, file)); got != editYAML {
		t.Error("checking wrote the file")
	}
}

func TestEdit_PatchJSON(t *testing.T) {
	t.Parallel()

	f, file := editFixture(t)
	code, got := f.call(t, "PATCH", "/__mockmachina/routes/users.list/states/empty", `{"status": 202, "body": {"queued": true}}`, nil)
	if code != 200 || got["file"] != "routes/users.yaml" || got["hash"] == "" {
		t.Fatalf("PATCH = %d %v", code, got)
	}
	if text := string(readBytes(t, file)); !strings.Contains(text, "    empty:\n      status: 202\n      body: {queued: true}\n") {
		t.Errorf("file after PATCH:\n%s", text)
	}
	if code, got := f.call(t, "PATCH", "/__mockmachina/routes/users.list/states/empty", `{"hash": "nope", "status": 200}`, nil); code != 409 || got["error"] != "stale" {
		t.Errorf("stale PATCH = %d %v", code, got)
	}
	if code, got := f.call(t, "PATCH", "/__mockmachina/routes/users.list/states/empty", `{"latency": "2m"}`, nil); code != 422 || got["error"] != "invalid" || got["problems"] == nil {
		t.Errorf("breaking PATCH = %d %v", code, got)
	}
	if code, got := f.call(t, "PATCH", "/__mockmachina/routes/users.list/states/gone", `{"status": 200}`, nil); code != 404 || got["error"] != "unknown_state" {
		t.Errorf("unknown state = %d %v", code, got)
	}
}

func TestEdit_Hosted(t *testing.T) {
	t.Parallel()

	dir, api := hostedAPI(t)
	before := string(readBytes(t, filepath.Join(dir, "routes", "users.yaml")))
	do := func(method, target, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), method, target, strings.NewReader(body))
		req.RemoteAddr, req.Host = "127.0.0.1:50000", "127.0.0.1:4001"
		req.Header.Set("HX-Request", "true")
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, req)
		return rec
	}
	if body := do("GET", "/__mockmachina/ui/routes/users.list", "").Body.String(); strings.Contains(body, "/states/full/edit") {
		t.Error("a hosted pane offers Edit")
	}
	if body := do("GET", "/__mockmachina/ui/routes/users.list/states/full/edit", "").Body.String(); !strings.Contains(body, "this mock is hosted") {
		t.Errorf("hosted edit form:\n%s", body)
	}
	if rec := do("POST", "/__mockmachina/ui/routes/users.list/states/full", "status=500"); rec.Header().Get("HX-Trigger") != "" {
		t.Error("a hosted save closed the editor as if it worked")
	}
	req := httptest.NewRequestWithContext(t.Context(), "PATCH", "/__mockmachina/routes/users.list/states/full", strings.NewReader(`{"status": 500}`))
	req.RemoteAddr, req.Host = "127.0.0.1:50000", "127.0.0.1:4001"
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Errorf("hosted PATCH = %d", rec.Code)
	}
	if string(readBytes(t, filepath.Join(dir, "routes", "users.yaml"))) != before {
		t.Error("hosted mode let an edit through")
	}
}

func readBytes(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
