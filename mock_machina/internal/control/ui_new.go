package control

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/demola234/tiny-tools/mock_machina/internal/config"
)

// New routes and new states (Phase 10a, step 4), through config.AddRoute and
// config.AddStateWith, so they're linted before they're written, like
// mockmachina add.

var newMethods = []string{"GET", "POST", "PUT", "PATCH", "DELETE"}

type routeChoice struct {
	ID       string
	Label    string
	Selected bool
}

type newForm struct {
	Base     string
	Kind     string // "route" or "state"
	Methods  []string
	Routes   []routeChoice
	Faults   []string
	Method   string
	Path     string
	Name     string
	Summary  string
	Route    string
	State    string
	Status   string
	Latency  string
	Jitter   string
	Fault    string
	Headers  string
	Body     string
	Problems []string
	Error    string
}

func (a *API) newForm(kind string, req *http.Request) newForm {
	f := newForm{Base: uiPrefix, Kind: kind, Methods: newMethods, Faults: faultTypes, Method: "GET", State: "ok"}
	if kind == "route" {
		f.State = "success"
	}
	route := req.FormValue("route")
	for _, r := range a.project.Load().Routes {
		label := string(r.Method) + " " + r.Path
		if r.Operation != "" {
			label = string(r.Method) + " " + r.Operation
		}
		f.Routes = append(f.Routes, routeChoice{ID: r.ID, Label: label, Selected: r.ID == route})
	}
	f.Route = route
	return f
}

func (f *newForm) keep(req *http.Request) {
	for field, into := range map[string]*string{
		"method": &f.Method, "path": &f.Path, "name": &f.Name, "summary": &f.Summary, "route": &f.Route,
		"state": &f.State, "status": &f.Status, "latency": &f.Latency, "jitter": &f.Jitter,
		"fault": &f.Fault, "headers": &f.Headers, "body": &f.Body,
	} {
		if req.Form.Has(field) {
			*into = req.FormValue(field)
		}
	}
	for i := range f.Routes {
		f.Routes[i].Selected = f.Routes[i].ID == f.Route
	}
}

// newStateFromForm reads the state fields both dialogs share.
func newStateFromForm(req *http.Request) (config.NewState, error) {
	st := config.NewState{Name: strings.TrimSpace(req.FormValue("state")), Fault: req.FormValue("fault")}
	if s := strings.TrimSpace(req.FormValue("status")); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil {
			return st, &formError{"status " + strconv.Quote(s) + " isn't a number"}
		}
		st.Status = n
	}
	var err error
	if st.Latency, err = parseDuration("latency", req.FormValue("latency")); err != nil {
		return st, err
	}
	if st.Jitter, err = parseDuration("jitter", req.FormValue("jitter")); err != nil {
		return st, err
	}
	headers, err := parseHeaderLines(req.FormValue("headers"))
	if err != nil {
		return st, err
	}
	if len(headers) > 0 {
		st.Headers = headers
	}
	if body := strings.TrimSpace(req.FormValue("body")); body != "" {
		st.Body = json.RawMessage(body)
	}
	return st, nil
}

type formError struct{ msg string }

func (e *formError) Error() string { return e.msg }

func (a *API) addRoute(method, path string, opts config.AddOptions) (config.Added, *failure) {
	if f := a.writable(); f != nil {
		return config.Added{}, f
	}
	added, err := config.AddRoute(a.opts.Dir, strings.ToUpper(strings.TrimSpace(method)), strings.TrimSpace(path), opts)
	return added, editFailure(err)
}

func (a *API) addState(route string, st config.NewState, dryRun bool) (config.AddedState, *failure) {
	if f := a.writable(); f != nil {
		return config.AddedState{}, f
	}
	if _, f := a.lookupRoute(route); f != nil {
		return config.AddedState{}, f
	}
	added, err := config.AddStateWith(a.opts.Dir, route, st, dryRun)
	return added, editFailure(err)
}

func (a *API) newRouteForm(w http.ResponseWriter, req *http.Request) {
	if f := a.writable(); f != nil {
		renderFragment(w, "edit-error", failureText(f))
		return
	}
	renderFragment(w, "new-route", a.newForm("route", req))
}

func (a *API) newStateForm(w http.ResponseWriter, req *http.Request) {
	if f := a.writable(); f != nil {
		renderFragment(w, "edit-error", failureText(f))
		return
	}
	renderFragment(w, "new-state", a.newForm("state", req))
}

func (a *API) saveNewRoute(w http.ResponseWriter, req *http.Request) {
	a.newRouteFromUI(w, req, false)
}

func (a *API) checkNewRoute(w http.ResponseWriter, req *http.Request) {
	a.newRouteFromUI(w, req, true)
}

func (a *API) saveNewState(w http.ResponseWriter, req *http.Request) {
	a.newStateFromUI(w, req, false)
}

func (a *API) checkNewState(w http.ResponseWriter, req *http.Request) {
	a.newStateFromUI(w, req, true)
}

func (a *API) newRouteFromUI(w http.ResponseWriter, req *http.Request, dryRun bool) {
	form := a.newForm("route", req)
	_ = req.ParseForm()
	form.keep(req)
	st, err := newStateFromForm(req)
	var f *failure
	if err != nil {
		f = &failure{http.StatusBadRequest, problem{Error: "bad_edit", Detail: err.Error()}}
	} else {
		opts := config.AddOptions{Name: strings.TrimSpace(form.Name), Summary: strings.TrimSpace(form.Summary), States: []config.NewState{st}, DryRun: dryRun}
		_, f = a.addRoute(form.Method, form.Path, opts)
	}
	a.answerNew(w, "new-route", form, f, dryRun)
}

func (a *API) newStateFromUI(w http.ResponseWriter, req *http.Request, dryRun bool) {
	form := a.newForm("state", req)
	_ = req.ParseForm()
	form.keep(req)
	st, err := newStateFromForm(req)
	var f *failure
	if err != nil {
		f = &failure{http.StatusBadRequest, problem{Error: "bad_edit", Detail: err.Error()}}
	} else {
		_, f = a.addState(form.Route, st, dryRun)
	}
	a.answerNew(w, "new-state", form, f, dryRun)
}

// answerNew sends a dialog's answer: the problems for a check, the form again
// for a failed save, or a closed dialog for a good one.
func (*API) answerNew(w http.ResponseWriter, tmpl string, form newForm, f *failure, dryRun bool) {
	switch {
	case dryRun:
		renderFragment(w, "edit-problems", problemLines(f))
	case f != nil:
		form.Error, form.Problems = failureText(f), f.body.Problems
		renderFragment(w, tmpl, form)
	default:
		w.Header().Set("HX-Trigger", "editorDone")
		w.WriteHeader(http.StatusOK)
	}
}

type newStateRequest struct {
	Name    string            `json:"name"`
	Status  int               `json:"status"`
	Latency string            `json:"latency"`
	Jitter  string            `json:"jitter"`
	Fault   string            `json:"fault"`
	Headers map[string]string `json:"headers"`
	Body    json.RawMessage   `json:"body"`
}

func (r newStateRequest) state() (config.NewState, error) {
	st := config.NewState{Name: r.Name, Status: r.Status, Fault: r.Fault, Headers: r.Headers, Body: r.Body}
	var err error
	if st.Latency, err = parseDuration("latency", r.Latency); err != nil {
		return st, err
	}
	st.Jitter, err = parseDuration("jitter", r.Jitter)
	return st, err
}

type newRouteRequest struct {
	Method  string            `json:"method"`
	Path    string            `json:"path"`
	Name    string            `json:"name"`
	Summary string            `json:"summary"`
	States  []newStateRequest `json:"states"`
}

func (a *API) postRoute(w http.ResponseWriter, req *http.Request) {
	var body newRouteRequest
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body.Method == "" || body.Path == "" {
		writeJSON(w, http.StatusBadRequest, problem{Error: "bad_request", Detail: `send {"method": "GET", "path": "/users", "states": [{"name": "ok", "body": []}]}`})
		return
	}
	opts := config.AddOptions{Name: body.Name, Summary: body.Summary, DryRun: req.URL.Query().Get("dry_run") == "1"}
	for _, s := range body.States {
		st, err := s.state()
		if err != nil {
			writeJSON(w, http.StatusBadRequest, problem{Error: "bad_edit", Detail: err.Error()})
			return
		}
		opts.States = append(opts.States, st)
	}
	added, f := a.addRoute(body.Method, body.Path, opts)
	if f != nil {
		f.writeJSON(w)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": added.ID, "file": added.File, "created_file": added.CreatedFile})
}

func (a *API) postState(w http.ResponseWriter, req *http.Request) {
	var body newStateRequest
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body.Name == "" {
		writeJSON(w, http.StatusBadRequest, problem{Error: "bad_request", Detail: `send {"name": "empty", "status": 200, "body": []}`})
		return
	}
	st, err := body.state()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, problem{Error: "bad_edit", Detail: err.Error()})
		return
	}
	added, f := a.addState(req.PathValue("id"), st, req.URL.Query().Get("dry_run") == "1")
	if f != nil {
		f.writeJSON(w)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"file": added.File, "line": added.Line, "body_file": added.BodyFile})
}
