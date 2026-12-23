package server_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
	"github.com/demola234/tiny-tools/mock_machina/internal/server"
)

func TestRefuseHTML(t *testing.T) {
	t.Parallel()

	page := func(ct, body string) *model.State {
		return &model.State{Body: model.Body{ContentType: ct, Data: []byte(body)}}
	}
	p := &model.Project{Routes: []*model.Route{
		{ID: "a.html", Method: model.MethodGet, Path: "/html", Mode: model.ModeActive, Active: "ok", States: model.States{{Name: "ok", State: page("text/html; charset=utf-8", "<h1>log in</h1>")}}},
		{ID: "a.sniffed", Method: model.MethodGet, Path: "/sniffed", Mode: model.ModeActive, Active: "ok", States: model.States{{Name: "ok", State: page("", "<!doctype html><title>x</title>")}}},
		{ID: "a.svg", Method: model.MethodGet, Path: "/svg", Mode: model.ModeActive, Active: "ok", States: model.States{{Name: "ok", State: page("image/svg+xml", "<svg/>")}}},
		{ID: "a.json", Method: model.MethodGet, Path: "/json", Mode: model.ModeActive, Active: "ok", States: model.States{{Name: "ok", State: page("application/json", `{"ok":true}`)}}},
	}}
	for refuse, want := range map[bool]map[string]int{
		true:  {"/html": 403, "/sniffed": 403, "/svg": 403, "/json": 200},
		false: {"/html": 200, "/sniffed": 200, "/svg": 200, "/json": 200},
	} {
		h, err := server.New(p, server.Options{RefuseHTML: refuse})
		if err != nil {
			t.Fatal(err)
		}
		for path, status := range want {
			checkRefused(t, h, refuse, path, status)
		}
	}
}

func checkRefused(t *testing.T, h http.Handler, refuse bool, path string, status int) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), "GET", path, nil))
	if rec.Code != status {
		t.Errorf("RefuseHTML %v, GET %s = %d, want %d", refuse, path, rec.Code, status)
	}
	if !refuse {
		return
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("RefuseHTML, GET %s: no nosniff", path)
	}
	if status == http.StatusForbidden && rec.Header().Get("Content-Type") != "application/json" {
		t.Errorf("refused %s answered as %q", path, rec.Header().Get("Content-Type"))
	}
}
