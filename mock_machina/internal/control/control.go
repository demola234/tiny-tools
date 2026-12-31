package control

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"

	"github.com/demola234/tiny-tools/mock_machina/internal/clock"
	"github.com/demola234/tiny-tools/mock_machina/internal/model"
	"github.com/demola234/tiny-tools/mock_machina/internal/server"
	"github.com/demola234/tiny-tools/mock_machina/internal/suggest"
)

const (
	prefix       = model.ControlPrefix
	maxItemBytes = 1 << 20
)

var endpoints = []string{
	"GET " + prefix + "routes",
	"GET " + prefix + "routes/{id}",
	"PUT " + prefix + "routes/{id}/state",
	"DELETE " + prefix + "routes/{id}/state",
	"POST " + prefix + "reset",
	"GET " + prefix + "events",
	"GET " + prefix + "requests",
	"GET " + prefix + "coverage",
	"POST " + prefix + "coverage/next",
	"GET " + prefix + "collections",
	"GET " + prefix + "collections/{name}",
	"POST " + prefix + "collections/{name}",
	"DELETE " + prefix + "collections/{name}/{id}",
	"GET " + prefix + "scenarios",
	"POST " + prefix + "scenarios",
	"POST " + prefix + "scenarios/{name}/apply",
	"PATCH " + prefix + "routes/{id}/states/{state}",
	"POST " + prefix + "routes",
	"POST " + prefix + "routes/{id}/states",
	"PATCH " + prefix + "routes/{id}",
	"DELETE " + prefix + "routes/{id}",
	"DELETE " + prefix + "routes/{id}/states/{state}",
	"PUT " + prefix + "collections/{name}/{id}",
	"PATCH " + prefix + "config",
	"POST " + prefix + "import",
	"PUT " + prefix + "routes/{id}/serve",
	"DELETE " + prefix + "routes/{id}/serve",
	"GET " + prefix + "network",
	"PUT " + prefix + "network",
	"GET " + prefix + "routes/{id}/states/{state}/preview",
	"GET " + prefix + "sessions",
	"POST " + prefix + "recording",
	"DELETE " + prefix + "recording",
	"GET " + prefix + "recordings",
	"POST " + prefix + "recordings/{n}/save",
}

type Options struct {
	Name   string
	Dir    string
	Memory *server.Memory
	Token  string
	Clock  clock.Clock
	// Forwarded says which reverse proxies to believe about the client.
	Forwarded server.Forwarded
	// Hosted turns off every action that writes the project's files: the
	// contract comes from a deployed commit, so edits would go nowhere.
	Hosted bool
	// Proxy is the --proxy flag, which wins over config.yaml's proxy.
	Proxy string
	// Seed is the mock's seed, the preview's default.
	Seed uint64
}

type API struct {
	opts     Options
	project  atomic.Pointer[model.Project]
	events   *hub
	mux      *http.ServeMux
	grpc     string
	settings []Setting
	metrics  *metrics
}

func New(p *model.Project, opts Options) *API {
	if opts.Clock == nil {
		opts.Clock = clock.Real{}
	}
	a := &API{opts: opts, events: newHub(opts.Clock), mux: http.NewServeMux(), metrics: newMetrics()}
	a.project.Store(p)
	handlers := []http.HandlerFunc{a.routes, a.route, a.pin, a.unpin, a.reset, a.stream, a.requests, a.coverage, a.nextUnseen, a.collections, a.collection, a.postItem, a.deleteItem, a.scenarios, a.newScenario, a.apply, a.patchState, a.postRoute, a.postState, a.patchRoute, a.deleteRouteJSON, a.deleteStateJSON, a.putItem, a.patchConfig, a.postImport, a.putServe, a.deleteServe, a.getNetwork, a.putNetwork, a.previewJSON, a.sessions, a.startRecording, a.stopRecording, a.recordings, a.postSaveRecording}
	for i, pattern := range endpoints {
		a.mux.HandleFunc(pattern, handlers[i])
	}
	a.mountUI()
	a.mountDocs()
	a.mux.HandleFunc(prefix, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusNotFound, problem{Error: "not_found", Endpoints: endpoints})
	})
	return a
}

func (a *API) Swap(p *model.Project) {
	a.project.Store(p)
	a.events.reload()
}

func (a *API) SetGRPC(addr string) { a.grpc = addr }

func (a *API) Publish(r server.Request) {
	a.metrics.record(r)
	a.events.publish(r)
}

func (a *API) Close() { a.events.close() }

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if code, msg := a.refuse(r); code != 0 {
		if signedInPage(r) {
			lockedPage(w, code, msg, "")
			return
		}
		if code == http.StatusUnauthorized {
			w.Header().Set("WWW-Authenticate", "Bearer")
		}
		writeJSON(w, code, problem{Error: "forbidden", Detail: msg})
		return
	}
	if strings.HasPrefix(r.URL.Path, uiPrefix) && !guardUI(w, r) {
		return
	}
	a.mux.ServeHTTP(w, r)
}

func (a *API) refuse(r *http.Request) (int, string) {
	if origin := r.Header.Get("Origin"); origin != "" {
		if u, err := url.Parse(origin); err != nil || u.Host != r.Host {
			return http.StatusForbidden, "the control API doesn't answer other sites"
		}
	}
	if a.local(r) || public(r) {
		return 0, ""
	}
	if a.opts.Token == "" {
		return http.StatusForbidden, "the control API only answers this machine; set MOCKMACHINA_CONTROL_TOKEN to allow others"
	}
	if signedInPage(r) && a.sessionCookie(r) {
		return 0, ""
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+a.opts.Token)) != 1 {
		return http.StatusUnauthorized, `send "Authorization: Bearer <token>"; start prints the token`
	}
	return 0, ""
}

// local reports whether a request comes from this machine and names it. A
// request that came through a proxy doesn't, even when the proxy runs here
// and connects from loopback with Host: localhost, as nginx does by default;
// from a trusted proxy, it's the client the proxy names that counts.
func (a *API) local(r *http.Request) bool {
	if server.Proxied(r) && !a.opts.Forwarded.FromTrustedProxy(r) {
		return false
	}
	ip, ok := a.opts.Forwarded.ClientIP(r)
	return ok && ip.IsLoopback() && loopback(r.Host)
}

func loopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = strings.Trim(addr, "[]")
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

type problem struct {
	Error      string   `json:"error"`
	Route      string   `json:"route,omitempty"`
	Collection string   `json:"collection,omitempty"`
	Scenario   string   `json:"scenario,omitempty"`
	ID         string   `json:"id,omitempty"`
	State      string   `json:"state,omitempty"`
	Valid      []string `json:"valid,omitempty"`
	Hint       string   `json:"hint,omitempty"`
	Detail     string   `json:"detail,omitempty"`
	Problems   []string `json:"problems,omitempty"`
	Endpoints  []string `json:"endpoints,omitempty"`
}

func (a *API) routes(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, a.routeViews())
}

func (a *API) route(w http.ResponseWriter, req *http.Request) {
	r, f := a.lookupRoute(req.PathValue("id"))
	if f != nil {
		f.writeJSON(w)
		return
	}
	writeJSON(w, http.StatusOK, a.view(r))
}

type pinRequest struct {
	State   string `json:"state"`
	Persist bool   `json:"persist"`
}

func (a *API) pin(w http.ResponseWriter, req *http.Request) {
	if _, f := a.lookupRoute(req.PathValue("id")); f != nil {
		f.writeJSON(w)
		return
	}
	var body pinRequest
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body.State == "" {
		writeJSON(w, http.StatusBadRequest, problem{Error: "bad_request", Detail: `send {"state": "<name>"}`})
		return
	}
	v, f := a.setState(req.PathValue("id"), body.State, body.Persist)
	if f != nil {
		f.writeJSON(w)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *API) unpin(w http.ResponseWriter, req *http.Request) {
	v, f := a.unpinRoute(req.PathValue("id"))
	if f != nil {
		f.writeJSON(w)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *API) reset(w http.ResponseWriter, _ *http.Request) {
	a.resetAll()
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) requests(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, a.requestsView())
}

func (a *API) stream(w http.ResponseWriter, req *http.Request) {
	a.serveEvents(w, req, func(m message) (string, bool) {
		data, _ := json.Marshal(m.data)
		return string(data), true
	})
}

func (a *API) serveEvents(w http.ResponseWriter, req *http.Request, format func(message) (string, bool)) {
	events, stop := a.events.subscribe()
	defer stop()
	rc := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_ = rc.Flush()
	for {
		select {
		case <-req.Context().Done():
			return
		case m, open := <-events:
			if !open {
				return
			}
			data, ok := format(m)
			if !ok {
				continue
			}
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", m.name, data); err != nil {
				return
			}
			_ = rc.Flush()
		}
	}
}

func (a *API) coverage(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, a.coverageView())
}

func (a *API) nextUnseen(w http.ResponseWriter, _ *http.Request) {
	v, f := a.serveNextUnseen()
	if f != nil {
		f.writeJSON(w)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *API) collections(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string][]collectionView{"collections": a.collectionViews()})
}

func (a *API) collection(w http.ResponseWriter, req *http.Request) {
	v, f := a.collectionDetail(req.PathValue("name"))
	if f != nil {
		f.writeJSON(w)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *API) postItem(w http.ResponseWriter, req *http.Request) {
	body, err := io.ReadAll(io.LimitReader(req.Body, maxItemBytes))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, problem{Error: "invalid_body", Detail: err.Error()})
		return
	}
	item, f := a.addItem(req.PathValue("name"), body)
	if f != nil {
		f.writeJSON(w)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (a *API) deleteItem(w http.ResponseWriter, req *http.Request) {
	if f := a.removeItem(req.PathValue("name"), req.PathValue("id")); f != nil {
		f.writeJSON(w)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) scenarios(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, a.scenariosView())
}

type scenarioRequest struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

func (a *API) newScenario(w http.ResponseWriter, req *http.Request) {
	var body scenarioRequest
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body.Name == "" {
		writeJSON(w, http.StatusBadRequest, problem{Error: "bad_request", Detail: `send {"name": "<name>", "title": "...", "description": "..."}`})
		return
	}
	v, f := a.saveScenario(body.Name, body.Title, body.Description)
	if f != nil {
		f.writeJSON(w)
		return
	}
	writeJSON(w, http.StatusCreated, v)
}

func (a *API) apply(w http.ResponseWriter, req *http.Request) {
	v, f := a.applyScenario(req.PathValue("name"))
	if f != nil {
		f.writeJSON(w)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func hint(name string, names []string) string {
	if s, ok := suggest.Closest(name, names); ok {
		return `did you mean "` + s + `"?`
	}
	return ""
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
