package control_test

import (
	"strings"
	"testing"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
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
