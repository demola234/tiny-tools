package control

import (
	"bytes"
	"cmp"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
	"github.com/demola234/tiny-tools/mock_machina/internal/server"
)

// The rendered preview (Phase 11, P11-3): a state's answer with its
// templates filled, from a seed and a locale, without serving it.

var previewLocales = []string{"en", "en_NG"}

type previewView struct {
	Route       string            `json:"route"`
	State       string            `json:"state"`
	Seed        uint64            `json:"seed"`
	Locale      string            `json:"locale"`
	Sample      string            `json:"sample"`
	Status      int               `json:"status"`
	ContentType string            `json:"content_type,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Body        string            `json:"body"`
}

// templated is whether a state has templates a preview would fill.
func templated(st *model.State) bool {
	if st.Verbatim {
		return false
	}
	if bytes.Contains(st.Body.Data, []byte("{{")) {
		return true
	}
	for _, v := range st.Headers {
		if strings.Contains(v, "{{") {
			return true
		}
	}
	return false
}

func (a *API) preview(req *http.Request) (previewView, *failure) {
	r, _, f := a.lookupState(req.PathValue("id"), req.PathValue("state"))
	if f != nil {
		return previewView{}, f
	}
	v := previewView{Route: r.ID, State: req.PathValue("state"), Seed: a.opts.Seed, Locale: cmp.Or(a.project.Load().Config.Locale, "en")}
	if s := strings.TrimSpace(req.FormValue("seed")); s != "" {
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return previewView{}, &failure{http.StatusBadRequest, problem{Error: "bad_seed", Detail: "seed is a whole number, like 42"}}
		}
		v.Seed = n
	}
	if l := req.FormValue("locale"); l != "" {
		v.Locale = l
	}
	p, err := server.PreviewState(r, v.State, v.Seed, v.Locale, a.opts.Clock.Now())
	if err != nil {
		return previewView{}, &failure{http.StatusBadRequest, problem{Error: "not_rendered", Detail: err.Error()}}
	}
	v.Sample, v.Status, v.ContentType, v.Headers = p.Sample, p.Status, p.ContentType, p.Headers
	switch {
	case !utf8.Valid(p.Body):
		v.Body = "(binary, " + strconv.Itoa(len(p.Body)) + " bytes)"
	case strings.HasPrefix(p.ContentType, "application/json"):
		var b bytes.Buffer
		if json.Indent(&b, p.Body, "", "  ") != nil {
			v.Body = string(p.Body)
		} else {
			v.Body = b.String()
		}
	default:
		v.Body = string(p.Body)
	}
	return v, nil
}

func (a *API) previewJSON(w http.ResponseWriter, req *http.Request) {
	v, f := a.preview(req)
	if f != nil {
		f.writeJSON(w)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

type previewFragment struct {
	previewView
	Error   string
	Locales []string
}

func (a *API) previewFromUI(w http.ResponseWriter, req *http.Request) {
	v, f := a.preview(req)
	frag := previewFragment{previewView: v, Locales: previewLocales}
	if f != nil {
		frag.Error = failureText(f)
	}
	renderFragment(w, "preview-out", frag)
}
