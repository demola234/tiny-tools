package control_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/demola234/tiny-tools/mock_machina/internal/config"
	"github.com/demola234/tiny-tools/mock_machina/internal/server"
)

func TestRecording_Endpoints(t *testing.T) {
	t.Parallel()

	f := newFixtureWith(t, "", map[string]string{"routes/users.yaml": editYAML})
	if code, got := f.call(t, "POST", "/__mockmachina/recording", "", nil); code != 409 || got["error"] != "no_backend" {
		t.Errorf("without a backend = %d %v", code, got)
	}
	b := newFixtureWith(t, "", map[string]string{"routes/users.yaml": editYAML, "config.yaml": "version: 1\nproxy: http://backend.example\n"})
	if code, got := b.call(t, "POST", "/__mockmachina/recording", "", nil); code != 200 || got["recording"] != true || got["backend"] != "http://backend.example" {
		t.Errorf("start = %d %v", code, got)
	}
	if code, got := b.call(t, "GET", "/__mockmachina/recordings", "", nil); code != 200 || len(got["recordings"].([]any)) != 0 {
		t.Errorf("list = %d %v", code, got)
	}
	if code, got := b.call(t, "DELETE", "/__mockmachina/recording", "", nil); code != 200 || got["recording"] != false {
		t.Errorf("stop = %d %v", code, got)
	}
}

func TestRecording_SaveAsState(t *testing.T) {
	t.Parallel()

	f, mock := recordingFixture(t)
	if code, _ := f.call(t, "POST", "/__mockmachina/recording", "", nil); code != 200 {
		t.Fatalf("start = %d", code)
	}
	for _, p := range []string{"/users", "/orders/o_1"} {
		mock.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), "GET", p, nil))
	}
	_, list := f.call(t, "GET", "/__mockmachina/recordings", "", nil)
	if n := len(list["recordings"].([]any)); n != 2 {
		t.Fatalf("recordings = %v", list)
	}

	code, got := f.call(t, "POST", "/__mockmachina/recordings/1/save", `{}`, nil)
	if code != 201 || got["route"] != "users.list" || got["state"] != "recorded" {
		t.Fatalf("save 1 = %d %v", code, got)
	}
	data, _ := os.ReadFile(filepath.Join(f.dir, "routes", "users.yaml"))
	if !strings.Contains(string(data), "recorded:") || strings.Contains(string(data), "amaka@gmail.com") || !strings.Contains(string(data), "user1@example.com") || !strings.Contains(string(data), "Cache-Control: no-store") {
		t.Errorf("users.yaml:\n%s", data)
	}

	code, got = f.call(t, "POST", "/__mockmachina/recordings/2/save", `{"name": "missing"}`, nil)
	if code != 201 || got["state"] != "missing" || got["new_file"] != true {
		t.Fatalf("save 2 = %d %v", code, got)
	}
	data, _ = os.ReadFile(filepath.Join(f.dir, "routes", "orders.yaml"))
	if !strings.Contains(string(data), "route: GET /orders/") || !strings.Contains(string(data), "status: 404") {
		t.Errorf("orders.yaml (saved %v):\n%s", got, data)
	}
	if _, list := f.call(t, "GET", "/__mockmachina/recordings", "", nil); !strings.Contains(fmtJSON(list), `"saved":"missing"`) {
		t.Errorf("recordings don't say what was saved: %v", list)
	}
	if code, got := f.call(t, "POST", "/__mockmachina/recordings/99/save", `{}`, nil); code != 404 || got["error"] != "unknown_recording" {
		t.Errorf("unknown recording = %d %v", code, got)
	}
}

func fmtJSON(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

// recordingFixture is a project whose GET /users goes to a real backend,
// with a mock that shares the fixture's memory.
func recordingFixture(t *testing.T) (fixture, http.Handler) {
	t.Helper()
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.URL.Path == "/orders/o_1" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":"no such order"}`)
			return
		}
		_, _ = io.WriteString(w, `[{"id":"u_9","email":"amaka@gmail.com"}]`)
	}))
	t.Cleanup(backend.Close)
	f := newFixtureWith(t, "", map[string]string{
		"routes/users.yaml": "list:\n  route: GET /users\n  serve: proxy\n  states:\n    ok: { body: [] }\n",
		"config.yaml":       "version: 1\nproxy: " + backend.URL + "\n",
	})
	target, _ := url.Parse(backend.URL)
	proj, _, err := config.Load(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	mock, err := server.New(proj, server.Options{Memory: f.mem, Proxy: target})
	if err != nil {
		t.Fatal(err)
	}
	return f, mock
}

func TestRecording_TrafficPanel(t *testing.T) {
	t.Parallel()

	f, mock := recordingFixture(t)
	hx := map[string]string{"HX-Request": "true", "Content-Type": "application/x-www-form-urlencoded"}
	page := f.raw(t, "GET", "/__mockmachina/ui/traffic", "", nil).Body.String()
	if !strings.Contains(page, "Record real responses") || !strings.Contains(page, "Nothing recorded yet.") {
		t.Fatalf("traffic page:\n%s", page)
	}
	rec := f.raw(t, "POST", "/__mockmachina/ui/recording", "on=1", hx)
	if !strings.Contains(rec.Body.String(), "Stop recording") || !strings.Contains(rec.Header().Get("HX-Trigger"), "Personal data is swapped") {
		t.Fatalf("start = %s %q", rec.Body, rec.Header().Get("HX-Trigger"))
	}
	mock.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), "GET", "/users", nil))
	panel := f.raw(t, "GET", "/__mockmachina/ui/recordings", "", nil).Body.String()
	if !strings.Contains(panel, "1 swapped") || !strings.Contains(panel, `hx-get="/__mockmachina/ui/recordings/1/save"`) {
		t.Fatalf("panel:\n%s", panel)
	}
	dialog := f.raw(t, "GET", "/__mockmachina/ui/recordings/1/save", "", nil).Body.String()
	if !strings.Contains(dialog, `value="recorded"`) || !strings.Contains(dialog, "state of <code>users.list</code>") {
		t.Fatalf("dialog:\n%s", dialog)
	}
	saved := f.raw(t, "POST", "/__mockmachina/ui/recordings/1/save", "name=from_backend", hx)
	if saved.Code != 204 || !strings.Contains(saved.Header().Get("HX-Trigger"), "Saved as users.list from_backend") {
		t.Errorf("save = %d %q %s", saved.Code, saved.Header().Get("HX-Trigger"), saved.Body)
	}
	if panel := f.raw(t, "GET", "/__mockmachina/ui/recordings", "", nil).Body.String(); !strings.Contains(panel, "saved as from_backend") {
		t.Errorf("panel after saving:\n%s", panel)
	}
	if page := newFixture(t, "").raw(t, "GET", "/__mockmachina/ui/traffic", "", nil).Body.String(); strings.Contains(page, "Record real responses") {
		t.Error("the recordings panel shows without a backend")
	}
}
