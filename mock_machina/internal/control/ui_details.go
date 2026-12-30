package control

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/demola234/tiny-tools/mock_machina/internal/config"
	"github.com/demola234/tiny-tools/mock_machina/internal/model"
)

// A route's details, and deleting states and routes (Phase 10a, step 5).

type detailsForm struct {
	Base     string
	Route    string
	Method   string
	Path     string
	File     string
	Hash     string
	Summary  string
	Status   string
	Statuses []string
	Backend  string
	Frontend string
	Active   string
	States   []string
	RulesSet bool
	Behavior behaviorFields
	Error    string
	Problems []string
}

type deleteForm struct {
	Base     string
	Route    string
	State    string
	File     string
	Hash     string
	IsActive bool
	Others   []string
	Last     bool
	Error    string
}

func (a *API) detailsForm(r *model.Route) (detailsForm, *failure) {
	hash, err := config.RouteFileHash(a.opts.Dir, r)
	if err != nil {
		return detailsForm{}, &failure{http.StatusInternalServerError, problem{Error: "not_read", Detail: err.Error()}}
	}
	f := detailsForm{
		Base: uiPrefix, Route: r.ID, Method: string(r.Method), Path: r.Path, File: r.Src.File, Hash: hash,
		Summary: r.Summary, Status: string(r.Status), Backend: strings.Join(r.Owners.Backend, ", "),
		Frontend: strings.Join(r.Owners.Frontend, ", "), Active: r.Active, States: r.States.Names(),
		RulesSet: r.Mode != "" && r.Mode != model.ModeActive, Behavior: behaviorFieldsOf(r),
	}
	for _, s := range model.Statuses() {
		f.Statuses = append(f.Statuses, string(s))
	}
	return f, nil
}

func ownerList(text string) []string {
	var out []string
	for name := range strings.SplitSeq(text, ",") {
		if name = strings.TrimSpace(name); name != "" {
			out = append(out, name)
		}
	}
	return out
}

// routeEditFromForm sends only the fields that changed.
func routeEditFromForm(req *http.Request, r *model.Route) config.RouteEdit {
	var e config.RouteEdit
	if s := strings.TrimSpace(req.FormValue("summary")); s != r.Summary {
		e.Summary = &s
	}
	if s := req.FormValue("status"); s != string(r.Status) {
		e.Status = &s
	}
	owners := model.Owners{Backend: ownerList(req.FormValue("backend")), Frontend: ownerList(req.FormValue("frontend"))}
	if !slices.Equal(owners.Backend, r.Owners.Backend) || !slices.Equal(owners.Frontend, r.Owners.Frontend) {
		e.Owners = &owners
	}
	if s := req.FormValue("active"); s != "" && s != r.Active {
		e.Active = &s
	}
	return e
}

func (a *API) editRoute(id string, e config.RouteEdit, hash string, dryRun bool) (config.Edited, *failure) {
	if f := a.writable(); f != nil {
		return config.Edited{}, f
	}
	ed, err := config.EditRoute(a.opts.Dir, id, e, config.EditOptions{ExpectHash: hash, DryRun: dryRun})
	return ed, editFailure(err)
}

func (a *API) deleteState(id, state, active, hash string) (config.Edited, *failure) {
	if f := a.writable(); f != nil {
		return config.Edited{}, f
	}
	if _, _, f := a.lookupState(id, state); f != nil {
		return config.Edited{}, f
	}
	ed, err := config.DeleteState(a.opts.Dir, id, state, active, config.EditOptions{ExpectHash: hash})
	if err == nil {
		a.opts.Memory.Unpin(id)
	}
	return ed, editFailure(err)
}

func (a *API) deleteRoute(id, hash string) (config.Edited, *failure) {
	if f := a.writable(); f != nil {
		return config.Edited{}, f
	}
	if _, f := a.lookupRoute(id); f != nil {
		return config.Edited{}, f
	}
	ed, err := config.DeleteRoute(a.opts.Dir, id, config.EditOptions{ExpectHash: hash})
	if err == nil {
		a.opts.Memory.Unpin(id)
	}
	return ed, editFailure(err)
}

func (a *API) detailsDialog(w http.ResponseWriter, req *http.Request) {
	r, f := a.writableRoute(req.PathValue("id"))
	if f != nil {
		renderFragment(w, "edit-error", failureText(f))
		return
	}
	form, f := a.detailsForm(r)
	if f != nil {
		renderFragment(w, "edit-error", failureText(f))
		return
	}
	renderFragment(w, "route-details", form)
}

func (a *API) writableRoute(id string) (*model.Route, *failure) {
	if f := a.writable(); f != nil {
		return nil, f
	}
	return a.lookupRoute(id)
}

func (a *API) saveDetails(w http.ResponseWriter, req *http.Request) {
	a.detailsFromUI(w, req, false)
}

func (a *API) checkDetails(w http.ResponseWriter, req *http.Request) {
	a.detailsFromUI(w, req, true)
}

func (a *API) detailsFromUI(w http.ResponseWriter, req *http.Request, dryRun bool) {
	r, f := a.lookupRoute(req.PathValue("id"))
	if f != nil {
		renderFragment(w, "edit-error", failureText(f))
		return
	}
	form, _ := a.detailsForm(r)
	form.Hash = req.FormValue("hash")
	form.Summary, form.Status, form.Active = req.FormValue("summary"), req.FormValue("status"), req.FormValue("active")
	form.Backend, form.Frontend = req.FormValue("backend"), req.FormValue("frontend")
	form.Behavior.keep(req)
	e := routeEditFromForm(req, r)
	if err := behaviorsFromForm(req, r, &e); err != nil {
		f = &failure{http.StatusBadRequest, problem{Error: "bad_edit", Detail: err.Error()}}
	} else {
		_, f = a.editRoute(r.ID, e, form.Hash, dryRun)
	}
	switch {
	case dryRun:
		renderFragment(w, "edit-problems", problemLines(f))
	case f != nil:
		form.Error, form.Problems = failureText(f), f.body.Problems
		renderFragment(w, "route-details", form)
	default:
		w.Header().Set("HX-Trigger", "editorDone")
	}
}

func (a *API) deleteStateDialog(w http.ResponseWriter, req *http.Request) {
	r, f := a.writableRoute(req.PathValue("id"))
	if f != nil {
		renderFragment(w, "edit-error", failureText(f))
		return
	}
	renderFragment(w, "delete-state", a.deleteForm(r, req.PathValue("state")))
}

func (a *API) deleteForm(r *model.Route, state string) deleteForm {
	hash, _ := config.RouteFileHash(a.opts.Dir, r)
	d := deleteForm{Base: uiPrefix, Route: r.ID, State: state, File: r.Src.File, Hash: hash, Last: len(r.States) == 1}
	d.IsActive = r.Active == state && (r.Mode == "" || r.Mode == model.ModeActive)
	for _, name := range r.States.Names() {
		if name != state {
			d.Others = append(d.Others, name)
		}
	}
	return d
}

func (a *API) deleteStateFromUI(w http.ResponseWriter, req *http.Request) {
	id, state := req.PathValue("id"), req.PathValue("state")
	if _, f := a.deleteState(id, state, req.FormValue("active"), req.FormValue("hash")); f != nil {
		r, missing := a.lookupRoute(id)
		if missing != nil {
			renderFragment(w, "edit-error", failureText(f))
			return
		}
		d := a.deleteForm(r, state)
		d.Hash, d.Error = req.FormValue("hash"), failureText(f)
		renderFragment(w, "delete-state", d)
		return
	}
	w.Header().Set("HX-Redirect", uiPrefix+"routes/"+id)
}

func (a *API) deleteRouteFromUI(w http.ResponseWriter, req *http.Request) {
	id := req.PathValue("id")
	if _, f := a.deleteRoute(id, req.FormValue("hash")); f != nil {
		r, missing := a.lookupRoute(id)
		if missing != nil {
			renderFragment(w, "edit-error", failureText(f))
			return
		}
		form, _ := a.detailsForm(r)
		form.Error = failureText(f)
		renderFragment(w, "route-details", form)
		return
	}
	w.Header().Set("HX-Redirect", uiPrefix+"routes")
}

type routeEditRequest struct {
	Hash    string  `json:"hash"`
	Summary *string `json:"summary"`
	Status  *string `json:"status"`
	Owners  *struct {
		Backend  []string `json:"backend"`
		Frontend []string `json:"frontend"`
	} `json:"owners"`
	Active *string `json:"active"`
	behaviorRequest
}

func (a *API) patchRoute(w http.ResponseWriter, req *http.Request) {
	var body routeEditRequest
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, problem{Error: "bad_request", Detail: `send the fields to change, like {"status": "agreed"}`})
		return
	}
	if _, f := a.lookupRoute(req.PathValue("id")); f != nil {
		f.writeJSON(w)
		return
	}
	e := config.RouteEdit{Summary: body.Summary, Status: body.Status, Active: body.Active}
	if body.Owners != nil {
		e.Owners = &model.Owners{Backend: body.Owners.Backend, Frontend: body.Owners.Frontend}
	}
	if err := body.apply(&e); err != nil {
		writeJSON(w, http.StatusBadRequest, problem{Error: "bad_edit", Detail: err.Error()})
		return
	}
	ed, f := a.editRoute(req.PathValue("id"), e, body.Hash, req.URL.Query().Get("dry_run") == "1")
	if f != nil {
		f.writeJSON(w)
		return
	}
	writeJSON(w, http.StatusOK, editedView{File: ed.File, Hash: ed.Hash})
}

func (a *API) deleteRouteJSON(w http.ResponseWriter, req *http.Request) {
	ed, f := a.deleteRoute(req.PathValue("id"), req.URL.Query().Get("hash"))
	if f != nil {
		f.writeJSON(w)
		return
	}
	writeJSON(w, http.StatusOK, editedView{File: ed.File, Hash: ed.Hash})
}

func (a *API) deleteStateJSON(w http.ResponseWriter, req *http.Request) {
	q := req.URL.Query()
	ed, f := a.deleteState(req.PathValue("id"), req.PathValue("state"), q.Get("active"), q.Get("hash"))
	if f != nil {
		f.writeJSON(w)
		return
	}
	writeJSON(w, http.StatusOK, editedView{File: ed.File, Hash: ed.Hash})
}
