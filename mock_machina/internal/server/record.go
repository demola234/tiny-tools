package server

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/demola234/tiny-tools/mock_machina/internal/scrub"
)

// Recording real responses (Phase 12, P12-1, P12-2). While recording is on,
// each answer from the real backend is copied as it passes through, its
// personal data swapped for fakes before it's kept, and the last 50 stay
// in memory for someone to save as states.

const (
	keptRecordings  = 50
	maxRecordedBody = 1 << 20
)

// Recording is one answer from the real backend, already scrubbed.
type Recording struct {
	N           int
	At          time.Time
	Method      string
	Path        string
	Route       string // "" when no route matched
	Status      int
	ContentType string
	Header      http.Header
	Body        []byte
	// TooBig is true when the body was over 1 MB and wasn't kept.
	TooBig bool
	Swaps  []scrub.Swap
	// Saved names the state it was saved as, once it is.
	Saved string
}

type recorder struct {
	mu   sync.Mutex
	on   bool
	next int
	kept []Recording
}

// SetRecording starts or stops recording real responses.
func (m *Memory) SetRecording(on bool) {
	r := &m.recorder
	r.mu.Lock()
	defer r.mu.Unlock()
	r.on = on
}

// Recording reports whether real responses are being recorded.
func (m *Memory) Recording() bool {
	r := &m.recorder
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.on
}

// Recordings lists the kept recordings, newest first.
func (m *Memory) Recordings() []Recording {
	r := &m.recorder
	r.mu.Lock()
	defer r.mu.Unlock()
	out := slices.Clone(r.kept)
	slices.Reverse(out)
	return out
}

// RecordingN returns recording n.
func (m *Memory) RecordingN(n int) (Recording, bool) {
	r := &m.recorder
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, rec := range r.kept {
		if rec.N == n {
			return rec, true
		}
	}
	return Recording{}, false
}

// MarkSaved notes that recording n was saved as state.
func (m *Memory) MarkSaved(n int, state string) {
	r := &m.recorder
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.kept {
		if r.kept[i].N == n {
			r.kept[i].Saved = state
		}
	}
}

func (m *Memory) keep(rec Recording) {
	r := &m.recorder
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.on {
		return
	}
	r.next++
	rec.N = r.next
	r.kept = append(r.kept, rec)
	if len(r.kept) > keptRecordings {
		r.kept = slices.Delete(r.kept, 0, len(r.kept)-keptRecordings)
	}
}

func (m *Memory) resetRecorder() {
	r := &m.recorder
	r.mu.Lock()
	defer r.mu.Unlock()
	r.on, r.kept = false, nil
}

type routeKey struct{}

// withRoute marks a proxied request with the route it matched.
func withRoute(req *http.Request, route string) *http.Request {
	return req.WithContext(context.WithValue(req.Context(), routeKey{}, route))
}

// record copies a backend answer into the recordings, scrubbed, when
// recording is on. The app still gets the answer exactly as it came.
func (o Options) record(res *http.Response) {
	if o.Memory == nil || !o.Memory.Recording() {
		return
	}
	route, _ := res.Request.Context().Value(routeKey{}).(string)
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxRecordedBody+1))
	res.Body = readCloser{io.MultiReader(bytes.NewReader(raw), res.Body), res.Body}
	if err != nil {
		return
	}
	rec := Recording{
		At: o.Clock.Now(), Method: res.Request.Method, Path: res.Request.URL.RequestURI(), Route: route,
		Status: res.StatusCode, ContentType: res.Header.Get("Content-Type"),
	}
	body, ok := plainBody(res.Header.Get("Content-Encoding"), raw)
	s := scrub.New()
	switch {
	case len(raw) > maxRecordedBody || !ok:
		rec.TooBig = true
	default:
		rec.Body = s.Body(rec.ContentType, body)
	}
	header := res.Header.Clone()
	for _, h := range []string{"Content-Encoding", "Content-Length", "Date", "Transfer-Encoding", "Connection"} {
		header.Del(h)
	}
	rec.Header = s.Headers(header)
	rec.Swaps = s.Swaps()
	o.Memory.keep(rec)
}

// plainBody undoes gzip, the one encoding recordings read; it reports false
// for others.
func plainBody(encoding string, raw []byte) ([]byte, bool) {
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "", "identity":
		return raw, true
	case "gzip":
		zr, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return nil, false
		}
		out, err := io.ReadAll(io.LimitReader(zr, maxRecordedBody+1))
		return out, err == nil && len(out) <= maxRecordedBody
	}
	return nil, false
}

type readCloser struct {
	io.Reader
	io.Closer
}
