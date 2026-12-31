package server

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
	"github.com/demola234/tiny-tools/mock_machina/internal/seed"
	"github.com/demola234/tiny-tools/mock_machina/internal/tmpl"
)

// Preview is a state's answer rendered without serving it (Phase 11, P11-3).
type Preview struct {
	Status      int
	ContentType string
	Headers     map[string]string
	Body        []byte
	// Sample is the request the templates were filled from.
	Sample string
}

// PreviewState renders a state's headers and body from a sample request: the
// route's examples for its path parameters, no query, no body. Nothing a
// served request changes is touched: no call is counted, no variable set, no
// webhook fired and no coverage marked.
func PreviewState(rt *model.Route, state string, seedValue uint64, locale string, now time.Time) (Preview, error) {
	src := seed.New(seedValue)
	st, ok := rt.States.Get(state)
	if !ok {
		return Preview{}, fmt.Errorf("route %s has no state %q", rt.ID, state)
	}
	req, sample, err := sampleRequest(rt)
	if err != nil {
		return Preview{}, err
	}
	p := Preview{Status: st.EffectiveStatus(), ContentType: st.Body.ContentType, Headers: map[string]string{}, Body: st.Body.Data, Sample: sample}
	h := http.Header{}
	for k, v := range st.Headers {
		h.Set(k, v)
	}
	if !st.Verbatim {
		t, err := compileState(st)
		if err != nil {
			return Preview{}, err
		}
		env := tmpl.Env{Facts: requestFacts(rt, req, 1, nil), Rand: src.Stream(rt.ID, "template", "1"), Now: now, Locale: locale}
		p.Body = t.apply(h, p.Body, env)
	}
	for k := range h {
		p.Headers[k] = h.Get(k)
	}
	return p, nil
}

// sampleRequest is a request for the route, with its examples as path
// parameters (or the parameter's name when there's no example).
func sampleRequest(rt *model.Route) (*http.Request, string, error) {
	path := rt.Path
	values := map[string]string{}
	for _, m := range pathParam.FindAllStringSubmatch(rt.Path, -1) {
		v := rt.Examples[m[1]]
		if v == "" {
			v = m[1]
		}
		values[m[1]] = v
		path = strings.Replace(path, m[0], v, 1)
	}
	method := string(rt.Method)
	if !rt.Method.Valid() {
		method = http.MethodGet
	}
	req, err := http.NewRequestWithContext(context.Background(), method, "http://preview"+path, nil)
	if err != nil {
		return nil, "", err
	}
	for k, v := range values {
		req.SetPathValue(k, v)
	}
	return req, string(rt.Method) + " " + path, nil
}
