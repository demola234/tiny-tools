package control

import (
	"cmp"
	"encoding/json"
	"net/http"
	"slices"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
)

// The Serve toggle (Phase 11, P11-1): where a route's answers come from,
// set in memory like a pin.

// backend is the real backend requests can go to, "" when there's none.
func (a *API) backend() string {
	return cmp.Or(a.opts.Proxy, a.project.Load().Config.Proxy)
}

// serveView says where a route's answers come from now.
type serveView struct {
	// Serve is the route's file setting; Override the runtime one, if any.
	Serve    string `json:"serve"`
	Override string `json:"override,omitempty"`
	// Backend is true when requests go to the real backend now.
	Backend bool `json:"backend"`
}

func (a *API) serveOf(r *model.Route) serveView {
	override := a.opts.Memory.ServeOverride(r.ID)
	return serveView{
		Serve: string(cmp.Or(r.Serve, model.ServeMock)), Override: string(override),
		Backend: a.backend() != "" && r.FromBackend(override),
	}
}

// setServe sets or clears (mode "") a route's runtime serve.
func (a *API) setServe(id string, mode model.Serve) (routeView, *failure) {
	r, f := a.lookupRoute(id)
	if f != nil {
		return routeView{}, f
	}
	switch {
	case !servable(r):
		return routeView{}, &failure{http.StatusBadRequest, problem{Error: "not_servable", Route: r.ID, Detail: "only HTTP routes can be sent to the real backend"}}
	case mode == "":
		a.opts.Memory.ClearServe(r.ID)
	case !slices.Contains(model.ServeModes(), mode):
		return routeView{}, &failure{http.StatusBadRequest, problem{Error: "bad_serve", Detail: `serve is "mock", "proxy" or "auto"`}}
	case mode != model.ServeMock && a.backend() == "":
		return routeView{}, &failure{http.StatusConflict, problem{Error: "no_backend", Detail: "there's no real backend: set proxy in config.yaml or start with --proxy"}}
	default:
		a.opts.Memory.SetServe(r.ID, mode)
	}
	return a.view(r), nil
}

// servable is whether a route can be served from the real backend.
func servable(r *model.Route) bool {
	return r.Method != model.MethodGRPC && r.Method != model.MethodGraphQL && !r.Method.Stream() && r.Method != model.MethodCRUD
}

func (a *API) putServe(w http.ResponseWriter, req *http.Request) {
	var body struct {
		Serve string `json:"serve"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body.Serve == "" {
		writeJSON(w, http.StatusBadRequest, problem{Error: "bad_request", Detail: `send {"serve": "proxy"}: mock, proxy or auto`})
		return
	}
	v, f := a.setServe(req.PathValue("id"), model.Serve(body.Serve))
	if f != nil {
		f.writeJSON(w)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *API) deleteServe(w http.ResponseWriter, req *http.Request) {
	v, f := a.setServe(req.PathValue("id"), "")
	if f != nil {
		f.writeJSON(w)
		return
	}
	writeJSON(w, http.StatusOK, v)
}
