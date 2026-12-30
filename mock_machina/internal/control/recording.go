package control

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/demola234/tiny-tools/mock_machina/internal/config"
	"github.com/demola234/tiny-tools/mock_machina/internal/model"
	"github.com/demola234/tiny-tools/mock_machina/internal/server"
)

// Recording real responses (Phase 12).

type swapView struct {
	Kind  string `json:"kind"`
	Where string `json:"where"`
}

type recordingView struct {
	N           int               `json:"n"`
	At          time.Time         `json:"at"`
	Method      string            `json:"method"`
	Path        string            `json:"path"`
	Route       string            `json:"route,omitempty"`
	Status      int               `json:"status"`
	ContentType string            `json:"content_type,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Body        string            `json:"body,omitempty"`
	Size        int               `json:"size"`
	TooBig      bool              `json:"too_big,omitempty"`
	Swaps       []swapView        `json:"swaps"`
	Saved       string            `json:"saved,omitempty"`
}

type recordingsView struct {
	Recording  bool            `json:"recording"`
	Backend    string          `json:"backend,omitempty"`
	Recordings []recordingView `json:"recordings"`
}

func recordingViewOf(r server.Recording) recordingView {
	v := recordingView{
		N: r.N, At: r.At, Method: r.Method, Path: r.Path, Route: r.Route, Status: r.Status, ContentType: r.ContentType,
		Size: len(r.Body), TooBig: r.TooBig, Saved: r.Saved, Swaps: []swapView{}, Headers: map[string]string{},
	}
	for k := range r.Header {
		v.Headers[k] = r.Header.Get(k)
	}
	if utf8.Valid(r.Body) {
		v.Body = string(r.Body)
	} else if len(r.Body) > 0 {
		v.Body = "(binary, " + strconv.Itoa(len(r.Body)) + " bytes)"
	}
	for _, s := range r.Swaps {
		v.Swaps = append(v.Swaps, swapView{Kind: s.Kind, Where: s.Where})
	}
	return v
}

func (a *API) recordingsView() recordingsView {
	v := recordingsView{Recording: a.opts.Memory.Recording(), Backend: a.backend(), Recordings: []recordingView{}}
	for _, r := range a.opts.Memory.Recordings() {
		v.Recordings = append(v.Recordings, recordingViewOf(r))
	}
	return v
}

func (a *API) setRecording(on bool) *failure {
	if on && a.backend() == "" {
		return &failure{http.StatusConflict, problem{Error: "no_backend", Detail: "there's no real backend to record: set proxy in config.yaml or start with --proxy"}}
	}
	a.opts.Memory.SetRecording(on)
	return nil
}

func (a *API) startRecording(w http.ResponseWriter, _ *http.Request) {
	if f := a.setRecording(true); f != nil {
		f.writeJSON(w)
		return
	}
	writeJSON(w, http.StatusOK, a.recordingsView())
}

func (a *API) stopRecording(w http.ResponseWriter, _ *http.Request) {
	_ = a.setRecording(false)
	writeJSON(w, http.StatusOK, a.recordingsView())
}

func (a *API) recordings(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, a.recordingsView())
}

// keptHeaders are the recorded headers a saved state keeps: the ones that
// describe the answer, not the connection or the backend's software.
var keptHeaders = []string{"Cache-Control", "Content-Language", "Etag", "Last-Modified", "Location", "Retry-After", "Vary", "Www-Authenticate", "Link", "X-Total-Count"}

// suggestName picks a free state name for a recording: recorded, or
// recorded_404 for other statuses, numbered when taken.
func suggestName(r *model.Route, status int) string {
	base := "recorded"
	if status < 200 || status >= 300 {
		base += "_" + strconv.Itoa(status)
	}
	if r == nil {
		return base
	}
	name := base
	for n := 2; ; n++ {
		if _, taken := r.States.Get(name); !taken {
			return name
		}
		name = base + "_" + strconv.Itoa(n)
	}
}

// stateFrom makes the state a recording is saved as.
func stateFrom(rec server.Recording, route *model.Route, name string) config.NewState {
	st := config.NewState{Name: cmpOr(strings.TrimSpace(name), suggestName(route, rec.Status)), Body: json.RawMessage(rec.Body), Headers: map[string]string{}}
	if rec.Status != http.StatusOK {
		st.Status = rec.Status
	}
	for _, h := range keptHeaders {
		if v := rec.Header.Get(h); v != "" {
			st.Headers[h] = v
		}
	}
	return st
}

type savedRecording struct {
	Route   string `json:"route"`
	State   string `json:"state"`
	File    string `json:"file"`
	NewFile bool   `json:"new_file,omitempty"`
}

// saveRecording adds recording n as a state on its route, or as a new route
// when none matched (P12-1).
func (a *API) saveRecording(n int, name string) (savedRecording, *failure) {
	if f := a.writable(); f != nil {
		return savedRecording{}, f
	}
	rec, ok := a.opts.Memory.RecordingN(n)
	if !ok {
		return savedRecording{}, &failure{http.StatusNotFound, problem{Error: "unknown_recording", Detail: "there's no recording " + strconv.Itoa(n) + "; it may have been reset or pushed out by newer ones"}}
	}
	if rec.TooBig || (len(rec.Body) > 0 && !json.Valid(rec.Body)) {
		return savedRecording{}, &failure{http.StatusUnprocessableEntity, problem{Error: "not_json", Detail: "only answers with a JSON body (or none) can be saved as states for now"}}
	}
	var route *model.Route
	if rec.Route != "" {
		if r, f := a.lookupRoute(rec.Route); f == nil {
			route = r
		}
	}
	st := stateFrom(rec, route, name)
	if route != nil {
		added, err := config.AddStateWith(a.opts.Dir, route.ID, st, false)
		if f := editFailure(err); f != nil {
			return savedRecording{}, f
		}
		a.opts.Memory.MarkSaved(n, st.Name)
		return savedRecording{Route: route.ID, State: st.Name, File: added.File}, nil
	}
	path, _, _ := strings.Cut(rec.Path, "?")
	added, err := config.AddRoute(a.opts.Dir, rec.Method, routePathFor(path), config.AddOptions{States: []config.NewState{st}})
	if f := editFailure(err); f != nil {
		return savedRecording{}, f
	}
	a.opts.Memory.MarkSaved(n, st.Name)
	return savedRecording{Route: added.ID, State: st.Name, File: added.File, NewFile: added.CreatedFile}, nil
}

func (a *API) postSaveRecording(w http.ResponseWriter, req *http.Request) {
	n, err := strconv.Atoi(req.PathValue("n"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, problem{Error: "bad_request", Detail: "the recording number goes in the path, like /recordings/3/save"})
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	_ = json.NewDecoder(req.Body).Decode(&body)
	saved, f := a.saveRecording(n, body.Name)
	if f != nil {
		f.writeJSON(w)
		return
	}
	writeJSON(w, http.StatusCreated, saved)
}

// versionSegment is an API version like v2, which stays as it is.
var versionSegment = regexp.MustCompile(`^v[0-9]+$`)

var idSegment = regexp.MustCompile(`^(?:[0-9]+|[0-9a-fA-F-]{32,36}|[A-Za-z]{1,6}_[A-Za-z0-9]+|[A-Za-z0-9]*[0-9][A-Za-z0-9]*)$`)

// routePathFor turns a recorded path into a route's path: segments that
// look like ids (numbers, UUIDs, o_1001, abc123) become parameters, so
// /orders/o_1001 is saved as /orders/{id}.
func routePathFor(path string) string {
	parts := strings.Split(path, "/")
	n := 0
	for i, p := range parts {
		if p == "" || versionSegment.MatchString(p) || !idSegment.MatchString(p) {
			continue
		}
		n++
		parts[i] = "{id}"
		if n > 1 {
			parts[i] = "{id" + strconv.Itoa(n) + "}"
		}
	}
	return strings.Join(parts, "/")
}
