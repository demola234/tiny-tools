package control

import (
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"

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
