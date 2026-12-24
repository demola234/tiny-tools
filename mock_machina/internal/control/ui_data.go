package control

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
)

type dataTable struct {
	collectionView
	Endpoints []string
	Columns   []string
	Rows      []dataRow
}

type dataRow struct {
	ID     string
	Delete string
	Edit   string
	Cells  []string
}

type dataPage struct {
	page
	Collections []collectionView
	Current     string
	Table       *dataTable
	Error       string
	Draft       string
}

var crudEndpoints = []string{"GET %s", "GET %s/{id}", "POST %s", "PUT %s/{id}", "PATCH %s/{id}", "DELETE %s/{id}"}

func fields(item json.RawMessage) ([]string, map[string]string) {
	dec := json.NewDecoder(bytes.NewReader(item))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, nil
	}
	var keys []string
	values := map[string]string{}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		key, _ := tok.(string)
		var v json.RawMessage
		if dec.Decode(&v) != nil {
			break
		}
		keys = append(keys, key)
		values[key] = rawText(v)
	}
	return keys, values
}

func rawText(v json.RawMessage) string {
	var s string
	if json.Unmarshal(v, &s) == nil {
		return s
	}
	return string(v)
}

func (a *API) table(c *crudCollection) *dataTable {
	items := a.opts.Memory.Items(c.cfg)
	t := &dataTable{collectionView: viewCollection(c, len(items)), Columns: []string{c.cfg.IDField}}
	for _, route := range c.routes {
		path := strings.TrimPrefix(route, "CRUD ")
		for _, e := range crudEndpoints {
			t.Endpoints = append(t.Endpoints, strings.Replace(e, "%s", path, 1))
		}
	}
	seen := map[string]bool{c.cfg.IDField: true}
	values := make([]map[string]string, len(items))
	for i, item := range items {
		keys, vals := fields(item)
		values[i] = vals
		for _, k := range keys {
			if !seen[k] {
				seen[k] = true
				t.Columns = append(t.Columns, k)
			}
		}
	}
	for _, vals := range values {
		id := vals[c.cfg.IDField]
		itemURL := uiPrefix + "data/" + url.PathEscape(c.cfg.Collection) + "/" + url.PathEscape(id)
		row := dataRow{ID: id, Delete: itemURL + "/delete", Edit: itemURL + "/edit"}
		for _, col := range t.Columns {
			row.Cells = append(row.Cells, vals[col])
		}
		t.Rows = append(t.Rows, row)
	}
	return t
}

func (a *API) showData(w http.ResponseWriter, req *http.Request, name string, f *failure) {
	a.renderData(w, req, name, "", f)
}

func (a *API) renderData(w http.ResponseWriter, req *http.Request, name, draft string, f *failure) {
	dp := dataPage{page: a.page(req, "Data"), Collections: a.collectionViews(), Draft: draft}
	if f != nil {
		dp.Error = failureText(f)
	}
	if name == "" && len(dp.Collections) > 0 {
		name = dp.Collections[0].Name
	}
	if name == "" {
		render(w, "data", http.StatusOK, dp)
		return
	}
	c, missing := a.lookupCollection(name)
	if missing != nil {
		dp.Error = failureText(missing)
		render(w, "data", http.StatusNotFound, dp)
		return
	}
	dp.Current, dp.Table = name, a.table(c)
	render(w, "data", http.StatusOK, dp)
}

func (a *API) dataView(w http.ResponseWriter, req *http.Request) {
	a.showData(w, req, req.PathValue("name"), nil)
}

func (a *API) deleteFromUI(w http.ResponseWriter, req *http.Request) {
	name := req.PathValue("name")
	a.showData(w, req, name, a.removeItem(name, req.PathValue("id")))
}

func (a *API) addFromUI(w http.ResponseWriter, req *http.Request) {
	name, draft := req.PathValue("name"), req.FormValue("item")
	if _, f := a.addItem(name, []byte(draft)); f != nil {
		a.renderData(w, req, name, draft, f)
		return
	}
	a.showData(w, req, name, nil)
}

func (a *API) resetFromUI(w http.ResponseWriter, _ *http.Request) {
	a.resetAll()
	w.Header().Set("HX-Refresh", "true")
	w.WriteHeader(http.StatusNoContent)
}

type itemForm struct {
	Base       string
	Collection string
	ID         string
	IDField    string
	Body       string
	Error      string
}

func (a *API) itemForm(name, id string) (itemForm, *failure) {
	c, f := a.lookupCollection(name)
	if f != nil {
		return itemForm{}, f
	}
	for _, it := range a.opts.Memory.Items(c.cfg) {
		_, vals := fields(it)
		if vals[c.cfg.IDField] == id {
			var b bytes.Buffer
			_ = json.Indent(&b, it, "", "  ")
			return itemForm{Base: uiPrefix, Collection: c.cfg.Collection, ID: id, IDField: c.cfg.IDField, Body: b.String()}, nil
		}
	}
	return itemForm{}, &failure{http.StatusNotFound, problem{Error: "unknown_item", Collection: c.cfg.Collection, ID: id}}
}

func (a *API) editItemForm(w http.ResponseWriter, req *http.Request) {
	form, f := a.itemForm(req.PathValue("name"), req.PathValue("id"))
	if f != nil {
		renderFragment(w, "edit-error", failureText(f))
		return
	}
	renderFragment(w, "edit-item", form)
}

// saveItemFromUI replaces the item. Collections live in memory, so no file
// reload follows; the page goes back to the collection instead.
func (a *API) saveItemFromUI(w http.ResponseWriter, req *http.Request) {
	name, id := req.PathValue("name"), req.PathValue("id")
	if _, f := a.updateItem(name, id, []byte(req.FormValue("item"))); f != nil {
		form, missing := a.itemForm(name, id)
		if missing != nil {
			renderFragment(w, "edit-error", failureText(f))
			return
		}
		form.Body, form.Error = req.FormValue("item"), failureText(f)
		renderFragment(w, "edit-item", form)
		return
	}
	w.Header().Set("HX-Redirect", uiPrefix+"data/"+url.PathEscape(name))
}

func (a *API) putItem(w http.ResponseWriter, req *http.Request) {
	body, err := io.ReadAll(io.LimitReader(req.Body, maxItemBytes))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, problem{Error: "invalid_body", Detail: err.Error()})
		return
	}
	item, f := a.updateItem(req.PathValue("name"), req.PathValue("id"), body)
	if f != nil {
		f.writeJSON(w)
		return
	}
	writeJSON(w, http.StatusOK, item)
}
