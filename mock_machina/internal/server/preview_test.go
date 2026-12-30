package server_test

import (
	"strings"
	"testing"
	"time"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
	"github.com/demola234/tiny-tools/mock_machina/internal/server"
)

func TestPreviewState(t *testing.T) {
	t.Parallel()

	rt := &model.Route{
		ID: "users.get", Method: model.MethodGet, Path: "/users/{id}", Examples: map[string]string{"id": "u_7"}, Active: "ok",
		States: model.States{{Name: "ok", State: &model.State{
			Headers: map[string]string{"X-User": "{{ path.id }}"},
			Body:    jsonBody(`{"id":"{{ path.id }}","name":"{{ fake.person.name }}","n":"{{ random.int 1 1000000 }}"}`),
			Set:     []model.Assignment{{Name: "seen", Value: true}},
		}}},
	}
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	a, err := server.PreviewState(rt, "ok", 42, "en_NG", now)
	if err != nil {
		t.Fatal(err)
	}
	if a.Sample != "GET /users/u_7" || a.Headers["X-User"] != "u_7" || !strings.Contains(string(a.Body), `"id":"u_7"`) || strings.Contains(string(a.Body), "{{") {
		t.Errorf("preview = %+v %s", a, a.Body)
	}
	b, _ := server.PreviewState(rt, "ok", 42, "en_NG", now)
	c, _ := server.PreviewState(rt, "ok", 43, "en_NG", now)
	if string(a.Body) != string(b.Body) {
		t.Errorf("same seed, different bodies:\n%s\n%s", a.Body, b.Body)
	}
	if string(a.Body) == string(c.Body) {
		t.Errorf("a different seed gave the same body: %s", a.Body)
	}
	if _, err := server.PreviewState(rt, "nope", 1, "en", now); err == nil {
		t.Error("an unknown state previewed")
	}
}
