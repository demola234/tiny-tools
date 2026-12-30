package control

import (
	"net/http"
	"time"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
	"github.com/demola234/tiny-tools/mock_machina/internal/server"
)

// Live sessions (Phase 11, P11-5).

type sessionMessageView struct {
	At   time.Time `json:"at"`
	Out  bool      `json:"out"`
	Text string    `json:"text"`
}

type sessionView struct {
	ID       int                  `json:"id"`
	Route    string               `json:"route"`
	State    string               `json:"state"`
	Kind     string               `json:"kind"`
	Client   string               `json:"client"`
	Opened   time.Time            `json:"opened"`
	In       int                  `json:"in"`
	Out      int                  `json:"out"`
	Messages []sessionMessageView `json:"messages"`
	// For the page.
	Since string `json:"-"`
}

func (a *API) sessionViews(route string) []sessionView {
	now := a.opts.Clock.Now()
	out := []sessionView{}
	for _, s := range a.opts.Memory.Sessions() {
		if route != "" && s.Route != route {
			continue
		}
		out = append(out, sessionViewOf(s, now))
	}
	return out
}

func sessionViewOf(s server.Session, now time.Time) sessionView {
	v := sessionView{ID: s.ID, Route: s.Route, State: s.State, Kind: s.Kind, Client: s.Client, Opened: s.Opened, In: s.In, Out: s.Out, Messages: []sessionMessageView{}}
	for _, m := range s.Messages {
		v.Messages = append(v.Messages, sessionMessageView{At: m.At, Out: m.Out, Text: m.Text})
	}
	v.Since = now.Sub(s.Opened).Round(time.Second).String()
	return v
}

func (a *API) sessions(w http.ResponseWriter, req *http.Request) {
	writeJSON(w, http.StatusOK, a.sessionViews(req.FormValue("route")))
}

func (a *API) sessionsFromUI(w http.ResponseWriter, req *http.Request) {
	renderFragment(w, "sessions", a.sessionViews(req.PathValue("id")))
}

// streams is whether a route opens WebSocket or SSE sessions.
func streams(r *model.Route) bool { return r.Method.Stream() }
