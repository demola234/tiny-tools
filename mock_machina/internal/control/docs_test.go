package control_test

import (
	"strings"
	"testing"
	"time"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
	"github.com/demola234/tiny-tools/mock_machina/internal/server"
)

func TestDocs(t *testing.T) {
	t.Parallel()

	f := newFixture(t, "")
	rec := f.raw(t, "GET", "/__mockmachina/docs", "", nil)
	if rec.Code != 301 || rec.Header().Get("Location") != "/__mockmachina/docs/" {
		t.Errorf("docs without a slash = %d %q", rec.Code, rec.Header().Get("Location"))
	}
	rec = f.raw(t, "GET", "/__mockmachina/docs/", "", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "swagger-ui-bundle.js") {
		t.Errorf("docs = %d:\n%s", rec.Code, rec.Body)
	}
	if rec := f.raw(t, "GET", "/__mockmachina/docs/swagger-ui-bundle.js", "", nil); rec.Code != 200 {
		t.Errorf("Swagger UI script = %d", rec.Code)
	}

	for _, target := range []string{"/__mockmachina/openapi.yaml", "/__mockmachina/docs/openapi.yaml"} {
		rec = f.raw(t, "GET", target, "", nil)
		if body := rec.Body.String(); rec.Code != 200 || !strings.Contains(body, "/users:") || rec.Header().Get("Content-Type") != "application/yaml" {
			t.Errorf("%s = %d %q:\n%s", target, rec.Code, rec.Header().Get("Content-Type"), body)
		}
	}

	f.api.Swap(&model.Project{Routes: []*model.Route{{ID: "health.get", Method: model.MethodGet, Path: "/health", Mode: model.ModeActive, Active: "ok", States: model.States{{Name: "ok", State: &model.State{}}}}}})
	if body := f.raw(t, "GET", "/__mockmachina/openapi.yaml", "", nil).Body.String(); !strings.Contains(body, "/health:") || strings.Contains(body, "/users:") {
		t.Errorf("OpenAPI file didn't follow a reload:\n%s", body)
	}
}

func TestHealthz(t *testing.T) {
	t.Parallel()

	f := newFixture(t, "s3cret")
	code, got := f.call(t, "GET", "/__mockmachina/healthz", "", map[string]string{"RemoteAddr": "203.0.113.5:4000", "Host": "mock.example.com"})
	if code != 200 || got["status"] != "ok" || got["routes"] != float64(1) {
		t.Errorf("healthz from another machine without the token = %d %v", code, got)
	}
	if code, _ := f.call(t, "POST", "/__mockmachina/healthz", "", map[string]string{"RemoteAddr": "203.0.113.5:4000", "Host": "mock.example.com"}); code == 200 {
		t.Error("healthz answers POST without the token")
	}
}

func TestMetrics(t *testing.T) {
	t.Parallel()

	f := newFixture(t, "s3cret")
	f.api.Publish(server.Request{Method: "GET", Path: "/users", Status: 200, Route: "users.list", State: "full", Duration: 3 * time.Millisecond})
	f.api.Publish(server.Request{Method: "GET", Path: "/users", Status: 200, Route: "users.list", State: "full", Duration: 5 * time.Millisecond})
	f.api.Publish(server.Request{Method: "POST", Path: "https://hooks.example/x", Status: 500, Route: "users.list", Webhook: true})
	rec := f.raw(t, "GET", "/__mockmachina/metrics", "", nil)
	body := rec.Body.String()
	for _, want := range []string{
		"mockmachina_routes 1\n",
		`mockmachina_requests_total{kind="http",route="users.list",status="200"} 2` + "\n",
		`mockmachina_requests_total{kind="webhook",route="users.list",status="500"} 1` + "\n",
		`mockmachina_request_duration_seconds_count{route="users.list"} 3` + "\n",
		`mockmachina_request_duration_seconds_sum{route="users.list"} 0.008` + "\n",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics missing %q:\n%s", want, body)
		}
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain; version=0.0.4") {
		t.Errorf("Content-Type %q", ct)
	}
	if code, _ := f.call(t, "GET", "/__mockmachina/metrics", "", map[string]string{"RemoteAddr": "203.0.113.5:4000", "Host": "mock.example.com"}); code != 401 {
		t.Errorf("metrics from another machine without the token = %d, want 401", code)
	}
	f.call(t, "POST", "/__mockmachina/reset", "", nil)
	if body := f.raw(t, "GET", "/__mockmachina/metrics", "", nil).Body.String(); strings.Contains(body, "mockmachina_requests_total{") {
		t.Errorf("reset kept the counts:\n%s", body)
	}
}
