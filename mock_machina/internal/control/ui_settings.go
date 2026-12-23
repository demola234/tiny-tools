package control

import "net/http"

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

type settingsPage struct {
	page
	Settings []Setting
}

func (a *API) settingsView(w http.ResponseWriter, req *http.Request) {
	render(w, "settings", http.StatusOK, settingsPage{page: a.page(req, "Settings"), Settings: a.settings})
}
