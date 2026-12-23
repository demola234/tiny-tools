package control

import (
	"fmt"
	"net/http"
	"strings"
)

type coverageChip struct {
	Name   string
	Served bool
}

type coverageRow struct {
	ID     string
	Method string
	Path   string
	Served int
	Total  int
	Chips  []coverageChip
}

type coveragePage struct {
	page
	Summary   coverageView
	Gaps      bool
	Filters   []filterTab
	Rows      []coverageRow
	Checklist string
	Notice    string
	Error     string
}

func (a *API) showCoverage(w http.ResponseWriter, req *http.Request, notice string, f *failure) {
	gaps := req.FormValue("filter") == "gaps"
	cp := coveragePage{page: a.page(req, "Coverage"), Summary: a.coverageView(), Gaps: gaps, Notice: notice}
	if f != nil {
		cp.Error = failureText(f)
	}
	cp.Filters = []filterTab{
		{Href: uiPrefix + "coverage", Label: "All routes", Current: !gaps},
		{Href: uiPrefix + "coverage?filter=gaps", Label: "Not fully served", Current: gaps},
	}
	var list strings.Builder
	for _, r := range a.project.Load().Routes {
		row := coverageRow{ID: r.ID, Method: string(r.Method), Path: r.Path, Total: len(r.States)}
		if r.Operation != "" {
			row.Path = r.Operation
		}
		for _, s := range r.States {
			served := a.opts.Memory.Served(r.ID, s.Name)
			if served {
				row.Served++
			} else {
				fmt.Fprintf(&list, "- [ ] %s %s: %s\n", row.Method, row.Path, s.Name)
			}
			row.Chips = append(row.Chips, coverageChip{Name: s.Name, Served: served})
		}
		if gaps && row.Served == row.Total {
			continue
		}
		cp.Rows = append(cp.Rows, row)
	}
	if list.Len() > 0 {
		cp.Checklist = "## States not seen yet: " + cp.Name + "\n\n" + list.String()
	}
	render(w, "coverage", http.StatusOK, cp)
}

func (a *API) coveragePage(w http.ResponseWriter, req *http.Request) {
	a.showCoverage(w, req, "", nil)
}

func (a *API) coveragePinFromUI(w http.ResponseWriter, req *http.Request) {
	v, f := a.setState(req.FormValue("route"), req.FormValue("state"), false)
	notice := ""
	if f == nil {
		notice = servingNotice(v.ID, v.Pinned)
	}
	a.showCoverage(w, req, notice, f)
}

func (a *API) coverageNextFromUI(w http.ResponseWriter, req *http.Request) {
	v, f := a.serveNextUnseen()
	notice := ""
	if f == nil {
		notice = servingNotice(v.Route, v.State)
	}
	a.showCoverage(w, req, notice, f)
}

func servingNotice(route, state string) string {
	return fmt.Sprintf("%s is pinned to %s. Open that screen in your app to see it; it counts as seen after the next request.", route, state)
}
