package control

import (
	"net/http"

	"github.com/demola234/tiny-tools/mock_machina/internal/docs"
	"github.com/demola234/tiny-tools/mock_machina/internal/openapi"
)

// mountDocs serves Swagger UI and the OpenAPI file for the project in
// memory, so a hot reload shows up on the next request (G-5). They live
// outside the dashboard, so its Content Security Policy doesn't block
// Swagger UI's own script, but under the control API's access rules.
func (a *API) mountDocs() {
	a.mux.HandleFunc("GET "+prefix+"healthz", a.healthz)
	a.mux.HandleFunc("GET "+prefix+"postman.json", a.postman(false))
	a.mux.HandleFunc("GET "+prefix+"postman-environment.json", a.postman(true))
	a.mux.HandleFunc("GET "+prefix+"metrics", func(w http.ResponseWriter, _ *http.Request) {
		a.metrics.write(w, len(a.project.Load().Routes))
	})
	a.mux.Handle("GET "+prefix+"docs/", http.StripPrefix(prefix+"docs", docs.Handler(a.name(), a.openAPI)))
	a.mux.Handle("GET "+prefix+"docs", http.RedirectHandler(prefix+"docs/", http.StatusMovedPermanently))
	a.mux.HandleFunc("GET "+prefix+"openapi.yaml", func(w http.ResponseWriter, _ *http.Request) {
		data, err := a.openAPI()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, problem{Error: "export_failed", Detail: err.Error()})
			return
		}
		w.Header().Set("Content-Type", "application/yaml")
		w.Header().Set("Content-Disposition", `attachment; filename="openapi.yaml"`)
		_, _ = w.Write(data)
	})
}

// healthz tells a hosting platform the mock is up. It answers anyone, like
// the dashboard's static files, and says nothing about the project beyond
// how many routes it serves.
func (a *API) healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "routes": len(a.project.Load().Routes)})
}

func (a *API) openAPI() ([]byte, error) {
	return openapi.Export(a.project.Load(), openapi.Info{Title: a.name()})
}

func (a *API) name() string {
	if a.opts.Name == "" {
		return "MockMachina"
	}
	return a.opts.Name
}
