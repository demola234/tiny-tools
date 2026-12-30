package control

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/demola234/tiny-tools/mock_machina/internal/config"
	"github.com/demola234/tiny-tools/mock_machina/internal/model"
)

// Editing a state (Phase 10a, step 3). The form is fetched into the
// #editor dialog, which lives outside #app so a live reload doesn't close
// it. It only sends the fields that changed, so an untouched body keeps its
// formatting, and it carries the file's hash so an edit made in an editor
// meanwhile isn't overwritten (P10-3).

var faultTypes = []string{"", string(model.FaultTimeout), string(model.FaultReset), string(model.FaultTruncated)}

type stateForm struct {
	Base         string
	Route        string
	Method       string
	Path         string
	State        string
	File         string
	Hash         string
	Status       string
	Latency      string
	Jitter       string
	Fault        string
	Faults       []string
	Headers      string
	Body         string
	BodyEditable bool
	BodyNote     string
	Speed        string
	UploadSpeed  string
	TakesUploads bool
	Problems     []string
	Error        string
}

func (a *API) stateForm(r *model.Route, name string) (stateForm, *failure) {
	st, ok := r.States.Get(name)
	if !ok {
		names := r.States.Names()
		return stateForm{}, &failure{http.StatusNotFound, problem{Error: "unknown_state", Route: r.ID, State: name, Valid: names, Hint: hint(name, names)}}
	}
	hash, err := config.RouteFileHash(a.opts.Dir, r)
	if err != nil {
		return stateForm{}, &failure{http.StatusInternalServerError, problem{Error: "not_read", Detail: err.Error()}}
	}
	f := stateForm{
		Base: uiPrefix, Route: r.ID, Method: string(r.Method), Path: r.Path, State: name, File: r.Src.File, Hash: hash,
		Faults: faultTypes, Headers: headerLines(st.Headers),
	}
	if st.Status != 0 {
		f.Status = strconv.Itoa(st.Status)
	}
	if st.Latency != 0 {
		f.Latency = st.Latency.String()
	}
	if st.Jitter != 0 {
		f.Jitter = st.Jitter.String()
	}
	if st.Fault != nil {
		f.Fault = string(st.Fault.Type)
	}
	f.Body, f.BodyEditable, f.BodyNote = editableBody(st)
	f.Speed, f.UploadSpeed, f.TakesUploads = speedText(st.Speed), uploadSpeedText(st.UploadSpeed), takesUploads(r.Method)
	return f, nil
}

// editableBody gives a state's body as indented JSON, or says why it can't be
// edited here.
func editableBody(st *model.State) (string, bool, string) {
	switch data := bytes.TrimSpace(st.Body.Data); {
	case st.Body.Generate:
		return "", false, "generated from the response schema; edit the schema, or give the state a body in its file"
	case len(data) == 0:
		return "", true, ""
	case !utf8.Valid(data) || !json.Valid(data):
		return "", false, "not JSON; edit it in its file"
	default:
		var b bytes.Buffer
		_ = json.Indent(&b, data, "", "  ")
		note := ""
		if st.Body.File != "" {
			note = "kept in " + st.Body.File + ", which the save writes"
		}
		return b.String(), true, note
	}
}

func headerLines(h map[string]string) string {
	var b strings.Builder
	for _, k := range slices.Sorted(maps.Keys(h)) {
		fmt.Fprintf(&b, "%s: %s\n", k, h[k])
	}
	return b.String()
}

func parseHeaderLines(text string) (map[string]string, error) {
	h := map[string]string{}
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		name, value, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(name) == "" {
			return nil, fmt.Errorf("header %q needs a name and a value, like Cache-Control: no-store", line)
		}
		h[strings.TrimSpace(name)] = strings.TrimSpace(value)
	}
	return h, nil
}

func parseDuration(field, text string) (time.Duration, error) {
	if strings.TrimSpace(text) == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(strings.TrimSpace(text))
	if err != nil || d < 0 {
		return 0, fmt.Errorf("%s %q isn't a duration, like 300ms or 2s", field, text)
	}
	return d, nil
}

// stateEditFromForm turns the form into an edit of only the fields that
// differ from the state as it is.
func stateEditFromForm(req *http.Request, st *model.State) (config.StateEdit, error) {
	var e config.StateEdit
	if err := formStatus(req, st, &e); err != nil {
		return e, err
	}
	if err := formLatency(req, st, &e); err != nil {
		return e, err
	}
	fault, current := req.FormValue("fault"), ""
	if st.Fault != nil {
		current = string(st.Fault.Type)
	}
	if fault != current {
		e.Fault = &fault
	}
	headers, err := parseHeaderLines(req.FormValue("headers"))
	if err != nil {
		return e, err
	}
	if !maps.Equal(headers, st.Headers) && (len(headers) > 0 || len(st.Headers) > 0) {
		e.Headers = &headers
	}
	if err := formSpeeds(req, st, &e); err != nil {
		return e, err
	}
	if _, editable, _ := editableBody(st); editable && req.Form.Has("body") {
		if body := json.RawMessage(strings.TrimSpace(req.FormValue("body"))); !sameJSON(body, st.Body.Data) {
			e.Body = &body
		}
	}
	return e, nil
}

func formStatus(req *http.Request, st *model.State, e *config.StateEdit) error {
	status := 0
	if s := strings.TrimSpace(req.FormValue("status")); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil {
			return fmt.Errorf("status %q isn't a number", s)
		}
		status = n
	}
	if status != st.Status {
		e.Status = &status
	}
	return nil
}

func formLatency(req *http.Request, st *model.State, e *config.StateEdit) error {
	latency, err := parseDuration("latency", req.FormValue("latency"))
	if err != nil {
		return err
	}
	jitter, err := parseDuration("jitter", req.FormValue("jitter"))
	if err != nil {
		return err
	}
	if latency != st.Latency || jitter != st.Jitter {
		e.Latency, e.Jitter = &latency, &jitter
	}
	return nil
}

func sameJSON(a, b []byte) bool {
	a, b = bytes.TrimSpace(a), bytes.TrimSpace(b)
	if len(a) == 0 || len(b) == 0 {
		return len(a) == len(b)
	}
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	return reflect.DeepEqual(x, y)
}

// editState runs an edit through config.EditState, as a failure the JSON and
// UI handlers can both report.
func (a *API) editState(id, state string, e config.StateEdit, hash string, dryRun bool) (config.Edited, *failure) {
	if f := a.writable(); f != nil {
		return config.Edited{}, f
	}
	ed, err := config.EditState(a.opts.Dir, id, state, e, config.EditOptions{ExpectHash: hash, DryRun: dryRun})
	return ed, editFailure(err)
}

func editFailure(err error) *failure {
	var bad *config.EditError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, config.ErrStale):
		return &failure{http.StatusConflict, problem{Error: "stale", Detail: err.Error()}}
	case errors.As(err, &bad):
		lines := make([]string, len(bad.Problems))
		for i, p := range bad.Problems {
			lines[i] = p.String()
		}
		return &failure{http.StatusUnprocessableEntity, problem{Error: "invalid", Detail: "the change would break " + bad.File, Problems: lines}}
	default:
		return &failure{http.StatusBadRequest, problem{Error: "bad_edit", Detail: err.Error()}}
	}
}

func (a *API) lookupState(id, state string) (*model.Route, *model.State, *failure) {
	r, f := a.lookupRoute(id)
	if f != nil {
		return nil, nil, f
	}
	st, ok := r.States.Get(state)
	if !ok {
		names := r.States.Names()
		return nil, nil, &failure{http.StatusNotFound, problem{Error: "unknown_state", Route: r.ID, State: state, Valid: names, Hint: hint(state, names)}}
	}
	return r, st, nil
}

func renderFragment(w http.ResponseWriter, name string, data any) {
	var b bytes.Buffer
	if err := pages["routes"].ExecuteTemplate(&b, name, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = b.WriteTo(w)
}

func (a *API) editStateForm(w http.ResponseWriter, req *http.Request) {
	if f := a.writable(); f != nil {
		renderFragment(w, "edit-error", failureText(f))
		return
	}
	r, f := a.lookupRoute(req.PathValue("id"))
	if f != nil {
		renderFragment(w, "edit-error", failureText(f))
		return
	}
	form, f := a.stateForm(r, req.PathValue("state"))
	if f != nil {
		renderFragment(w, "edit-error", failureText(f))
		return
	}
	renderFragment(w, "edit-state", form)
}

// saveStateFromUI saves the form. On success the dialog closes (HX-Trigger)
// and the file watcher's reload refreshes the page; on failure the form comes
// back with what was typed and why it wasn't saved.
func (a *API) saveStateFromUI(w http.ResponseWriter, req *http.Request) {
	a.stateFromUI(w, req, false)
}

// checkStateFromUI lints the form without saving (P10-9).
func (a *API) checkStateFromUI(w http.ResponseWriter, req *http.Request) {
	a.stateFromUI(w, req, true)
}

func (a *API) stateFromUI(w http.ResponseWriter, req *http.Request, dryRun bool) {
	id, name := req.PathValue("id"), req.PathValue("state")
	r, st, f := a.lookupState(id, name)
	if f != nil {
		renderFragment(w, "edit-error", failureText(f))
		return
	}
	form, _ := a.stateForm(r, name)
	keepTyped(&form, req)
	e, err := stateEditFromForm(req, st)
	if err == nil {
		_, f = a.editState(id, name, e, req.FormValue("hash"), dryRun)
	} else {
		f = &failure{http.StatusBadRequest, problem{Error: "bad_edit", Detail: err.Error()}}
	}
	if dryRun {
		renderFragment(w, "edit-problems", problemLines(f))
		return
	}
	if f != nil {
		form.Error, form.Problems = failureText(f), f.body.Problems
		renderFragment(w, "edit-state", form)
		return
	}
	w.Header().Set("HX-Trigger", "editorDone")
	w.WriteHeader(http.StatusOK)
}

func keepTyped(f *stateForm, req *http.Request) {
	f.Hash = req.FormValue("hash")
	f.Status, f.Latency, f.Jitter, f.Fault = req.FormValue("status"), req.FormValue("latency"), req.FormValue("jitter"), req.FormValue("fault")
	f.Speed, f.UploadSpeed = req.FormValue("speed"), req.FormValue("uploadSpeed")
	f.Headers = req.FormValue("headers")
	if req.Form.Has("body") {
		f.Body = req.FormValue("body")
	}
}

func problemLines(f *failure) []string {
	switch {
	case f == nil:
		return nil
	case len(f.body.Problems) > 0:
		return f.body.Problems
	default:
		return []string{failureText(f)}
	}
}

// stateEditRequest is the JSON form of an edit; a field that's present is
// set, and null or "" or 0 removes it.
type stateEditRequest struct {
	Hash    string             `json:"hash"`
	Status  *int               `json:"status"`
	Latency *string            `json:"latency"`
	Jitter  *string            `json:"jitter"`
	Fault   *string            `json:"fault"`
	Headers *map[string]string `json:"headers"`
	Body    json.RawMessage    `json:"body"`
	// Speed and UploadSpeed are like 200KB/s; "" removes them, and
	// UploadSpeed can be stall.
	Speed       *string `json:"speed"`
	UploadSpeed *string `json:"uploadSpeed"`
}

func (r stateEditRequest) edit() (config.StateEdit, error) {
	e := config.StateEdit{Status: r.Status, Fault: r.Fault, Headers: r.Headers}
	for _, d := range []struct {
		field string
		text  *string
		into  **time.Duration
	}{{"latency", r.Latency, &e.Latency}, {"jitter", r.Jitter, &e.Jitter}} {
		if d.text == nil {
			continue
		}
		v, err := parseDuration(d.field, *d.text)
		if err != nil {
			return e, err
		}
		*d.into = &v
	}
	if r.Body != nil {
		body := r.Body
		if string(bytes.TrimSpace(body)) == "null" {
			body = json.RawMessage{}
		}
		e.Body = &body
	}
	return e, speedEdit(&e, r.Speed, r.UploadSpeed)
}

func (a *API) patchState(w http.ResponseWriter, req *http.Request) {
	var body stateEditRequest
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, problem{Error: "bad_request", Detail: `send the fields to change, like {"status": 503, "latency": "2s"}`})
		return
	}
	id, name := req.PathValue("id"), req.PathValue("state")
	if _, _, f := a.lookupState(id, name); f != nil {
		f.writeJSON(w)
		return
	}
	e, err := body.edit()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, problem{Error: "bad_edit", Detail: err.Error()})
		return
	}
	ed, f := a.editState(id, name, e, body.Hash, req.URL.Query().Get("dry_run") == "1")
	if f != nil {
		f.writeJSON(w)
		return
	}
	writeJSON(w, http.StatusOK, editedView{File: ed.File, BodyFile: ed.BodyFile, Hash: ed.Hash})
}

type editedView struct {
	File     string `json:"file"`
	BodyFile string `json:"body_file,omitempty"`
	Hash     string `json:"hash"`
}

// toast asks the page to show msg in the toast outside #app, so it stays
// up when the file the save wrote makes the page reload a moment later.
func toast(w http.ResponseWriter, msg string) {
	data, _ := json.Marshal(map[string]string{"toast": msg})
	w.Header().Set("HX-Trigger", string(data))
}
