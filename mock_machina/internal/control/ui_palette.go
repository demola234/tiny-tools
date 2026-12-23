package control

import (
	"bytes"
	"net/http"
	"slices"
	"strings"
)

const paletteLimit = 12

type viewInfo struct{ label, path, key, icon, group string }

// views are the sidebar's main entries, in order; group starts a heading.
var views = []viewInfo{
	{"Overview", "", "o", "house", ""},
	{"Routes", "routes", "r", "list", "Contract"},
	{"Traffic", "traffic", "t", "activity", "Runtime"},
	{"Data", "data", "d", "database", "Runtime"},
	{"Scenarios", "scenarios", "s", "layers", "Runtime"},
	{"Coverage", "coverage", "c", "target", "Runtime"},
}

// extraViews are reachable from the palette and the sidebar's footer but
// aren't in views, whose order the sidebar counts and g shortcuts follow.
var extraViews = []viewInfo{
	{"Settings", "settings", "", "settings", ""},
}

type paletteItem struct {
	Href   string
	Label  string
	Method string
	Detail string
}

func (a *API) palette(w http.ResponseWriter, req *http.Request) {
	q := strings.ToLower(strings.TrimSpace(req.FormValue("q")))
	var items []paletteItem
	for _, v := range append(slices.Clip(views), extraViews...) {
		if strings.Contains(strings.ToLower(v.label), q) {
			items = append(items, paletteItem{Href: uiPrefix + v.path, Label: v.label, Detail: "view"})
		}
	}
	for _, r := range a.project.Load().Routes {
		if len(items) == paletteLimit {
			break
		}
		path := r.Path
		if r.Operation != "" {
			path = r.Operation
		}
		if strings.Contains(strings.ToLower(r.ID+" "+string(r.Method)+" "+path), q) {
			items = append(items, paletteItem{Href: uiPrefix + "routes/" + r.ID, Label: path, Method: string(r.Method), Detail: r.ID})
		}
	}
	var b bytes.Buffer
	if err := pages["overview"].ExecuteTemplate(&b, "palette", items); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = b.WriteTo(w)
}
