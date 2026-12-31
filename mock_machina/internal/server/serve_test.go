package server_test

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
	"github.com/demola234/tiny-tools/mock_machina/internal/server"
)

func TestServe_Modes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		serve    model.Serve
		status   model.Status
		override model.Serve
		state    string
		backend  bool
	}{
		{"mock", model.ServeMock, "", "", "", false},
		{"proxy", model.ServeProxy, "", "", "", true},
		{"auto, implemented", model.ServeAuto, model.StatusImplemented, "", "", true},
		{"auto, agreed", model.ServeAuto, model.StatusAgreed, "", "", false},
		{"auto, no status", model.ServeAuto, "", "", "", false},
		{"override to proxy", model.ServeMock, "", model.ServeProxy, "", true},
		{"override to mock", model.ServeProxy, "", model.ServeMock, "", false},
		{"override to auto", model.ServeMock, model.StatusImplemented, model.ServeAuto, "", true},
		{"a state header still mocks", model.ServeProxy, "", "", "found", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			target, _ := backend(t)
			p := usersProject()
			p.Routes[0].Serve, p.Routes[0].Status = tc.serve, tc.status
			mem := server.NewMemory()
			if tc.override != "" {
				mem.SetServe("users.get", tc.override)
			}
			h, err := server.New(p, server.Options{Proxy: target, Memory: mem})
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequestWithContext(t.Context(), "GET", "/users/u_1", nil)
			if tc.state != "" {
				req.Header.Set("X-Mock-State", tc.state)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if got := strings.HasPrefix(rec.Body.String(), "backend "); got != tc.backend {
				t.Errorf("from the backend = %v, want %v (%d %s)", got, tc.backend, rec.Code, rec.Body)
			}
		})
	}
}

func TestServe_ResetClearsTheOverride(t *testing.T) {
	t.Parallel()

	mem := server.NewMemory()
	mem.SetServe("users.get", model.ServeProxy)
	mem.Reset()
	if got := mem.ServeOverride("users.get"); got != "" {
		t.Errorf("after reset the override is %q", got)
	}
}
