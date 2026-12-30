package control

import (
	"bytes"
	"embed"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
)

const (
	uiPrefix = prefix + "ui/"
	pageCSP  = "default-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"
)

//go:embed ui
var uiFiles embed.FS

var pages = parsePages("overview", "routes", "traffic", "data", "scenarios", "coverage", "settings")

// funcs are the helpers every page can use. icon draws one symbol from the
// sprite in ui/icons.html, which the layout includes once per page.
var funcs = template.FuncMap{
	"icon": func(name string) template.HTML {
		if !iconName.MatchString(name) {
			panic("icon name " + strconv.Quote(name))
		}
		return template.HTML(`<svg class="icon" aria-hidden="true"><use href="#i-` + name + `"></use></svg>`) //nolint:gosec // the name is checked above and comes from our templates
	},
	// hostOf is a URL's host and port, for short labels; anything else is
	// returned as it is.
	"hostOf": func(raw string) string {
		if u, err := url.Parse(raw); err == nil && u.Host != "" {
			return u.Host
		}
		return raw
	},
}

var iconName = regexp.MustCompile(`^[a-z0-9-]+$`)

func parsePages(names ...string) map[string]*template.Template {
	layout := template.Must(template.New("").Funcs(funcs).ParseFS(uiFiles, "ui/layout.html", "ui/rows.html", "ui/icons.html", "ui/edit.html"))
	out := make(map[string]*template.Template, len(names))
	for _, name := range names {
		out[name] = template.Must(template.Must(layout.Clone()).ParseFS(uiFiles, "ui/"+name+".html"))
	}
	return out
}

func staticFiles() http.Handler {
	sub, err := fs.Sub(uiFiles, "ui/static")
	if err != nil {
		panic(err)
	}
	files := http.StripPrefix(uiPrefix+"static/", http.FileServerFS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasSuffix(req.URL.Path, "/") {
			http.NotFound(w, req)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, req)
	})
}

func (a *API) mountUI() {
	a.mux.Handle("GET "+uiPrefix+"static/", staticFiles())
	a.mux.HandleFunc("GET "+uiPrefix+"{$}", a.overviewPage)
	a.mux.HandleFunc("GET "+uiPrefix+"traffic", a.trafficView)
	a.mux.HandleFunc("GET "+uiPrefix+"data", a.dataView)
	a.mux.HandleFunc("GET "+uiPrefix+"data/{name}", a.dataView)
	a.mux.HandleFunc("POST "+uiPrefix+"data/{name}/{id}/delete", a.deleteFromUI)
	a.mux.HandleFunc("POST "+uiPrefix+"data/{name}/add", a.addFromUI)
	a.mux.HandleFunc("GET "+uiPrefix+"data/{name}/{id}/edit", a.editItemForm)
	a.mux.HandleFunc("POST "+uiPrefix+"data/{name}/{id}", a.saveItemFromUI)
	a.mux.HandleFunc("POST "+uiPrefix+"reset", a.resetFromUI)
	a.mux.HandleFunc("GET "+uiPrefix+"scenarios", a.scenariosPage)
	a.mux.HandleFunc("GET "+uiPrefix+"coverage", a.coveragePage)
	a.mux.HandleFunc("POST "+uiPrefix+"coverage/pin", a.coveragePinFromUI)
	a.mux.HandleFunc("POST "+uiPrefix+"coverage/next", a.coverageNextFromUI)
	a.mux.HandleFunc("GET "+uiPrefix+"palette", a.palette)
	a.mux.HandleFunc("GET "+uiPrefix+"settings", a.settingsView)
	a.mux.HandleFunc("POST "+uiPrefix+"settings", a.saveConfigFromUI)
	a.mux.HandleFunc("POST "+uiPrefix+"login", a.login)
	a.mux.HandleFunc("POST "+uiPrefix+"scenarios/{name}/apply", a.applyFromUI)
	a.mux.HandleFunc("POST "+uiPrefix+"scenarios", a.saveScenarioFromUI)
	a.mux.HandleFunc("GET "+uiPrefix+"events", a.uiEvents)
	a.mux.HandleFunc("GET "+uiPrefix+"routes", a.routesView)
	a.mux.HandleFunc("GET "+uiPrefix+"routes/{id}", a.routeView)
	a.mux.HandleFunc("POST "+uiPrefix+"routes/{id}/pin", a.pinFromUI)
	a.mux.HandleFunc("POST "+uiPrefix+"routes/{id}/unpin", a.unpinFromUI)
	a.mux.HandleFunc("POST "+uiPrefix+"routes/{id}/default", a.defaultFromUI)
	a.mux.HandleFunc("POST "+uiPrefix+"routes/{id}/serve", a.serveFromUI)
	a.mux.HandleFunc("POST "+uiPrefix+"network", a.networkFromUI)
	a.mux.HandleFunc("GET "+uiPrefix+"routes/{id}/states/{state}/preview", a.previewFromUI)
	a.mux.HandleFunc("GET "+uiPrefix+"routes/{id}/sessions", a.sessionsFromUI)
	a.mux.HandleFunc("POST "+uiPrefix+"recording", a.recordingFromUI)
	a.mux.HandleFunc("GET "+uiPrefix+"recordings", a.recordingsFromUI)
	a.mux.HandleFunc("GET "+uiPrefix+"recordings/{n}/save", a.saveRecordingDialog)
	a.mux.HandleFunc("POST "+uiPrefix+"recordings/{n}/save", a.saveRecordingFromUI)
	a.mux.HandleFunc("POST "+uiPrefix+"routes/{id}/serve/default", a.serveDefaultFromUI)
	a.mux.HandleFunc("GET "+uiPrefix+"routes/{id}/states/{state}/edit", a.editStateForm)
	a.mux.HandleFunc("POST "+uiPrefix+"routes/{id}/states/{state}", a.saveStateFromUI)
	a.mux.HandleFunc("POST "+uiPrefix+"routes/{id}/states/{state}/check", a.checkStateFromUI)
	a.mux.HandleFunc("GET "+uiPrefix+"routes/{id}/details", a.detailsDialog)
	a.mux.HandleFunc("POST "+uiPrefix+"routes/{id}/details", a.saveDetails)
	a.mux.HandleFunc("POST "+uiPrefix+"routes/{id}/details/check", a.checkDetails)
	a.mux.HandleFunc("POST "+uiPrefix+"routes/{id}/delete", a.deleteRouteFromUI)
	a.mux.HandleFunc("GET "+uiPrefix+"routes/{id}/states/{state}/delete", a.deleteStateDialog)
	a.mux.HandleFunc("POST "+uiPrefix+"routes/{id}/states/{state}/delete", a.deleteStateFromUI)
	a.mux.HandleFunc("GET "+uiPrefix+"import", a.importDialog)
	a.mux.HandleFunc("POST "+uiPrefix+"import", a.importFromUI)
	a.mux.HandleFunc("GET "+uiPrefix+"new/route", a.newRouteForm)
	a.mux.HandleFunc("POST "+uiPrefix+"new/route", a.saveNewRoute)
	a.mux.HandleFunc("POST "+uiPrefix+"new/route/check", a.checkNewRoute)
	a.mux.HandleFunc("GET "+uiPrefix+"new/state", a.newStateForm)
	a.mux.HandleFunc("POST "+uiPrefix+"new/state", a.saveNewState)
	a.mux.HandleFunc("POST "+uiPrefix+"new/state/check", a.checkNewState)
}

func guardUI(w http.ResponseWriter, req *http.Request) bool {
	h := w.Header()
	h.Set("Content-Security-Policy", pageCSP)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "same-origin")
	if req.Method == http.MethodGet || req.Method == http.MethodHead || req.Header.Get("HX-Request") == "true" || public(req) {
		return true
	}
	writeJSON(w, http.StatusForbidden, problem{Error: "forbidden", Detail: "dashboard actions only come from the dashboard page"})
	return false
}

type navItem struct {
	Heading string
	Icon    string
	Label   string
	Href    string
	Count   string
	Current bool
}

type groupItem struct {
	Name  string
	Count int
}

type page struct {
	Hosted bool
	Base   string
	Docs   string
	Self   string
	Events string
	Name   string
	Title  string
	Host   string
	GRPC   string
	Proxy  string
	// Network is the mock-wide profile, for the top bar's selector.
	Network  string
	Networks []networkChoice
	Nav      []navItem
	Groups   []groupItem
}

func (a *API) page(req *http.Request, title string) page {
	p := a.project.Load()
	name := a.name()
	total, _ := a.events.counts()
	counts := []string{
		"", strconv.Itoa(len(p.Routes)), strconv.Itoa(total), strconv.Itoa(len(a.collectionViews())),
		strconv.Itoa(len(p.Scenarios)), strconv.Itoa(a.coverageView().Percent) + "%",
	}
	pg := page{Hosted: a.opts.Hosted, Base: uiPrefix, Docs: prefix + "docs/", Self: currentPage(req), Events: uiPrefix + "events", Name: name, Title: title, Host: req.Host, GRPC: a.grpc, Proxy: a.backend(), Network: string(a.opts.Memory.Network()), Networks: networkChoices}
	for i, v := range views {
		heading := ""
		if i == 0 || v.group != views[i-1].group {
			heading = v.group
		}
		pg.Nav = append(pg.Nav, navItem{Heading: heading, Icon: v.icon, Label: v.label, Href: uiPrefix + v.path, Count: counts[i], Current: v.label == title})
	}
	for _, r := range p.Routes {
		if n := len(pg.Groups); n > 0 && pg.Groups[n-1].Name == r.Group {
			pg.Groups[n-1].Count++
			continue
		}
		pg.Groups = append(pg.Groups, groupItem{Name: r.Group, Count: 1})
	}
	return pg
}

func currentPage(req *http.Request) string {
	u := req.URL
	if req.Method != http.MethodGet {
		parsed, err := url.Parse(req.Header.Get("HX-Current-URL"))
		if err != nil || !strings.HasPrefix(parsed.Path, uiPrefix) {
			return path.Dir(req.URL.Path)
		}
		u = parsed
	}
	if u.RawQuery == "" {
		return u.Path
	}
	return u.Path + "?" + u.RawQuery
}

func render(w http.ResponseWriter, name string, status int, data any) {
	var b bytes.Buffer
	if err := pages[name].ExecuteTemplate(&b, "layout", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(b.Bytes())
}

const overviewRows = 8

type pinView struct {
	ID     string
	Method string
	Path   string
	State  string
}

type statusCount struct {
	Status string
	Label  string
	Count  int
}

type overviewPage struct {
	page
	Routes   int
	Requests int
	Errors   int
	Coverage coverageView
	Scenario string
	Pins     []pinView
	Statuses []statusCount
	Filters  []filterTab
	Rows     []trafficRow
}

var statusLabels = map[model.Status]string{
	model.StatusDraft: "Draft", model.StatusAgreed: "Agreed", model.StatusImplemented: "Implemented", model.StatusDeprecated: "Deprecated",
}

func (a *API) overviewPage(w http.ResponseWriter, req *http.Request) {
	p := a.project.Load()
	filter := ""
	if req.FormValue("filter") == "errors" {
		filter = "errors"
	}
	op := overviewPage{page: a.page(req, "Overview"), Routes: len(p.Routes), Coverage: a.coverageView(), Scenario: a.opts.Memory.Applied()}
	op.Requests, op.Errors = a.events.counts()
	op.Filters = []filterTab{
		{Href: uiPrefix, Label: "All", Current: filter == ""},
		{Href: uiPrefix + "?filter=errors", Label: "Errors", Current: filter == "errors"},
	}
	if filter != "" {
		op.Events += "?filter=" + filter
	}
	counts := map[model.Status]int{}
	for _, r := range p.Routes {
		counts[r.Status.Effective()]++
		if state, ok := a.opts.Memory.Pinned(r.ID); ok {
			op.Pins = append(op.Pins, pinView{ID: r.ID, Method: string(r.Method), Path: r.Path, State: state})
		}
	}
	for _, s := range model.Statuses() {
		op.Statuses = append(op.Statuses, statusCount{Status: string(s), Label: statusLabels[s], Count: counts[s]})
	}
	for _, e := range a.events.recent() {
		if len(op.Rows) == overviewRows {
			break
		}
		if keep(filter, e) {
			op.Rows = append(op.Rows, rowFor(e))
		}
	}
	render(w, "overview", http.StatusOK, op)
}
