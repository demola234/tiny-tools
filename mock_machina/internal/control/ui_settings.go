package control

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/demola234/tiny-tools/mock_machina/internal/config"
	"github.com/demola234/tiny-tools/mock_machina/internal/model"
)

// Setting is one line of the Settings view: what the mock runs with, and
// where that came from (a flag, config.yaml, a default). start fills them
// in; the control token's value is never one of them.
type Setting struct {
	Name  string
	Value string
	From  string
}

// SetSettings records the settings the mock started with. Call it before
// serving, like SetGRPC.
func (a *API) SetSettings(s []Setting) { a.settings = s }

// configForm edits config.yaml's proxy, seed and locale (Phase 10a, step 7).
type configForm struct {
	Hash    string
	Proxy   string
	Seed    string
	Locale  string
	Locales []string
	Host    string
	Port    int
	Notice  string
	Error   string
}

type settingsPage struct {
	page
	Settings []Setting
	Config   configForm
}

func (a *API) configForm() configForm {
	c := a.project.Load().Config
	f := configForm{Hash: config.ConfigHash(a.opts.Dir), Proxy: c.Proxy, Locale: c.Locale, Locales: model.Locales(), Host: c.Host, Port: c.Ports.Mock}
	if c.Seed != 0 {
		f.Seed = strconv.FormatUint(c.Seed, 10)
	}
	return f
}

func (a *API) settingsView(w http.ResponseWriter, req *http.Request) {
	render(w, "settings", http.StatusOK, settingsPage{page: a.page(req, "Settings"), Settings: a.settingsNow(), Config: a.configForm()})
}

// configEditFromForm sends only the fields that changed.
func configEditFromForm(req *http.Request, c model.Config) (config.ConfigEdit, error) {
	var e config.ConfigEdit
	if p := strings.TrimSpace(req.FormValue("proxy")); p != c.Proxy {
		e.Proxy = &p
	}
	seed := uint64(0)
	if s := strings.TrimSpace(req.FormValue("seed")); s != "" {
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return e, &formError{"seed " + strconv.Quote(s) + " isn't a whole number"}
		}
		seed = n
	}
	if seed != c.Seed {
		e.Seed = &seed
	}
	if l := req.FormValue("locale"); l != c.Locale {
		e.Locale = &l
	}
	return e, nil
}

func (a *API) setConfig(e config.ConfigEdit, hash string, dryRun bool) (config.Edited, *failure) {
	if f := a.writable(); f != nil {
		return config.Edited{}, f
	}
	ed, err := config.SetConfig(a.opts.Dir, e, config.EditOptions{ExpectHash: hash, DryRun: dryRun})
	return ed, editFailure(err)
}

func (a *API) saveConfigFromUI(w http.ResponseWriter, req *http.Request) {
	sp := settingsPage{page: a.page(req, "Settings"), Settings: a.settingsNow(), Config: a.configForm()}
	form := &sp.Config
	form.Hash, form.Proxy, form.Seed, form.Locale = req.FormValue("hash"), req.FormValue("proxy"), req.FormValue("seed"), req.FormValue("locale")
	e, err := configEditFromForm(req, a.project.Load().Config)
	var f *failure
	if err != nil {
		f = &failure{http.StatusBadRequest, problem{Error: "bad_edit", Detail: err.Error()}}
	} else {
		var ed config.Edited
		if ed, f = a.setConfig(e, form.Hash, false); f == nil {
			form.Hash = ed.Hash
			form.Notice = "Saved to config.yaml. The proxy and locale apply as soon as the mock reloads it; a new seed applies when the mock restarts."
			toast(w, form.Notice)
		}
	}
	if f != nil {
		form.Error = failureText(f)
	}
	render(w, "settings", http.StatusOK, sp)
}

type configEditRequest struct {
	Hash   string  `json:"hash"`
	Proxy  *string `json:"proxy"`
	Seed   *uint64 `json:"seed"`
	Locale *string `json:"locale"`
}

func (a *API) patchConfig(w http.ResponseWriter, req *http.Request) {
	var body configEditRequest
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, problem{Error: "bad_request", Detail: `send the fields to change, like {"proxy": "http://localhost:8080"}`})
		return
	}
	ed, f := a.setConfig(config.ConfigEdit{Proxy: body.Proxy, Seed: body.Seed, Locale: body.Locale}, body.Hash, req.URL.Query().Get("dry_run") == "1")
	if f != nil {
		f.writeJSON(w)
		return
	}
	writeJSON(w, http.StatusOK, editedView{File: ed.File, Hash: ed.Hash})
}

// settingsNow is the settings start reported, plus what can change while
// the mock runs.
func (a *API) settingsNow() []Setting {
	if len(a.settings) == 0 {
		return nil
	}
	out := slices.Clone(a.settings)
	n := a.opts.Memory.Network()
	from := "the top bar, a scenario or PUT /__mockmachina/network; reset puts back normal"
	for _, c := range networkChoices {
		if c.Value == string(n) {
			out = append(out, Setting{Name: "Network profile", Value: c.Label, From: from})
		}
	}
	return out
}
