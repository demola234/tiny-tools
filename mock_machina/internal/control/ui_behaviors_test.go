package control_test

import (
	"net/url"
	"os"
	"strings"
	"testing"
)

func readRoutes(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestBehaviors_JSON(t *testing.T) {
	t.Parallel()

	f, file := editFixture(t)
	code, got := f.call(t, "PATCH", "/__mockmachina/routes/users.list", `{"paginate": {"style": "page", "size": 10}, "rateLimit": {"limit": 5, "per": "1m", "by": "token"}, "download": "users.json"}`, nil)
	if code != 200 {
		t.Fatalf("PATCH route = %d %v", code, got)
	}
	text := readRoutes(t, file)
	for _, want := range []string{"  paginate: {style: page, size: 10}\n", "  rateLimit: {limit: 5, per: 1m, by: token}\n", "  download: users.json\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("file has no %q:\n%s", want, text)
		}
	}
	if code, got := f.call(t, "PATCH", "/__mockmachina/routes/users.list", `{"paginate": {"size": 5000}}`, nil); code != 422 || !strings.Contains(strings.Join(problems(got), "\n"), "paginate size 5000 must be from 1 to 1000") {
		t.Errorf("a bad page size = %d %v", code, got)
	}
	if code, got := f.call(t, "PATCH", "/__mockmachina/routes/users.list", `{"paginate": null, "rateLimit": null, "download": ""}`, nil); code != 200 {
		t.Errorf("removing = %d %v", code, got)
	}
	if text := readRoutes(t, file); text != editYAML {
		t.Errorf("removing them didn't give the file back:\n%s", text)
	}
	if code, got := f.call(t, "PATCH", "/__mockmachina/routes/users.list/states/full", `{"speed": "200KB/s"}`, nil); code != 200 || !strings.Contains(readRoutes(t, file), "      speed: 200KB/s\n") {
		t.Errorf("PATCH speed = %d %v", code, got)
	}
	if code, got := f.call(t, "PATCH", "/__mockmachina/routes/users.list/states/full", `{"speed": "fast"}`, nil); code != 400 || got["error"] != "bad_edit" {
		t.Errorf("a bad speed = %d %v", code, got)
	}
}

func problems(got map[string]any) []string {
	list, _ := got["problems"].([]any)
	out := make([]string, 0, len(list))
	for _, p := range list {
		s, _ := p.(string)
		out = append(out, s)
	}
	return out
}

func TestBehaviors_DetailsForm(t *testing.T) {
	t.Parallel()

	f, file := editFixture(t)
	body := f.raw(t, "GET", "/__mockmachina/ui/routes/users.list/details", "", nil).Body.String()
	m := hashInput.FindStringSubmatch(body)
	if m == nil || !strings.Contains(body, `<details class="behaviors">`) || strings.Contains(body, `name="uploadMax"`) {
		t.Fatalf("details form:\n%s", body)
	}
	form := url.Values{
		"hash": {m[1]}, "summary": {""}, "status": {""}, "active": {"full"}, "backend": {""}, "frontend": {""},
		"pageStyle": {"cursor"}, "pageSize": {"5"}, "pageTotal": {"40"},
		"rateLimit": {""}, "ratePer": {"1m"}, "rateBy": {"client"}, "rateState": {""}, "download": {""},
	}
	rec := f.raw(t, "POST", "/__mockmachina/ui/routes/users.list/details", form.Encode(), map[string]string{"HX-Request": "true", "Content-Type": "application/x-www-form-urlencoded"})
	if rec.Header().Get("HX-Trigger") != "editorDone" {
		t.Fatalf("save = %d %s", rec.Code, rec.Body)
	}
	text := readRoutes(t, file)
	if !strings.Contains(text, "  paginate: {style: cursor, size: 5, total: 40}\n") || strings.Contains(text, "rateLimit") || strings.Contains(text, "download") {
		t.Errorf("file after the form:\n%s", text)
	}
}

func TestBehaviors_PaneSummary(t *testing.T) {
	t.Parallel()

	f := newFixtureWith(t, "", map[string]string{"routes/files.yaml": `avatar:
  route: POST /avatar
  rateLimit: { limit: 5, per: 1m }
  request:
    upload: { max: 5MB, types: [image/png] }
  states:
    ok: { status: 204, uploadSpeed: stall }
`})
	page := f.raw(t, "GET", "/__mockmachina/ui/routes/files.avatar", "", nil).Body.String()
	if !strings.Contains(page, "Rate limit 5 per 1m by client · Uploads up to 5MB of image/png") {
		t.Errorf("pane has no behaviors line:\n%s", page)
	}
	form := f.raw(t, "GET", "/__mockmachina/ui/routes/files.avatar/states/ok/edit", "", nil).Body.String()
	if !strings.Contains(form, `name="uploadSpeed" value="stall"`) {
		t.Errorf("state form has no upload speed:\n%s", form)
	}
	details := f.raw(t, "GET", "/__mockmachina/ui/routes/files.avatar/details", "", nil).Body.String()
	if !strings.Contains(details, `<details class="behaviors" open>`) || !strings.Contains(details, `name="uploadMax" value="5MB"`) {
		t.Errorf("details form:\n%s", details)
	}
}
