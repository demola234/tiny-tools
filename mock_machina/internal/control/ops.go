package control

import (
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"

	"github.com/demola234/tiny-tools/mock_machina/internal/config"
	"github.com/demola234/tiny-tools/mock_machina/internal/model"
	"github.com/demola234/tiny-tools/mock_machina/internal/server"
)

type failure struct {
	status int
	body   problem
}

func (f *failure) writeJSON(w http.ResponseWriter) { writeJSON(w, f.status, f.body) }

type routeView struct {
	ID        string      `json:"id"`
	Method    string      `json:"method"`
	Path      string      `json:"path"`
	Operation string      `json:"operation,omitempty"`
	Mode      string      `json:"mode"`
	Active    string      `json:"active"`
	States    []string    `json:"states"`
	Pinned    string      `json:"pinned,omitempty"`
	Calls     int         `json:"calls,omitempty"`
	Owners    *ownersView `json:"owners,omitempty"`
	Serve     *serveView  `json:"serve,omitempty"`
}

type ownersView struct {
	Backend  []string `json:"backend,omitempty"`
	Frontend []string `json:"frontend,omitempty"`
}

func owners(r *model.Route) *ownersView {
	if r.Owners.IsZero() {
		return nil
	}
	return &ownersView{Backend: r.Owners.Backend, Frontend: r.Owners.Frontend}
}

func (a *API) view(r *model.Route) routeView {
	pinned, _ := a.opts.Memory.Pinned(r.ID)
	return routeView{
		ID: r.ID, Method: string(r.Method), Path: r.Path, Operation: r.Operation,
		Mode: string(r.Mode), Active: r.Active, States: r.States.Names(), Pinned: pinned,
		Calls: a.opts.Memory.Calls(r.ID), Owners: owners(r), Serve: a.serveFor(r),
	}
}

// serveFor is where an HTTP route's answers come from, nil for routes that
// can't use the real backend.
func (a *API) serveFor(r *model.Route) *serveView {
	if !servable(r) {
		return nil
	}
	v := a.serveOf(r)
	return &v
}

func (a *API) routeViews() []routeView {
	rs := a.project.Load().Routes
	views := make([]routeView, len(rs))
	for i, r := range rs {
		views[i] = a.view(r)
	}
	return views
}

func (a *API) lookupRoute(id string) (*model.Route, *failure) {
	p := a.project.Load()
	if r, ok := p.Route(id); ok {
		return r, nil
	}
	ids := make([]string, len(p.Routes))
	for i, r := range p.Routes {
		ids[i] = r.ID
	}
	return nil, &failure{http.StatusNotFound, problem{Error: "unknown_route", Route: id, Hint: hint(id, ids)}}
}

func (a *API) setState(id, state string, persist bool) (routeView, *failure) {
	r, f := a.lookupRoute(id)
	if f != nil {
		return routeView{}, f
	}
	if _, ok := r.States.Get(state); !ok {
		names := r.States.Names()
		return routeView{}, &failure{http.StatusBadRequest, problem{Error: "unknown_state", Route: r.ID, State: state, Valid: names, Hint: hint(state, names)}}
	}
	if !persist {
		a.opts.Memory.Pin(r.ID, state)
		return a.view(r), nil
	}
	if f := a.writable(); f != nil {
		return routeView{}, f
	}
	if _, err := config.SetActive(a.opts.Dir, r.ID, state); err != nil {
		return routeView{}, &failure{http.StatusConflict, problem{Error: "not_saved", Detail: err.Error()}}
	}
	a.opts.Memory.Unpin(r.ID)
	v := a.view(r)
	v.Active = state
	return v, nil
}

func (a *API) unpinRoute(id string) (routeView, *failure) {
	r, f := a.lookupRoute(id)
	if f != nil {
		return routeView{}, f
	}
	a.opts.Memory.Unpin(r.ID)
	return a.view(r), nil
}

func (a *API) resetAll() {
	a.opts.Memory.Reset()
	a.events.clear()
	a.metrics.reset()
}

type requestsView struct {
	Total    int     `json:"total"`
	Errors   int     `json:"errors"`
	Requests []event `json:"requests"`
}

func (a *API) requestsView() requestsView {
	total, errs := a.events.counts()
	return requestsView{Total: total, Errors: errs, Requests: a.events.recent()}
}

type routeCoverage struct {
	ID       string   `json:"id"`
	Method   string   `json:"method"`
	Path     string   `json:"path"`
	Served   []string `json:"served"`
	Unserved []string `json:"unserved"`
}

type coverageView struct {
	Served        int             `json:"served"`
	Total         int             `json:"total"`
	Percent       int             `json:"percent"`
	Unseen        int             `json:"unseen"`
	ErrorServed   int             `json:"error_served"`
	ErrorTotal    int             `json:"error_total"`
	RoutesCovered int             `json:"routes_covered"`
	RoutesTotal   int             `json:"routes_total"`
	Routes        []routeCoverage `json:"routes"`
}

// errorState reports whether a state answers with an error: a status of 400
// or above, a gRPC code other than OK, or a fault. It's the same test the
// request counts use, applied to the state instead of a request.
func errorState(st *model.State) bool {
	return st.Status >= 400 || st.GRPC.Code != "" && st.GRPC.Code != "OK" || st.Fault != nil
}

func (a *API) coverageView() coverageView {
	rs := a.project.Load().Routes
	v := coverageView{Routes: make([]routeCoverage, len(rs)), RoutesTotal: len(rs)}
	for i, r := range rs {
		rc := a.routeCoverage(r, &v)
		v.Served += len(rc.Served)
		v.Total += len(rc.Served) + len(rc.Unserved)
		if len(rc.Unserved) == 0 {
			v.RoutesCovered++
		}
		v.Routes[i] = rc
	}
	v.Unseen = v.Total - v.Served
	if v.Total > 0 {
		v.Percent = v.Served * 100 / v.Total
	}
	return v
}

type unseenView struct {
	Route string `json:"route"`
	State string `json:"state"`
}

// serveNextUnseen pins the first state nobody has seen yet: routes in id
// order, then states in file order (G-2). Other pins stay as they are.
func (a *API) serveNextUnseen() (unseenView, *failure) {
	for _, r := range a.project.Load().Routes {
		for _, name := range r.States.Names() {
			if !a.opts.Memory.Served(r.ID, name) {
				a.opts.Memory.Pin(r.ID, name)
				return unseenView{Route: r.ID, State: name}, nil
			}
		}
	}
	return unseenView{}, &failure{http.StatusNotFound, problem{Error: "nothing_unseen", Detail: "every state has been served; reset to start again"}}
}

// routeCoverage lists one route's served and unserved states, and adds its
// error states to v's error counts.
func (a *API) routeCoverage(r *model.Route, v *coverageView) routeCoverage {
	rc := routeCoverage{ID: r.ID, Method: string(r.Method), Path: r.Path, Served: []string{}, Unserved: []string{}}
	for _, s := range r.States {
		served := a.opts.Memory.Served(r.ID, s.Name)
		if served {
			rc.Served = append(rc.Served, s.Name)
		} else {
			rc.Unserved = append(rc.Unserved, s.Name)
		}
		if errorState(s.State) {
			v.ErrorTotal++
			if served {
				v.ErrorServed++
			}
		}
	}
	return rc
}

// writable refuses an action that writes files when the mock is hosted.
func (a *API) writable() *failure {
	if a.opts.Hosted {
		return &failure{http.StatusForbidden, problem{Error: "hosted", Detail: "this mock is hosted, so its files come from a deployed commit; change them in the repository instead"}}
	}
	return nil
}

type crudCollection struct {
	cfg    *model.CRUD
	routes []string
}

func (a *API) crudCollections() ([]string, map[string]*crudCollection) {
	var names []string
	byName := map[string]*crudCollection{}
	for _, r := range a.project.Load().Routes {
		if r.CRUD == nil {
			continue
		}
		c, ok := byName[r.CRUD.Collection]
		if !ok {
			c = &crudCollection{cfg: r.CRUD}
			byName[r.CRUD.Collection] = c
			names = append(names, r.CRUD.Collection)
		}
		c.routes = append(c.routes, string(r.Method)+" "+r.Path)
	}
	return names, byName
}

type collectionView struct {
	Name    string   `json:"name"`
	IDField string   `json:"id_field"`
	Seed    string   `json:"seed,omitempty"`
	Routes  []string `json:"routes"`
	Count   int      `json:"count"`
}

type collectionDetail struct {
	collectionView
	Items []json.RawMessage `json:"items"`
}

func viewCollection(c *crudCollection, count int) collectionView {
	v := collectionView{Name: c.cfg.Collection, IDField: c.cfg.IDField, Routes: c.routes, Count: count}
	if c.cfg.Data != nil {
		v.Seed = "data/" + c.cfg.Collection + ".json"
	}
	return v
}

func (a *API) collectionViews() []collectionView {
	names, byName := a.crudCollections()
	views := make([]collectionView, len(names))
	for i, name := range names {
		c := byName[name]
		views[i] = viewCollection(c, len(a.opts.Memory.Items(c.cfg)))
	}
	return views
}

func (a *API) lookupCollection(name string) (*crudCollection, *failure) {
	names, byName := a.crudCollections()
	if c, ok := byName[name]; ok {
		return c, nil
	}
	return nil, &failure{http.StatusNotFound, problem{Error: "unknown_collection", Collection: name, Hint: hint(name, names)}}
}

func (a *API) collectionDetail(name string) (collectionDetail, *failure) {
	c, f := a.lookupCollection(name)
	if f != nil {
		return collectionDetail{}, f
	}
	items := a.opts.Memory.Items(c.cfg)
	return collectionDetail{viewCollection(c, len(items)), items}, nil
}

func (a *API) addItem(name string, body []byte) (json.RawMessage, *failure) {
	c, f := a.lookupCollection(name)
	if f != nil {
		return nil, f
	}
	item, err := a.opts.Memory.AddItem(c.cfg, body)
	switch {
	case err == nil:
		return item, nil
	case errors.Is(err, server.ErrConflict):
		return nil, &failure{http.StatusConflict, problem{Error: "conflict", Collection: c.cfg.Collection, Detail: err.Error()}}
	case errors.Is(err, server.ErrCollectionFull):
		return nil, &failure{http.StatusInsufficientStorage, problem{Error: "collection_full", Collection: c.cfg.Collection, Detail: err.Error()}}
	default:
		return nil, &failure{http.StatusBadRequest, problem{Error: "invalid_body", Collection: c.cfg.Collection, Detail: "send one JSON object, like {\"sku\": \"TEE\"}"}}
	}
}

// updateItem replaces an item, as PUT on the collection's CRUD route does.
// Memory only, never data/.
func (a *API) updateItem(name, id string, body []byte) (json.RawMessage, *failure) {
	c, f := a.lookupCollection(name)
	if f != nil {
		return nil, f
	}
	item, err := a.opts.Memory.UpdateItem(c.cfg, id, body)
	switch {
	case err == nil:
		return item, nil
	case errors.Is(err, server.ErrUnknownItem):
		return nil, &failure{http.StatusNotFound, problem{Error: "unknown_item", Collection: c.cfg.Collection, ID: id}}
	default:
		return nil, &failure{http.StatusBadRequest, problem{Error: "invalid_body", Collection: c.cfg.Collection, Detail: "send one JSON object, like {\"sku\": \"TEE\"}"}}
	}
}

func (a *API) removeItem(name, id string) *failure {
	c, f := a.lookupCollection(name)
	if f != nil {
		return f
	}
	if !a.opts.Memory.DeleteItem(c.cfg, id) {
		return &failure{http.StatusNotFound, problem{Error: "unknown_item", Collection: c.cfg.Collection, ID: id}}
	}
	return nil
}

type scenarioState struct {
	Route string `json:"route"`
	State string `json:"state"`
}

type scenarioView struct {
	Name        string          `json:"name"`
	Title       string          `json:"title,omitempty"`
	Description string          `json:"description,omitempty"`
	States      []scenarioState `json:"states"`
}

type scenariosView struct {
	Applied   string         `json:"applied,omitempty"`
	Scenarios []scenarioView `json:"scenarios"`
}

func (a *API) scenariosView() scenariosView {
	list := a.project.Load().Scenarios
	v := scenariosView{Applied: a.opts.Memory.Applied(), Scenarios: make([]scenarioView, len(list))}
	for i, s := range list {
		states := make([]scenarioState, len(s.States))
		for j, st := range s.States {
			states[j] = scenarioState(st)
		}
		v.Scenarios[i] = scenarioView{Name: s.Name, Title: s.Title, Description: s.Description, States: states}
	}
	return v
}

func (a *API) applyScenario(name string) (scenariosView, *failure) {
	p := a.project.Load()
	s, ok := p.Scenario(name)
	if !ok {
		names := make([]string, len(p.Scenarios))
		for i, s := range p.Scenarios {
			names[i] = s.Name
		}
		return scenariosView{}, &failure{http.StatusNotFound, problem{Error: "unknown_scenario", Scenario: name, Hint: hint(name, names)}}
	}
	a.opts.Memory.ApplyScenario(s)
	return a.scenariosView(), nil
}

type savedScenario struct {
	Name   string `json:"name"`
	File   string `json:"file"`
	States int    `json:"states"`
}

// saveScenario writes the current pins to scenarios/<name>.yaml (G-3). The
// file reaches the project through the next hot reload, like any other edit.
func (a *API) saveScenario(name, title, description string) (savedScenario, *failure) {
	if f := a.writable(); f != nil {
		return savedScenario{}, f
	}
	pins := a.opts.Memory.Pins()
	states := make([]model.ScenarioState, 0, len(pins))
	for _, id := range slices.Sorted(maps.Keys(pins)) {
		states = append(states, model.ScenarioState{Route: id, State: pins[id]})
	}
	file, err := config.SaveScenario(a.opts.Dir, config.NewScenario{Name: name, Title: title, Description: description, States: states, Network: a.opts.Memory.Network()})
	switch {
	case err == nil:
		return savedScenario{Name: name, File: file, States: len(states)}, nil
	case errors.Is(err, config.ErrScenarioEmpty):
		return savedScenario{}, &failure{http.StatusBadRequest, problem{Error: "no_pins", Detail: "nothing is pinned and the network is normal; pin a state on each route the scenario should cover, or pick a network, then save"}}
	case errors.Is(err, config.ErrScenarioName):
		return savedScenario{}, &failure{http.StatusBadRequest, problem{Error: "bad_name", Scenario: name, Detail: "use lowercase letters, digits and dashes, like checkout-fails"}}
	case errors.Is(err, config.ErrScenarioExists):
		return savedScenario{}, &failure{http.StatusConflict, problem{Error: "exists", Scenario: name, Detail: "scenarios/" + name + ".yaml already exists; pick another name"}}
	default:
		return savedScenario{}, &failure{http.StatusInternalServerError, problem{Error: "not_saved", Detail: err.Error()}}
	}
}
