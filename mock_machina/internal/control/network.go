package control

import (
	"encoding/json"
	"net/http"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
)

// The mock-wide network profile (Phase 11, P11-2), in memory like pins.

type networkView struct {
	Network  string   `json:"network"`
	Profiles []string `json:"profiles"`
}

func (a *API) networkView() networkView {
	v := networkView{Network: string(a.opts.Memory.Network())}
	for _, n := range model.Networks() {
		v.Profiles = append(v.Profiles, string(n))
	}
	return v
}

func (a *API) setNetwork(n model.Network) *failure {
	if !n.Valid() {
		names := a.networkView().Profiles
		return &failure{http.StatusBadRequest, problem{Error: "unknown_network", Detail: string(n) + " isn't a network profile", Valid: names, Hint: hint(string(n), names)}}
	}
	a.opts.Memory.SetNetwork(n)
	return nil
}

func (a *API) getNetwork(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, a.networkView())
}

func (a *API) putNetwork(w http.ResponseWriter, req *http.Request) {
	var body struct {
		Network string `json:"network"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body.Network == "" {
		writeJSON(w, http.StatusBadRequest, problem{Error: "bad_request", Detail: `send {"network": "slow"}: normal, slow, flaky or offline`})
		return
	}
	if f := a.setNetwork(model.Network(body.Network)); f != nil {
		f.writeJSON(w)
		return
	}
	writeJSON(w, http.StatusOK, a.networkView())
}

type networkChoice struct{ Value, Label string }

var networkChoices = []networkChoice{
	{string(model.NetworkNormal), "Normal"},
	{string(model.NetworkSlow), "Slow 3G"},
	{string(model.NetworkFlaky), "Flaky"},
	{string(model.NetworkOffline), "Offline"},
}

var networkNotes = map[model.Network]string{
	model.NetworkNormal:  "Network back to normal.",
	model.NetworkSlow:    "Slow 3G: every request waits 400ms ± 200ms and comes at 50KB/s, until you switch back or reset.",
	model.NetworkFlaky:   "Flaky: requests wait up to 1.5s and 1 in 10 is dropped, until you switch back or reset.",
	model.NetworkOffline: "Offline: every request is dropped, until you switch back or reset. The dashboard still works.",
}

// networkFromUI sets the profile from the top bar's selector and says what
// it does; the page stays as it is.
func (a *API) networkFromUI(w http.ResponseWriter, req *http.Request) {
	n := model.Network(req.FormValue("network"))
	if f := a.setNetwork(n); f != nil {
		toast(w, failureText(f))
		w.WriteHeader(http.StatusNoContent)
		return
	}
	toast(w, networkNotes[n])
	w.WriteHeader(http.StatusNoContent)
}
