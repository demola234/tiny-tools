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
