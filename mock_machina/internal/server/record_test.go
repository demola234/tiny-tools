package server_test

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/demola234/tiny-tools/mock_machina/internal/server"
)

const realUsers = `{"users":[{"id":"u_1","email":"amaka@gmail.com"}],"token":"Bearer x"}`

func recordingBackend(t *testing.T, gz bool) *url.URL {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Set-Cookie", "session=s1")
		if gz {
			w.Header().Set("Content-Encoding", "gzip")
			zw := gzip.NewWriter(w)
			_, _ = io.WriteString(zw, realUsers)
			_ = zw.Close()
			return
		}
		_, _ = io.WriteString(w, realUsers)
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	return u
}

func TestRecord_ScrubsWhatItKeeps(t *testing.T) {
	t.Parallel()

	for _, gz := range []bool{false, true} {
		t.Run("gzip="+strconv.FormatBool(gz), func(t *testing.T) {
			t.Parallel()
			mem := server.NewMemory()
			h, err := server.New(proxyProject(), server.Options{Proxy: recordingBackend(t, gz), Memory: mem})
			if err != nil {
				t.Fatal(err)
			}
			get := func() string { return getThrough(t, h, gz) }
			if got := get(); got != realUsers || len(mem.Recordings()) != 0 {
				t.Fatalf("before recording: app got %q, kept %d", got, len(mem.Recordings()))
			}
			mem.SetRecording(true)
			if got := get(); got != realUsers {
				t.Errorf("while recording the app got %q, want the backend's answer unchanged", got)
			}
			recs := mem.Recordings()
			if len(recs) != 1 {
				t.Fatalf("kept %d recordings", len(recs))
			}
			checkRecording(t, recs[0])
		})
	}
}

func TestRecord_KeepsTheLast50AndResetClears(t *testing.T) {
	t.Parallel()

	mem := server.NewMemory()
	h, err := server.New(proxyProject(), server.Options{Proxy: recordingBackend(t, false), Memory: mem})
	if err != nil {
		t.Fatal(err)
	}
	mem.SetRecording(true)
	for range 55 {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), "GET", "/users/u_1", nil))
	}
	recs := mem.Recordings()
	if len(recs) != 50 || recs[0].N != 55 || recs[49].N != 6 {
		t.Errorf("kept %d, newest %d, oldest %d", len(recs), recs[0].N, recs[len(recs)-1].N)
	}
	mem.Reset()
	if mem.Recording() || len(mem.Recordings()) != 0 {
		t.Errorf("after reset: recording %v, %d kept", mem.Recording(), len(mem.Recordings()))
	}
}

// getThrough asks h for a proxied user and returns the body the app gets,
// unzipped when the backend zipped it.
func getThrough(t *testing.T, h http.Handler, gz bool) string {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), "GET", "/users/u_1", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	body := rec.Body.Bytes()
	if gz {
		zr, err := gzip.NewReader(bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		body, _ = io.ReadAll(zr)
	}
	return string(body)
}

func checkRecording(t *testing.T, r server.Recording) {
	t.Helper()
	if r.Route != "users.get" || r.Status != 200 || r.Header.Get("Set-Cookie") != "" || r.Header.Get("Content-Encoding") != "" {
		t.Errorf("recording = %+v", r)
	}
	if body := string(r.Body); strings.Contains(body, "amaka@gmail.com") || strings.Contains(body, "Bearer x") || !strings.Contains(body, "user1@example.com") {
		t.Errorf("kept body = %s", body)
	}
	if len(r.Swaps) != 3 {
		t.Errorf("swaps = %+v", r.Swaps)
	}
}
